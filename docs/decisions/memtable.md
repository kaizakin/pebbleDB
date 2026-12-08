# Architecture decisions

## Decision 002: Memtable data structure

Status: Accepted

### Context

The storage engine needs an in-memory structure that holds the current value for each key. Reads must find the latest value without scanning the write-ahead log, and crash recovery must rebuild the structure by replaying WAL records in order.

At this stage the engine has a WAL record codec but no SSTables, no flush, and no range scans. The goal of this milestone is to settle how writes, reads, deletes, recovery, and concurrent access behave before choosing a more sophisticated data structure.

### Decision

Version 1 of the memtable uses a Go map of type `map[string][]byte`, protected by a `sync.RWMutex`.

`Put` and `Get` copy keys and values so the memtable never shares memory with callers. `Delete` removes the key from the map. The memtable tracks the approximate number of live key and value bytes. It does not validate input, because the write path validates every operation through `wal.EncodeRecord` before it updates the memtable.

### Consequences

Reads and writes take constant time on average, and the implementation relies only on the standard library.

The map keeps no key order. The engine cannot run range scans or write keys to disk in sorted order until the memtable moves to an ordered structure.

`Delete` removes the entry outright. This is correct while the WAL is the only other source of data, because replay applies the delete and leaves the key absent. Once the engine flushes memtables to SSTables, an older value for the key can live on disk. A removed entry cannot hide that value, so `Delete` must store a tombstone in the memtable instead, and `Get` must report "deleted" separately from "not present".

Copying on `Put` and `Get` costs one allocation and one copy per call. The memtable accepts this cost to rule out aliasing bugs, where a caller that reuses a buffer silently changes stored data.

A single `RWMutex` serializes all writes. Under heavy write load, writers wait for each other and block readers.

### Alternatives considered

**Skip list.** A skip list keeps keys sorted and supports range scans and sorted flushes. It is the long-term choice for an LSM memtable, but it adds pointer management and probabilistic balancing before the persistence model is proven. A later milestone replaces the map with a skip list behind the same API.

**Balanced tree such as a B-tree or red-black tree.** A tree also keeps keys sorted, but rebalancing on writes is more complex than skip-list insertion, and concurrent access to a tree is harder to make efficient.

**`sync.Map`.** The standard library's concurrent map suits workloads where keys are written once and read many times. Memtable keys are overwritten often, and `sync.Map` loses static typing and makes size accounting harder than a plain map with a mutex.

**Storing slices without copying.** Storing the caller's slices directly avoids allocations, but any caller that reuses a buffer after `Put`, or modifies a slice returned by `Get`, would corrupt stored values.
