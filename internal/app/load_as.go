package app

import "sync"

// loadAs reads key from an id cache as a T.
func loadAs[T any](m *sync.Map, key any) (T, bool) {
	v, _ := m.Load(key)
	t, ok := v.(T)
	return t, ok
}
