package dikeccore

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kaandikec/dikecvpn/core/protocol"
)

// flakyAdapter, ilk Start çağrısında başarılı olur, sonraki her Start
// çağrısında başarısız olur. doRestart'ın kalıcı olarak başarısız olduğu
// durumu simüle eder.
//
// Sayaç adaptör örneğinde değil paket düzeyinde tutulur: her yeniden doğuş
// protocol.New ile TAZE bir örnek üretir (fakeAdapter'daki gibi sabit bir
// örnek değil), dolayısıyla örneğe bağlı bir sayaç her seferinde sıfırlanır
// ve "ikinci Start" hiç yakalanamaz.
var flakyStartCount atomic.Int32

type flakyAdapter struct{}

func (a *flakyAdapter) Name() string { return "flaky" }

func (a *flakyAdapter) Start(context.Context, protocol.Config) error {
	if flakyStartCount.Add(1) > 1 {
		return errors.New("flaky: ikinci Start başarısız")
	}
	return nil
}

func (a *flakyAdapter) Stop() error           { return nil }
func (a *flakyAdapter) Stats() protocol.Stats { return protocol.Stats{} }
func (a *flakyAdapter) Health() error         { return nil }

func init() {
	protocol.Register("flaky", func() protocol.Adapter { return &flakyAdapter{} })
}

// TestStatsJSONReportsStoppedAfterFailedRebirth, spec Bölüm 4'ün tersine
// dönmediğini doğrular: bir yeniden doğuş kalıcı olarak başarısız olursa,
// kabuk sonsuza dek "running" görmemelidir.
func TestStatsJSONReportsStoppedAfterFailedRebirth(t *testing.T) {
	t.Cleanup(func() { Stop() })
	flakyStartCount.Store(0)

	if err := Start(`{"kind":"flaky","mtu":1420,"config":{}}`, 7); err != nil {
		t.Fatalf("Start hata verdi: %v", err)
	}

	mu.Lock()
	s := sup
	mu.Unlock()
	if s == nil {
		t.Fatal("sup nil, Start başarılı olmalıydı")
	}

	s.OnRestart()

	deadline := time.Now().Add(3 * time.Second)
	for s.Running() {
		if time.Now().After(deadline) {
			t.Fatal("başarısız yeniden doğuş zaman aşımına uğradı")
		}
		time.Sleep(5 * time.Millisecond)
	}

	var got struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal([]byte(StatsJSON()), &got); err != nil {
		t.Fatalf("StatsJSON geçerli JSON değil: %v", err)
	}
	if got.State == "running" {
		t.Fatalf("state = %q, başarısız yeniden doğuş sonrası \"running\" olmamalıydı", got.State)
	}
}
