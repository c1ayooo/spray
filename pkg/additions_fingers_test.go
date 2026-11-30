package pkg

import (
	"testing"

	"github.com/chainreactors/fingers"
)

// A registered source replaces the rebuild, and the source is read on every
// call: a Reload that swaps the sdk container is visible on the next call
// instead of pinning the engine that happened to exist at registration time.
func TestLoadFingersUsesLiveFingerSource(t *testing.T) {
	first, err := fingers.NewEngine(fingers.FingersEngine)
	if err != nil {
		t.Fatalf("first engine: %v", err)
	}
	second, err := fingers.NewEngine(fingers.FingersEngine)
	if err != nil {
		t.Fatalf("second engine: %v", err)
	}
	current := first
	SetFingerSource(func() *fingers.Engine { return current })
	t.Cleanup(func() { SetFingerSource(nil) })

	if err := LoadFingers(); err != nil {
		t.Fatalf("LoadFingers: %v", err)
	}
	if FingerEngine != first {
		t.Fatalf("LoadFingers used an engine other than the injected one")
	}

	current = second
	if err := LoadFingers(); err != nil {
		t.Fatalf("second LoadFingers: %v", err)
	}
	if FingerEngine != second {
		t.Fatalf("LoadFingers kept a snapshot instead of reading the source again")
	}

	SetFingerSource(nil)
	if err := LoadFingers(); err != nil {
		t.Fatalf("LoadFingers after clearing the source: %v", err)
	}
	if FingerEngine == second {
		t.Fatalf("a nil source did not restore the upstream rebuild path")
	}
}
