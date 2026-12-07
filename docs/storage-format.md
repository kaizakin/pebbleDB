# WAL storage format

The write-ahead log stores every mutation on disk before the engine applies it to the memtable. Once the engine writes records to disk, this format acts as a compatibility contract. Changing the layout later can make existing log files unreadable unless the reader supports older versions.

## Version 1

### Byte order

All multi-byte integer fields use LittleEndian encoding. Fixing one byte order keeps log files consistent across machines and matches the native byte order of common x86_64 and ARM64 hosts.

### Record layout

Each record begins with a fixed 17-byte header followed by the raw key and value bytes.

| Field | Offset | Size |
|---|---:|---:|
| Total length | 0 | 4 bytes |
| CRC32 | 4 | 4 bytes |
| Operation type | 8 | 1 byte |
| Key length | 9 | 4 bytes |
| Value length | 13 | 4 bytes |
| Key | 17 | Variable |
| Value | 17 + key length | Variable |

The total record length in bytes equals `17 + key_length + value_length`. Storing `Total length` at offset 0 lets a sequential log reader read 4 bytes first to learn how many bytes belong to the next record, then cross-check that frame size against the decoded key and value lengths.

### Operation types

The 1-byte operation field at offset 8 identifies the mutation:

- `1` is `PUT`, which inserts a key-value pair or overwrites an existing key.
- `2` is `DELETE`, which records a tombstone so crash recovery removes the key from the memtable instead of keeping an older value.

The decoder rejects any other operation byte.

### Checksum

The encoder computes a 32-bit CRC32 IEEE checksum and stores it at offset 4. The checksum covers every byte from offset 8 through the end of the record, which includes the operation type, key length, value length, key bytes, and value bytes. It excludes the 4-byte `Total length` field and the 4-byte `CRC32` field itself. The decoder validates `Total length` separately by comparing it to `17 + key_length + value_length`.

### Size limits

The format enforces upper bounds on record sizes so a corrupted length field on disk cannot trick the decoder into allocating gigabytes of memory:

- Maximum key size is 1 MiB, or 1,048,576 bytes.
- Maximum value size is 64 MiB, or 67,108,864 bytes.
- Maximum total record size is 65 MiB plus 17 bytes, or 68,157,457 bytes.

### Record invariants

Keys and values are raw byte slices, so arbitrary binary bytes such as `0x00` and `0xff` are valid. Both `PUT` and `DELETE` records must have a non-empty key. A `PUT` record may have an empty value. A `DELETE` record must have an empty value because a tombstone only identifies the key to remove.

### Decoding rules

`DecodeRecord` decodes a single complete record from a byte slice and enforces these checks in order:

1. Check that the input slice has at least 17 bytes. If it is shorter, reject it as a truncated record.
2. Read `Total length`, `Key length`, and `Value length` from the header. Reject zero-length keys and reject any length that exceeds the configured limits before allocating memory for the payload.
3. Compute `17 + key_length + value_length` using 64-bit unsigned integer arithmetic so large values cannot overflow. Reject the record if that sum does not match `Total length`.
4. Check the input slice length against `Total length`. Reject shorter slices as truncated records, and reject longer slices because `DecodeRecord` accepts one record with no trailing bytes.
5. Validate the operation type and reject any `DELETE` record that has a non-zero value length.
6. Recompute the CRC32 IEEE checksum over bytes 8 through the end of the record and reject the record if it differs from the stored checksum.
7. Copy the key and value bytes into fresh slices so the returned `Record` does not share backing memory with the input buffer.
