package wal

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
)

type RecordType uint8

const (
	RecordPut RecordType = iota + 1
	RecordDelete
)

const (
	//   TotalLength (4) + CRC32 (4) + OpType (1) + KeyLength (4) + ValueLength (4) = 17 bytes.
	HeaderSize = 17

	// MaxKeySize is capped at 1MiB
	MaxKeySize = 1 << 20

	// MaxValueSize is capped at 64 MiB
	MaxValueSize = 64 << 20

	MaxRecordSize = HeaderSize + MaxKeySize + MaxValueSize
)

var (
	ErrEmptyKey = errors.New("wal: empty key")
	ErrInvalidRecordType = errors.New("wal: invalid record type")	
	ErrInvalidLength = errors.New("wal: invalid record length")
	// input slice is shorter than the HeaderSize or shorter than the TotalLength declared in Header
	ErrTruncatedRecord = errors.New("wal: truncated record")
	ErrChecksumMismatch = errors.New("wal: checksum mismatch")	
	ErrInvalidDeleteValue = errors.New("wal: delete record cannot contain a value")
)

type Record struct {
	Type 	RecordType
	Key 	[]byte
	Value 	[]byte
}

// ValidateRecord enforces the format invariants
func validateRecord(r Record) error {
	if r.Type != RecordPut && r.Type != RecordDelete {
		return ErrInvalidRecordType
	}

	if len(r.Key) == 0 {
		return ErrEmptyKey
	}

	if len(r.Key) > MaxKeySize {
		return ErrInvalidLength
	}
	if len(r.Value) > MaxValueSize {
		return ErrInvalidLength
	}

	if r.Type == RecordDelete && len(r.Value) > 0 {
		return ErrInvalidDeleteValue
	}

	return nil
}

func EncodeRecord(r Record) ([]byte, error) {
	if err := validateRecord(r); err != nil {
		return nil, err
	}

	keyLen := len(r.Key)
	valLen := len(r.Value)
	totalLen := HeaderSize + keyLen + valLen

	buf := make([]byte, totalLen)

	binary.LittleEndian.PutUint32(buf[0:4], uint32(totalLen))

	// Leave bytes [4:8] empty for now; we compute the CRC32 after populating [8:].
	// Write the 1-byte operation type at offset 8
	buf[8] = byte(r.Type)
	
	binary.LittleEndian.PutUint32(buf[9:13], uint32(keyLen))
	binary.LittleEndian.PutUint32(buf[13:17], uint32(valLen))

	keyEnd := HeaderSize + keyLen
	copy(buf[HeaderSize:keyEnd], r.Key)
	copy(buf[keyEnd:totalLen], r.Value)


	// compute the CRC32 IEEE from offset 8
	checksum := crc32.ChecksumIEEE(buf[8:])	
	binary.LittleEndian.PutUint32(buf[4:8], checksum)

	return buf, nil
}

func DecodeRecord(data []byte) (Record, error) {
	// Ensure we atleast have 17-byte fixed header size
	if len(data) < HeaderSize {
		return Record{}, ErrTruncatedRecord
	}

	totalLen := binary.LittleEndian.Uint32(data[0:4])
	if totalLen < HeaderSize || totalLen > MaxRecordSize {
		return Record{}, ErrInvalidLength
	}

	storedChecksum := binary.LittleEndian.Uint32(data[4:8])
	opType := RecordType(data[8])
	keyLen := binary.LittleEndian.Uint32(data[9:13])
	valLen := binary.LittleEndian.Uint32(data[13:17])	

	if keyLen == 0 {
		return Record{}, ErrEmptyKey
	}
	if keyLen > MaxKeySize || valLen > MaxValueSize {
		return Record{}, ErrInvalidLength
	}

	expectedTotal := uint64(HeaderSize) + uint64(keyLen) + uint64(valLen) 
	if uint64(totalLen) != expectedTotal {
		return Record{}, ErrInvalidLength
	}

	//    - fewer bytes => truncated record
	//    - extra bytes => trailing garbage (DecodeRecord accepts exactly one record)
	if uint64(len(data)) < expectedTotal {
		return Record{}, ErrTruncatedRecord
	}
	if uint64(len(data)) > expectedTotal {
		return Record{}, ErrInvalidLength
	}

	if opType != RecordPut && opType != RecordDelete {
		return Record{}, ErrInvalidRecordType
	}
	if opType == RecordDelete && valLen > 0 {
		return Record{}, ErrInvalidDeleteValue
	}

	actualChecksum := crc32.ChecksumIEEE(data[8:expectedTotal])
	if actualChecksum != storedChecksum {
		return Record{}, ErrChecksumMismatch
	}

	keyStart := HeaderSize
	keyEnd := keyStart + int(keyLen)

	key := make([]byte, keyLen)
	copy(key, data[keyStart:keyEnd])

	val := make([]byte, valLen)
	if valLen > 0 {
		copy(val, data[keyEnd:int(expectedTotal)])
	}

	return Record{
		Type: opType,
		Key: key,
		Value: val,
	}, nil
}
