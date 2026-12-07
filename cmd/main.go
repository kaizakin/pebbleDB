package main

import (
	"fmt"
	"log"

	"github.com/kaizakin/pebbleDB/internal/wal"
)

func main() {
	putRec := wal.Record{
		Type:  wal.RecordPut,
		Key:   []byte("name"),
		Value: []byte("karthik"),
	}

	encodedPut, err := wal.EncodeRecord(putRec)
	if err != nil {
		log.Fatalf("encode put failed: %v", err)
	}
	fmt.Printf("Encoded Put (%d bytes): %x\n", len(encodedPut), encodedPut)

	decodedPut, err := wal.DecodeRecord(encodedPut)
	if err != nil {
		log.Fatalf("decode put failed!")
	}
	fmt.Printf("Decoded put: type=%d key=%q value=%q\n", decodedPut.Type, decodedPut.Key, decodedPut.Value)

	delRec := wal.Record{
		Type: wal.RecordDelete,
		Key:  []byte("name"),
	}

	encodedDel, err := wal.EncodeRecord(delRec)
	if err != nil {
		log.Fatal("Encode delete failed!")
	}

	decodedDel, err := wal.DecodeRecord(encodedDel)
	if err != nil {
		log.Fatalf("decoded delete failed: %v", err)
	}
	fmt.Printf("Decoded Delete: type=%d key=%q valueLen=%d\n", decodedDel.Type, decodedDel.Key, len(decodedDel.Value))
}
