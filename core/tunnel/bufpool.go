// Package tunnel, paket yolunu ve tünel yaşam döngüsünü barındırır.
package tunnel

import "sync"

// PacketBufferSize, tek bir paket buffer'ının sabit boyutudur.
// 2048, tipik 1500 MTU'yu ve WireGuard başlık payını rahatça kapsar.
const PacketBufferSize = 2048

// BufferPool, sabit boyutlu paket buffer'larını yeniden kullanır.
// Buffer'lar *[]byte olarak tutulur; sync.Pool'a doğrudan slice koymak
// her Put çağrısında bir allocation yaratır.
type BufferPool struct {
	pool sync.Pool
}

// NewBufferPool, preallocate adet buffer'ı önceden tahsis ederek havuzu kurar.
// Önceden tahsis, tünel kurulumunun ilk saniyelerindeki allocation
// dalgalanmasını ortadan kaldırır.
func NewBufferPool(preallocate int) *BufferPool {
	p := &BufferPool{}
	p.pool.New = func() any {
		b := make([]byte, PacketBufferSize)
		return &b
	}
	for i := 0; i < preallocate; i++ {
		b := make([]byte, PacketBufferSize)
		p.pool.Put(&b)
	}
	return p
}

// Get, tam boyutlu bir buffer döner.
func (p *BufferPool) Get() *[]byte {
	b := p.pool.Get().(*[]byte)
	*b = (*b)[:PacketBufferSize]
	return b
}

// Put, buffer'ı havuza iade eder. Yanlış kapasiteli buffer'lar sessizce atılır —
// havuzun homojenliği performans garantisinin kendisidir.
func (p *BufferPool) Put(b *[]byte) {
	if b == nil || cap(*b) != PacketBufferSize {
		return
	}
	*b = (*b)[:PacketBufferSize]
	p.pool.Put(b)
}
