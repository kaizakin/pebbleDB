# Memtable

The memtable holds the current state of the database in memory. Every read checks the memtable, and every write updates it after the write-ahead log records the operation on disk.

## Version 1

### Data structure

Version 1 stores entries in a Go map of type `map[string][]byte`. The map key is the database key and the map value is the latest value written for that key.

Go map keys must be comparable, and byte slices are not, so the memtable converts each `[]byte` key to a `string`. Because the conversion copies the bytes, keys can contain arbitrary binary data such as `0x00` and `0xff`.

A map gives constant-time reads and writes but keeps no order. Version 1 has no range scans and no flush to disk, so it needs no order. See [Decision 002](decisions/memtable.md) for the trade-off.

### Relationship to the write-ahead log

The WAL and the memtable store different things:

- The WAL stores the history of operations. Two writes to the same key produce two WAL records.
- The memtable stores the result of applying that history in order. Two writes to the same key leave one entry that holds the latest value.

For example, the operations `Put("name", "Karthik")` and then `Put("name", "Gopher")` produce this state:

```text
WAL:
  PUT name → Karthik
  PUT name → Gopher

Memtable:
  name → Gopher
```

The memtable is not durable. After a crash, the engine rebuilds it by decoding WAL records from oldest to newest and applying each one: a `PUT` record calls `Put`, and a `DELETE` record calls `Delete`. Replay must follow the original write order, or an older value can overwrite a newer one.

### Operations

| Operation | Behavior |
|---|---|
| `Put(key, value)` | Sets `key` to `value`. Replaces any previous value. |
| `Get(key)` | Returns a copy of the value and `true`, or `nil` and `false` when the key is missing. |
| `Delete(key)` | Removes `key`. Deleting a missing key does nothing. |
| `Len()` | Returns the number of keys. |
| `ApproximateSize()` | Returns the number of key and value bytes held. |

`Get` returns a boolean so callers can tell a missing key from a key whose value is empty. A `PUT` record may carry an empty value, so `Put("flag", "")` followed by `Get("flag")` returns an empty value and `true`.

### Validation

The memtable does not validate keys or values. The write path validates each operation by encoding it with `wal.EncodeRecord`, which rejects empty keys, oversized keys and values, and `DELETE` records with a value. Because the engine writes to the WAL before it updates the memtable, an invalid operation never reaches the memtable.

### Copying rules

The memtable never shares memory with its callers:

1. `Put` copies the key and the value. The caller can reuse its buffers after `Put` returns.
2. `Get` returns a new copy of the stored value. The caller can modify the result without changing the memtable.
3. The memtable never writes into a stored value slice. An overwrite replaces the slice.

Without these rules, a caller that reuses a read buffer or modifies a returned slice would silently change stored data. This class of bug is called aliasing: two references point at the same backing array, and a write through one is visible through the other.

### Concurrency

A `sync.RWMutex` protects the map and the size counter:

- `Get`, `Len`, and `ApproximateSize` take the read lock, so concurrent reads can run in parallel.
- `Put` and `Delete` take the write lock, which excludes all other readers and writers.

Go maps are not safe for concurrent use. A concurrent read and write can corrupt the map or end the process with `fatal error: concurrent map read and map write`.

The memtable lock protects only the memtable. It does not keep WAL order and memtable order consistent. When the engine coordinates both, it must hold a single write lock across the WAL append and the memtable update, so that the order of records in the log matches the order of updates in memory.

### Size accounting

`ApproximateSize` counts the bytes of every live key and value:

- Adding a new key adds `len(key) + len(value)`.
- Overwriting a key adds `len(newValue) - len(oldValue)`. This change can be negative.
- Deleting a key subtracts `len(key) + len(oldValue)`.

The count excludes Go's map buckets and slice headers, so actual memory use is higher. A later milestone uses this number to decide when the memtable is full and must be flushed to an SSTable.
