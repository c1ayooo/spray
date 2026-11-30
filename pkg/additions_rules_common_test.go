package pkg

import (
	"reflect"
	"testing"

	"github.com/chainreactors/words/mask"
)

// The spray-rule layer is what the rule brick writes: an entry is visible to
// the next lookup, an entry with a built-in name covers it, removing the entry
// puts the built-in back, and a LoadTemplates rebuild re-applies the layer.
func TestInstanceRulesCoverRestoreAndSurviveReload(t *testing.T) {
	t.Cleanup(func() { SetInstanceRules(nil) })
	if err := LoadTemplates(); err != nil {
		t.Fatalf("LoadTemplates: %v", err)
	}
	builtin, ok := Rules["filebak"]
	if !ok || builtin == "" {
		t.Fatalf("the built-in filebak rule is missing")
	}

	const instanceText = "$h $o $t $r $u $l $e"
	AddInstanceRule("filebak.rule", instanceText)
	if got := Rules["filebak"]; got != instanceText {
		t.Fatalf("filebak after the instance entry = %q; want the instance text", got)
	}

	RemoveInstanceRule("filebak")
	if got := Rules["filebak"]; got != builtin {
		t.Fatalf("filebak after removal = %q; want the built-in back", got)
	}

	AddInstanceRule("instance-only", instanceText)
	if err := LoadTemplates(); err != nil {
		t.Fatalf("LoadTemplates after an instance entry: %v", err)
	}
	if got := Rules["instance-only"]; got != instanceText {
		t.Fatalf("the instance rule did not survive LoadTemplates: %q", got)
	}
	RemoveInstanceRule("instance-only")
	if _, ok := Rules["instance-only"]; ok {
		t.Fatal("a removed instance rule is still in Rules")
	}

	SetInstanceRules(map[string]string{"a.rule": "one", "b": "two"})
	SetInstanceRules(map[string]string{"a": "three"})
	if got := Rules["a"]; got != "three" {
		t.Fatalf("a = %q; want the replacement text", got)
	}
	if _, ok := Rules["b"]; ok {
		t.Fatal("b survived a whole-layer replacement")
	}
	if got := InstanceRules(); !reflect.DeepEqual(got, map[string]string{"a": "three"}) {
		t.Fatalf("InstanceRules() = %v", got)
	}
}

// The spray-common layer covers a built-in keyword, restores it on removal,
// survives a rebuild, and leaves the per-call suffix/prefix/ext keys alone.
func TestInstanceCommonCoversRestoresAndSurvivesReload(t *testing.T) {
	t.Cleanup(func() {
		SetInstanceCommon(nil)
		delete(mask.SpecialWords, "suffix")
	})
	if err := LoadTemplates(); err != nil {
		t.Fatalf("LoadTemplates: %v", err)
	}
	builtin, ok := mask.SpecialWords["year"]
	if !ok || len(builtin) == 0 {
		t.Fatalf("the built-in year keyword is missing")
	}

	instance := []string{"instance-keyword-marker"}
	AddInstanceCommon("year", instance)
	if got := mask.SpecialWords["year"]; !reflect.DeepEqual(got, instance) {
		t.Fatalf("year after the instance entry = %v; want the instance values", got)
	}

	RemoveInstanceCommon("year")
	if got := mask.SpecialWords["year"]; !reflect.DeepEqual(got, builtin) {
		t.Fatalf("year after removal = %v; want the built-in back", got)
	}

	AddInstanceCommon("instance-only", instance)
	if err := LoadTemplates(); err != nil {
		t.Fatalf("LoadTemplates after an instance entry: %v", err)
	}
	if got := mask.SpecialWords["instance-only"]; !reflect.DeepEqual(got, instance) {
		t.Fatalf("the instance keyword did not survive LoadTemplates: %v", got)
	}
	RemoveInstanceCommon("instance-only")
	if _, ok := mask.SpecialWords["instance-only"]; ok {
		t.Fatal("a removed instance keyword is still in SpecialWords")
	}

	// A per-call keyword is not part of the built-in layer and is not removed
	// by a rebuild; the pseudo-command's own snapshot handles that key.
	mask.SpecialWords["suffix"] = []string{"per-call"}
	if err := LoadTemplates(); err != nil {
		t.Fatalf("LoadTemplates with a per-call key: %v", err)
	}
	if got := mask.SpecialWords["suffix"]; !reflect.DeepEqual(got, []string{"per-call"}) {
		t.Fatalf("the instance layer touched the per-call suffix key: %v", got)
	}

	SetInstanceCommon(map[string][]string{"a": {"one"}, "b": {"two"}})
	SetInstanceCommon(map[string][]string{"a": {"three"}})
	if got := mask.SpecialWords["a"]; !reflect.DeepEqual(got, []string{"three"}) {
		t.Fatalf("a = %v; want the replacement values", got)
	}
	if _, ok := mask.SpecialWords["b"]; ok {
		t.Fatal("b survived a whole-layer replacement")
	}
}
