package memtable

import (
	"bytes"
	"sync"
)

type Memtable struct {
	mu sync.RWMutex

	// The key type is string, not []byte, because Go map keys must be
	// comparable and slices are not.
	data map[string][]byte
	size int
}

func New() *Memtable {
	return &Memtable{
		data: make(map[string][]byte),
	}
}

func (m *Memtable) Put(key, value []byte) {
	//  Converting []byte to string copies the bytes, so the map never shares memory with the caller's key buffer.
	k := string(key)
	// bytes.clone is the actual copy so map doesn't have pointers to the caller's data
	v := bytes.Clone(value)

	// copies are done before acquiring lock because, copying might take time. doing it outside lock enables goroutines to free the lock faster.

	m.mu.Lock()
	defer m.mu.Unlock()

	if old, ok := m.data[k]; ok {
		m.size += len(v) - len(old)
	} else {
		m.size += len(k) + len(v)
	}

	m.data[k] = v
}

func (m *Memtable) Get(key []byte) ([]byte, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	v, ok := m.data[string(key)]
	if !ok {
		return nil, false
	}

	return bytes.Clone(v), true
}

func (m *Memtable) Delete(key []byte) {
	k := string(key)
	m.mu.Lock()
	defer m.mu.Unlock()

	old, ok := m.data[k]
	if !ok {
		return 
	}

	m.size -= len(k) + len(old)
	delete(m.data, k)
}

// Len returns the number of keys in the memtable.
func (m *Memtable) Len() int {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return len(m.data)
}

// ApproximateSize returns the number of key and value bytes the memtable
// holds. It does not include Go's internal map overhead.
func (m *Memtable) ApproximateSize() int {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.size
}