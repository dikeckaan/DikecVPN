// Package memory, spec Bölüm 4'teki üç katmanlı bellek savunmasını uygular.
// Katman 1 (bütçe) budget.go, Katman 2 (watchdog) watchdog.go içindedir.
// Katman 3 (kontrollü yeniden doğuş) tunnel.Supervisor tarafından yürütülür.
package memory

import "runtime/debug"

const (
	// DefaultLimitBytes, iOS uzantısının ~50MB sistem tavanına karşı
	// kendi bütçemizdir. 20MB marj kasıtlıdır.
	DefaultLimitBytes int64 = 30 << 20
	// DefaultGCPercent düşüktür: daha sık GC, daha küçük heap tepe noktası.
	DefaultGCPercent = 20
)

// ApplyBudget, Go runtime'ının bellek sınırını ve GC agresifliğini ayarlar.
// Önceki değerleri döner; testler ve geri alma için kullanılır.
func ApplyBudget(limitBytes int64, gcPercent int) (prevLimit int64, prevGC int) {
	prevLimit = debug.SetMemoryLimit(limitBytes)
	prevGC = debug.SetGCPercent(gcPercent)
	return prevLimit, prevGC
}

// ReleaseToOS, boştaki heap'i işletim sistemine iade eder.
// Watchdog'un Katman 2 geri kazanım adımında çağrılır. Maliyetlidir —
// düzenli aralıklarla değil, yalnızca eşik aşımında çağır.
func ReleaseToOS() {
	debug.FreeOSMemory()
}
