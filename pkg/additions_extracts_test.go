package pkg

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/chainreactors/utils/parsers"
)

func extractDoc(name string, tags []string, regexps ...string) []byte {
	var b strings.Builder
	b.WriteString("- name: " + name + "\n")
	if len(tags) > 0 {
		b.WriteString("  tags:\n")
		for _, tag := range tags {
			b.WriteString("    - " + tag + "\n")
		}
	}
	b.WriteString("  regexps:\n")
	for _, re := range regexps {
		b.WriteString("    - " + fmt.Sprintf("%q", re) + "\n")
	}
	return []byte(b.String())
}

func extractNames(extracted []*parsers.Extractor) []string {
	names := make([]string, 0, len(extracted))
	for _, e := range extracted {
		names = append(names, e.Name)
	}
	return names
}

// The extract layer is what the rule brick writes: an entry is visible to the
// next --extract lookup, an entry with a built-in name covers it, removing the
// entry puts the built-in back, and a LoadTemplates rebuild re-applies the
// layer. The instance entry also becomes a custom-<name> proton template so
// --extract <new-name> scans with the preset's regexps.
func TestInstanceExtractsCoverRestoreAndSurviveReload(t *testing.T) {
	t.Cleanup(func() { SetInstanceExtracts(nil) })
	if err := LoadTemplates(); err != nil {
		t.Fatalf("LoadTemplates: %v", err)
	}
	builtin, ok := ExtractRegexps["mail"]
	if !ok || len(builtin) == 0 {
		t.Fatalf("the built-in mail extract is missing")
	}
	builtinPatterns := append([]string(nil), builtin[0].Regexps...)

	names, err := AddInstanceExtract(extractDoc("mail", nil, `hot-mail-[a-z]+`))
	if err != nil {
		t.Fatalf("AddInstanceExtract: %v", err)
	}
	if !reflect.DeepEqual(names, []string{"mail"}) {
		t.Fatalf("AddInstanceExtract names = %v", names)
	}
	if got := ExtractRegexps["mail"]; len(got) != 1 || !reflect.DeepEqual(got[0].Regexps, []string{`hot-mail-[a-z]+`}) {
		t.Fatalf("mail after the instance entry = %v; want the instance regexps", extractNames(got))
	}
	protonMu.RLock()
	_, custom := protonTemplateMap["custom-mail"]
	protonMu.RUnlock()
	if !custom {
		t.Fatal("the instance mail preset did not register custom-mail")
	}

	RemoveInstanceExtract("mail")
	if got := ExtractRegexps["mail"]; len(got) != 1 || !reflect.DeepEqual(got[0].Regexps, builtinPatterns) {
		t.Fatalf("mail after removal = %v; want the built-in back", extractNames(got))
	}
	protonMu.RLock()
	_, custom = protonTemplateMap["custom-mail"]
	protonMu.RUnlock()
	if custom {
		t.Fatal("custom-mail survived the instance removal")
	}

	if _, err := AddInstanceExtract(extractDoc("hot-extract", []string{"hot-tag"}, `hot-extract-[a-z]+`)); err != nil {
		t.Fatalf("AddInstanceExtract(hot-extract): %v", err)
	}
	if got := ExtractRegexps["hot-tag"]; len(got) != 1 || got[0].Name != "hot-extract" {
		t.Fatalf("the instance tag index = %v", extractNames(got))
	}
	if err := LoadTemplates(); err != nil {
		t.Fatalf("LoadTemplates after an instance entry: %v", err)
	}
	if got := ExtractRegexps["hot-extract"]; len(got) != 1 || !reflect.DeepEqual(got[0].Regexps, []string{`hot-extract-[a-z]+`}) {
		t.Fatalf("the instance extract did not survive LoadTemplates: %v", extractNames(got))
	}
	protonMu.RLock()
	_, custom = protonTemplateMap["custom-hot-extract"]
	protonMu.RUnlock()
	if !custom {
		t.Fatal("custom-hot-extract did not survive LoadTemplates")
	}

	if extracted := InstanceExtracts(); !reflect.DeepEqual(extracted, map[string]*parsers.Extractor{"hot-extract": ExtractRegexps["hot-extract"][0]}) {
		t.Fatalf("InstanceExtracts() = %v", extracted)
	}

	SetInstanceExtracts([][]byte{
		extractDoc("one", nil, `one-[a-z]+`),
		extractDoc("two", nil, `two-[a-z]+`),
	})
	SetInstanceExtracts([][]byte{extractDoc("one", nil, `three-[a-z]+`)})
	if got := ExtractRegexps["one"]; len(got) != 1 || !reflect.DeepEqual(got[0].Regexps, []string{`three-[a-z]+`}) {
		t.Fatalf("one after the whole-layer replacement = %v", extractNames(got))
	}
	if _, ok := ExtractRegexps["two"]; ok {
		t.Fatal("two survived a whole-layer replacement")
	}
}

