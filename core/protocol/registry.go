package protocol

import (
	"fmt"
	"sort"
	"sync"
)

// Factory, yeni bir Adapter örneği üretir.
type Factory func() Adapter

var (
	registryMu sync.RWMutex
	factories  = make(map[string]Factory)
)

// Register, bir protokolü kaydeder. Aynı kind iki kez kaydedilirse panikler —
// bu bir programlama hatasıdır, çalışma zamanı durumu değil.
func Register(kind string, f Factory) {
	registryMu.Lock()
	defer registryMu.Unlock()
	if _, exists := factories[kind]; exists {
		panic("protocol: kind zaten kayıtlı: " + kind)
	}
	factories[kind] = f
}

// New, kayıtlı bir protokolden yeni bir Adapter üretir.
func New(kind string) (Adapter, error) {
	registryMu.RLock()
	f, ok := factories[kind]
	registryMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownKind, kind)
	}
	return f(), nil
}

// Kinds, kayıtlı protokolleri alfabetik sırayla döner.
func Kinds() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()
	out := make([]string, 0, len(factories))
	for k := range factories {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
