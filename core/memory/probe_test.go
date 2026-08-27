package memory

import (
	"errors"
	"testing"
)

func TestFuncProbeDelegates(t *testing.T) {
	p := FuncProbe(func() (int64, error) { return 1234, nil })
	got, err := p.AvailableBytes()
	if err != nil || got != 1234 {
		t.Fatalf("AvailableBytes() = (%d, %v), beklenen (1234, nil)", got, err)
	}
}

func TestFuncProbePropagatesError(t *testing.T) {
	want := errors.New("probe patladı")
	p := FuncProbe(func() (int64, error) { return 0, want })
	if _, err := p.AvailableBytes(); !errors.Is(err, want) {
		t.Fatalf("err = %v, beklenen %v", err, want)
	}
}

func TestRuntimeProbeReportsPositiveHeadroomUnderLargeLimit(t *testing.T) {
	p := RuntimeProbe{LimitBytes: 1 << 30} // 1GB — test süreci bunu doldurmaz
	got, err := p.AvailableBytes()
	if err != nil {
		t.Fatalf("beklenmedik hata: %v", err)
	}
	if got <= 0 {
		t.Fatalf("AvailableBytes() = %d, pozitif bekleniyordu", got)
	}
	if got > 1<<30 {
		t.Fatalf("AvailableBytes() = %d, limitten büyük olamaz", got)
	}
}

func TestRuntimeProbeReportsNegativeHeadroomUnderTinyLimit(t *testing.T) {
	p := RuntimeProbe{LimitBytes: 1 << 10} // 1KB — kesinlikle aşılmış durumda
	got, err := p.AvailableBytes()
	if err != nil {
		t.Fatalf("beklenmedik hata: %v", err)
	}
	if got >= 0 {
		t.Fatalf("AvailableBytes() = %d, negatif bekleniyordu", got)
	}
}
