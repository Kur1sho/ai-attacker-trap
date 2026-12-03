package api

import (
	"encoding/json"

	orderedmap "github.com/wk8/go-ordered-map/v2"
)

type orderedMap[K comparable, V any] struct {
	om *orderedmap.OrderedMap[K, V]
}

func newOrderedMap[K comparable, V any]() *orderedMap[K, V] {
	return &orderedMap[K, V]{om: orderedmap.New[K, V]()}
}

func (m *orderedMap[K, V]) ToMap() map[K]V {
	if m == nil || m.om == nil {
		return nil
	}
	result := make(map[K]V, m.om.Len())
	for pair := m.om.Oldest(); pair != nil; pair = pair.Next() {
		result[pair.Key] = pair.Value
	}
	return result
}

func (m *orderedMap[K, V]) MarshalJSON() ([]byte, error) {
	if m == nil || m.om == nil {
		return []byte("null"), nil
	}
	return json.Marshal(m.om)
}

func (m *orderedMap[K, V]) UnmarshalJSON(data []byte) error {
	m.om = orderedmap.New[K, V]()
	return json.Unmarshal(data, &m.om)
}
