// Package logging, sabit bellek ayak izine sahip bir log yazıcısı sağlar.
package logging

import "sync"

// DefaultRingBytes, spec Bölüm 4'teki varsayılan log buffer boyutudur.
const DefaultRingBytes = 256 << 10

// Ring, io.Writer uygulayan sabit boyutlu dairesel bir buffer'dır.
// Kapasite dolduğunda en eski baytlar sessizce düşer. Hiçbir koşulda
// belirtilen boyuttan fazla bellek tutmaz.
type Ring struct {
	mu   sync.Mutex
	buf  []byte
	pos  int  // bir sonraki yazma konumu
	full bool // en az bir tur döndü mü
}

func NewRing(maxBytes int) *Ring {
	if maxBytes <= 0 {
		maxBytes = DefaultRingBytes
	}
	return &Ring{buf: make([]byte, maxBytes)}
}

// Write, io.Writer arayüzünü uygular. Her zaman len(p), nil döner —
// log yazımı asla çağıranı hataya sürüklemez.
func (r *Ring) Write(p []byte) (int, error) {
	total := len(p)
	if total == 0 {
		return 0, nil
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	size := len(r.buf)
	// Tek yazım buffer'dan büyükse yalnızca son `size` baytı anlamlıdır.
	if total >= size {
		copy(r.buf, p[total-size:])
		r.pos = 0
		r.full = true
		return total, nil
	}

	n := copy(r.buf[r.pos:], p)
	if n < total {
		copy(r.buf, p[n:])
		r.pos = total - n
		r.full = true
	} else {
		r.pos += n
		if r.pos == size {
			r.pos = 0
			r.full = true
		}
	}
	return total, nil
}

// Snapshot, buffer'ın mevcut içeriğini kronolojik sırayla kopyalayarak döner.
func (r *Ring) Snapshot() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.full {
		out := make([]byte, r.pos)
		copy(out, r.buf[:r.pos])
		return out
	}

	out := make([]byte, len(r.buf))
	n := copy(out, r.buf[r.pos:])
	copy(out[n:], r.buf[:r.pos])
	return out
}

// Reset, buffer'ı boşaltır. Watchdog'un geri kazanım adımında çağrılabilir.
func (r *Ring) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pos = 0
	r.full = false
}
