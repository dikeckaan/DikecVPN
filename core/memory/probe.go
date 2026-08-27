package memory

import "runtime/metrics"

// Probe, sürecin kullanabileceği kalan belleği ölçer.
// iOS'ta bu değer Swift tarafından os_proc_available_memory() ile üretilir ve
// FuncProbe olarak enjekte edilir. Android'de böyle bir API yoktur;
// RuntimeProbe bütçeye göre tahmin üretir.
type Probe interface {
	AvailableBytes() (int64, error)
}

// FuncProbe, bir fonksiyonu Probe'a çevirir.
type FuncProbe func() (int64, error)

func (f FuncProbe) AvailableBytes() (int64, error) { return f() }

// RuntimeProbe, Go runtime'ının işletim sisteminden aldığı belleği ölçer ve
// LimitBytes'tan çıkararak kalan boşluğu döner. Sonuç negatif olabilir —
// bu, bütçenin aşıldığı anlamına gelir.
//
// runtime/metrics kullanılır çünkü runtime.ReadMemStats dünyayı durdurur;
// saniyede bir çağrılan bir watchdog için bu kabul edilemez.
type RuntimeProbe struct {
	LimitBytes int64
}

const (
	metricTotal    = "/memory/classes/total:bytes"
	metricReleased = "/memory/classes/heap/released:bytes"
)

func (p RuntimeProbe) AvailableBytes() (int64, error) {
	samples := []metrics.Sample{
		{Name: metricTotal},
		{Name: metricReleased},
	}
	metrics.Read(samples)

	total := int64(samples[0].Value.Uint64())
	released := int64(samples[1].Value.Uint64())
	inUse := total - released

	return p.LimitBytes - inUse, nil
}
