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
