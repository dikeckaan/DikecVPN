package tunnel

import "testing"

func TestGetReturnsFullSizeBuffer(t *testing.T) {
	p := NewBufferPool(4)
	b := p.Get()
	if len(*b) != PacketBufferSize {
		t.Fatalf("len = %d, beklenen %d", len(*b), PacketBufferSize)
	}
}

func TestPutRestoresLengthAfterSlicing(t *testing.T) {
	p := NewBufferPool(4)
	b := p.Get()
	*b = (*b)[:10] // gerçek kullanımda okunan paket boyutuna kırpılır
	p.Put(b)

	b2 := p.Get()
	if len(*b2) != PacketBufferSize {
		t.Fatalf("havuzdan dönen buffer kırpılmış: len = %d", len(*b2))
	}
}

// Bu test Genel Kısıtlar'daki "paket başına allocation yasak" kuralını korur.
func TestGetPutCycleDoesNotAllocate(t *testing.T) {
	p := NewBufferPool(16)
	// Havuzu ısıt: ilk tur sync.Pool'un per-P önbelleğini doldurur.
	b := p.Get()
	p.Put(b)

	allocs := testing.AllocsPerRun(1000, func() {
		buf := p.Get()
		p.Put(buf)
	})
	if allocs != 0 {
		t.Fatalf("Get/Put döngüsü %v allocation yaptı, beklenen 0", allocs)
	}
}

func TestPutRejectsWrongCapacity(t *testing.T) {
	p := NewBufferPool(1)
	small := make([]byte, 64)
	p.Put(&small) // sessizce yok sayılmalı

	b := p.Get()
	if cap(*b) != PacketBufferSize {
		t.Fatalf("yanlış kapasiteli buffer havuza sızdı: cap = %d", cap(*b))
	}
}
