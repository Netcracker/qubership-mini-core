package utils

import "sync"

type SyncSet[K any] struct {
	container sync.Map
}

func (m *SyncSet[K]) Range(exec func(K) bool) {
	m.container.Range(func(key, value any) bool {
		return exec(key.(K))
	})
}

func (m *SyncSet[K]) Put(elem K) {
	m.container.Store(elem, &struct{}{})
}

func (m *SyncSet[K]) Delete(elem K) {
	m.container.Delete(elem)
}
