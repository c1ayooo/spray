package pkg

import (
	"reflect"
	"testing"
)

// The instance layer is what the rule brick writes: an entry is visible to
// the next lookup, an entry with a built-in name covers it, removing the
// entry puts the built-in back, and a LoadTemplates rebuild re-applies the
// layer instead of dropping it.
func TestInstanceDictsCoverRestoreAndSurviveReload(t *testing.T) {
	t.Cleanup(func() { SetInstanceDicts(nil) })
	if err := LoadTemplates(); err != nil {
		t.Fatalf("LoadTemplates: %v", err)
	}
	builtin, ok := Dicts["common"]
	if !ok || len(builtin) == 0 {
		t.Fatalf("the built-in common dictionary is missing: %d words", len(builtin))
	}

	marker := []string{"instance-dict-marker-7f31"}
	AddInstanceDict("common", marker)
	got, err := LoadFileToSlice("common")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, marker) {
		t.Fatalf("common after the instance entry = %v; want the instance words", got)
	}

	RemoveInstanceDict("common")
	got, err = LoadFileToSlice("common")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, builtin) {
		t.Fatalf("common after removal = %v; want the built-in words back", got)
	}

	// A reload rebuilds Dicts from the resource bytes; the instance layer is
	// re-applied by the hook instead of vanishing.
	AddInstanceDict("instance-only", marker)
	if err := LoadTemplates(); err != nil {
		t.Fatalf("LoadTemplates after an instance entry: %v", err)
	}
	got, err = LoadFileToSlice("instance-only")
	if err != nil {
		t.Fatalf("the instance dictionary did not survive LoadTemplates: %v", err)
	}
	if !reflect.DeepEqual(got, marker) {
		t.Fatalf("instance-only after reload = %v; want the instance words", got)
	}
	RemoveInstanceDict("instance-only")
	if _, ok := Dicts["instance-only"]; ok {
		t.Fatal("a removed instance dictionary is still in Dicts")
	}

	// Replacing the layer whole removes what the previous layer held.
	SetInstanceDicts(map[string][]string{"a.txt": {"one"}, "b": {"two"}})
	SetInstanceDicts(map[string][]string{"a": {"three"}})
	if !reflect.DeepEqual(Dicts["a"], []string{"three"}) {
		t.Fatalf("a = %v; want the replacement words", Dicts["a"])
	}
	if _, ok := Dicts["b"]; ok {
		t.Fatal("b survived a whole-layer replacement")
	}
	if got := InstanceDicts(); !reflect.DeepEqual(got, map[string][]string{"a": {"three"}}) {
		t.Fatalf("InstanceDicts() = %v", got)
	}
}
