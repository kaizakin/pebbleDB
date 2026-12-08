package main

import (
	"fmt"
	"log"

	"github.com/kaizakin/pebbleDB/internal/memtable"
	"github.com/kaizakin/pebbleDB/internal/wal"
)

func main() {
	// 1. The history of operations, in the order they happened.
	history := []wal.Record{
		{Type: wal.RecordPut, Key: []byte("name"), Value: []byte("Karthik")},
		{Type: wal.RecordPut, Key: []byte("name"), Value: []byte("Gopher")},
		{Type: wal.RecordPut, Key: []byte("language"), Value: []byte("Go")},
		{Type: wal.RecordPut, Key: []byte("temp"), Value: []byte("scratch")},
		{Type: wal.RecordDelete, Key: []byte("temp")},
	}

	// 2. Encode each operation into WAL bytes, as the write path will do before
	//    appending to the log file.
	var walLog [][]byte
	for _, r := range history {
		encoded, err := wal.EncodeRecord(r)
		if err != nil {
			log.Fatalf("encode %q failed: %v", r.Key, err)
		}
		walLog = append(walLog, encoded)
	}
	fmt.Printf("WAL holds %d records\n", len(walLog))

	// 3. Simulate crash recovery: decode every record and replay it, in order,
	//    into an empty memtable.
	m := memtable.New()
	for _, encoded := range walLog {
		r, err := wal.DecodeRecord(encoded)
		if err != nil {
			log.Fatalf("decode failed: %v", err)
		}

		switch r.Type {
		case wal.RecordPut:
			m.Put(r.Key, r.Value)
		case wal.RecordDelete:
			m.Delete(r.Key)
		}
	}

	// 4. The memtable holds only the current state.
	fmt.Printf("Memtable holds %d keys (%d bytes)\n", m.Len(), m.ApproximateSize())
	for _, key := range []string{"name", "language", "temp"} {
		value, ok := m.Get([]byte(key))
		if !ok {
			fmt.Printf("  %-8s → (not found)\n", key)
			continue
		}
		fmt.Printf("  %-8s → %s\n", key, value)
	}
}