// The custom-<name> template is what makes --extract <new-name> extract; a
// preset with no proton id or tag of its own would otherwise filter the
// scanner down to nothing.
func TestInstanceExtractScansWithItsRegexps(t *testing.T) {
	t.Cleanup(func() { SetInstanceExtracts(nil) })
	if err := LoadTemplates(); err != nil {
		t.Fatalf("LoadTemplates: %v", err)
	}
	if _, err := AddInstanceExtract(extractDoc("hot-extract", nil, `hot-extract-[a-z]+-[0-9]{5}`)); err != nil {
		t.Fatalf("AddInstanceExtract: %v", err)
	}
	EnableExtractors([]string{"hot-extract"})
	t.Cleanup(func() { EnableExtractors(nil) })

	extracted := ProtonExtract([]byte("body hot-extract-a-12345 tail"))
	if len(extracted) != 1 {
		t.Fatalf("ProtonExtract returned %v; want the instance preset's extraction", extracted)
	}
	if got := extracted[0].ExtractResult; !reflect.DeepEqual(got, []string{"hot-extract-a-12345"}) {
		t.Fatalf("extract result = %v", got)
	}
}

func extractSnapshot() map[string][]string {
	out := make(map[string][]string)
	for name, extract := range InstanceExtracts() {
		out[name] = append([]string(nil), extract.Regexps...)
	}
	return out
}

func callWithoutPanic(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("panic: %v", recovered)
		}
	}()
	fn()
}

// A malformed regexp from the brick is a bad input, not a node crash: Add and
// Set return an error and leave the previous instance layer untouched.
func TestInstanceExtractBadRegexIsRejectedWithoutPanic(t *testing.T) {
	t.Cleanup(func() { SetInstanceExtracts(nil) })
	if _, err := AddInstanceExtract(extractDoc("keep", nil, `keep-[a-z]+`)); err != nil {
		t.Fatalf("AddInstanceExtract(keep): %v", err)
	}
	before := extractSnapshot()

	callWithoutPanic(t, func() {
		if _, err := AddInstanceExtract(extractDoc("bad", nil, `(`)); err == nil {
			t.Fatal("AddInstanceExtract accepted a malformed regexp")
		}
	})
	callWithoutPanic(t, func() {
		if err := SetInstanceExtracts([][]byte{extractDoc("bad", nil, `(`)}); err == nil {
			t.Fatal("SetInstanceExtracts accepted a malformed regexp")
		}
	})

	if got := extractSnapshot(); !reflect.DeepEqual(got, before) {
		t.Fatalf("a rejected extract changed the layer: %v; want %v", got, before)
	}
}

// InstanceExtracts hands out copies: changing a returned extractor must not
// change the layer or the lookup index.
func TestInstanceExtractReadsAreCopies(t *testing.T) {
	t.Cleanup(func() { SetInstanceExtracts(nil) })
	if _, err := AddInstanceExtract(extractDoc("hotcopy", nil, `hotcopy-[a-z]+`)); err != nil {
		t.Fatalf("AddInstanceExtract: %v", err)
	}

	got := InstanceExtracts()
	got["hotcopy"].Name = "changed"
	got["hotcopy"].Regexps[0] = "changed"

	again := InstanceExtracts()
	if again["hotcopy"].Name != "hotcopy" {
		t.Fatalf("the layer name was aliased: %q", again["hotcopy"].Name)
	}
	if !reflect.DeepEqual(again["hotcopy"].Regexps, []string{`hotcopy-[a-z]+`}) {
		t.Fatalf("the layer regexps were aliased: %v", again["hotcopy"].Regexps)
	}
	if index := ExtractRegexps["hotcopy"]; len(index) != 1 || index[0].Regexps[0] != `hotcopy-[a-z]+` {
		t.Fatalf("the lookup index was aliased: %v", extractNames(index))
	}
}

// The built-in index is rebuilt in the order the resources were loaded. A tag
// that equals a later name must behave as upstream does (the later name entry
// wins); iterating a map made the result depend on the run.
func TestExtractIndexFollowsBuiltinOrderOnNameTagCollision(t *testing.T) {
	t.Cleanup(func() {
		SetInstanceExtracts(nil)
		if err := LoadTemplates(); err != nil {
			t.Fatalf("LoadTemplates: %v", err)
		}
	})
	alpha := &parsers.Extractor{Name: "alpha", Tags: []string{"beta"}}
	beta := &parsers.Extractor{Name: "beta"}
	for i := 0; i < 100; i++ {
		SnapshotBuiltinExtracts([]*parsers.Extractor{alpha, beta})
		ReloadInstanceExtracts()
		got := ExtractRegexps["beta"]
		if len(got) != 1 || got[0].Name != "beta" {
			t.Fatalf("iteration %d: index[beta] = %v; want the later name entry to win", i, extractNames(got))
		}
	}
}
