package protocol

import (
	"context"
	"errors"
	"testing"
)

type fakeAdapter struct{ name string }

func (f *fakeAdapter) Name() string                        { return f.name }
func (f *fakeAdapter) Start(context.Context, Config) error { return nil }
func (f *fakeAdapter) Stop() error                         { return nil }
func (f *fakeAdapter) Stats() Stats                        { return Stats{} }
func (f *fakeAdapter) Health() error                       { return nil }

func TestNewReturnsRegisteredAdapter(t *testing.T) {
	Register("fake", func() Adapter { return &fakeAdapter{name: "fake"} })

	a, err := New("fake")
	if err != nil {
		t.Fatalf("New(\"fake\") beklenmedik hata: %v", err)
	}
	if a.Name() != "fake" {
		t.Fatalf("Name() = %q, beklenen %q", a.Name(), "fake")
	}
}

func TestNewUnknownKindReturnsErrUnknownKind(t *testing.T) {
	_, err := New("yok-boyle-bir-sey")
	if !errors.Is(err, ErrUnknownKind) {
		t.Fatalf("err = %v, beklenen ErrUnknownKind sarmalayan bir hata", err)
	}
}

func TestRegisterTwiceSameKindPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("aynı kind iki kez kaydedilince panic bekleniyordu")
		}
	}()
	Register("cift", func() Adapter { return &fakeAdapter{name: "cift"} })
	Register("cift", func() Adapter { return &fakeAdapter{name: "cift"} })
}
