package secretstore

import "sync"

// Memory is an in-process Store, the named fake used by tests of every package.
//
//	s := NewMemory()
//	_ = s.Set("lazyreq/a/b/_/c", "v")
type Memory struct {
	mu     sync.Mutex
	values map[string]string
}

// NewMemory returns an empty Memory store.
//
//	s := NewMemory()
func NewMemory() *Memory {
	return &Memory{values: map[string]string{}}
}

// Get returns the value stored under key.
//
//	v, ok, _ := s.Get("lazyreq/a/b/_/c")
func (m *Memory) Get(key string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.values[key]
	return v, ok, nil
}

// Set stores value under key, replacing any previous value.
//
//	_ = s.Set("lazyreq/a/b/_/c", "v")
func (m *Memory) Set(key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.values[key] = value
	return nil
}

// Delete removes key; a missing key is not an error.
//
//	_ = s.Delete("lazyreq/a/b/_/c")
func (m *Memory) Delete(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.values, key)
	return nil
}
