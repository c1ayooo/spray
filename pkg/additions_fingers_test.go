package pkg

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/chainreactors/fingers"
)

func writeFingerYAML(t *testing.T, name, marker string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name+".yaml")
	body := "- name: " + name + "\n  rule:\n    - regexps:\n        body:\n          - " + marker + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write finger yaml: %v", err)
	}
	return path
}

// A registered source is read again on every call and its container is copied:
// a --finger-file appended to the per-call copy must not reach the sdk's live
// container, while the instance fingerprints stay visible.
func TestLoadFingersUsesPerCallFingerSource(t *testing.T) {
	first, err := fingers.NewEngine(fingers.FingersEngine)
	if err != nil {
		t.Fatalf("first engine: %v", err)
	}
	second, err := fingers.NewEngine(fingers.FingersEngine)
	if err != nil {
		t.Fatalf("second engine: %v", err)
	}
	if err := first.Fingers().LoadFromYAML(writeFingerYAML(t, "instance-only", "instance-marker")); err != nil {
		t.Fatalf("seed first engine: %v", err)
	}
	if first.Fingers().Len() != second.Fingers().Len()+1 {
		t.Fatalf("the two engines are not distinguishable: %d vs %d", first.Fingers().Len(), second.Fingers().Len())
	}

	current := first
	SetFingerSource(func() *fingers.Engine { return current })
	t.Cleanup(func() { SetFingerSource(nil) })

	if err := LoadFingers(); err != nil {
		t.Fatalf("LoadFingers: %v", err)
	}
	if FingerEngine == first {
		t.Fatalf("LoadFingers handed out the live source instead of a per-call copy")
	}
	if got, want := FingerEngine.Fingers().Len(), first.Fingers().Len(); got != want {
		t.Fatalf("per-call copy has %d fingers, want the source's %d", got, want)
	}

	// A per-call file is appended to the copy only.
	if err := FingerEngine.Fingers().LoadFromYAML(writeFingerYAML(t, "per-call", "per-call-marker")); err != nil {
		t.Fatalf("append per-call finger: %v", err)
	}
	if got, want := first.Fingers().Len(), second.Fingers().Len()+1; got != want {
		t.Fatalf("the per-call file reached the live source: %d, want %d", got, want)
	}

	// The next call reads the source again; the per-call finger is gone.
	current = second
	if err := LoadFingers(); err != nil {
		t.Fatalf("second LoadFingers: %v", err)
	}
	if got, want := FingerEngine.Fingers().Len(), second.Fingers().Len(); got != want {
		t.Fatalf("next call has %d fingers, want the source's %d (per-call residue?)", got, want)
	}
	if FingerEngine == second {
		t.Fatalf("LoadFingers handed out the live source instead of a per-call copy")
	}

	SetFingerSource(nil)
	if err := LoadFingers(); err != nil {
		t.Fatalf("LoadFingers after clearing the source: %v", err)
	}
	if FingerEngine == second {
		t.Fatalf("a nil source did not restore the upstream rebuild path")
	}
}

// A source without a native finger implementation must not be handed back as
// the per-call engine: that would let a per-call file write the live source.
func TestPerCallFingerEngineWithoutImplReturnsNil(t *testing.T) {
	if got := perCallFingerEngine(&fingers.Engine{}); got != nil {
		t.Fatal("perCallFingerEngine returned the live source for an engine without a native implementation")
	}
}
