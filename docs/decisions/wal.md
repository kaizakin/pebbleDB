# Architecture decisions

## Decision 001: WAL record format

Status: Accepted

### Context

The storage engine needs a durable on-disk representation for write operations so it can rebuild in-memory state after a process crash. Before `Put` or `Delete` updates the memtable, the engine appends the operation to the write-ahead log. If the process stops mid-write or disk blocks suffer corruption, the recovery reader must detect incomplete or damaged records instead of applying bad data.

### Decision

We use a length-prefixed binary record format for version 1 of the write-ahead log.

All multi-byte integers use LittleEndian byte order. Each record starts with a 4-byte total length prefix, followed by a 4-byte CRC32 IEEE checksum, a 1-byte operation type, a 4-byte key length, and a 4-byte value length. The raw key and value bytes follow immediately after the 17-byte header. Key sizes are capped at 1 MiB and value sizes are capped at 64 MiB.

### Consequences

Each record carries a fixed 17-byte header and stores raw keys and values without escaping or text encoding.

The CRC32 checksum detects bit flips in the operation byte, length fields, and payload, while the length checks catch truncated writes and trailing garbage.

Capping key and value sizes prevents a corrupted header on disk from causing an out-of-memory crash during decoding. As a trade-off, callers cannot write a single key larger than 1 MiB or a single value larger than 64 MiB.

Because persisted WAL files depend on this exact byte layout, any future change to header fields, limits, or checksum coverage will require a new format version or an explicit migration path.

### Alternatives considered

**JSON serialization.** JSON is easy to inspect in a text editor, but it adds field-name overhead to every record and requires base64 encoding for arbitrary binary keys and values. Parsing text during crash recovery is also slower than reading fixed-offset binary integers.

**Delimiter-based records.** Separating records with a sentinel byte such as a newline forces the encoder to escape that byte whenever it appears in a key or value. It also forces a sequential reader to scan byte by byte to locate record boundaries.

**Binary records without a total-length prefix.** Deriving the record size solely from the key length and value length saves 4 bytes per record. Keeping the 4-byte total length at offset 0 lets a sequential reader fetch the frame size in one read and cross-check it against the decoded payload lengths.
