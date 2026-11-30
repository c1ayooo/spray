package pkg

import (
	"strings"
	"testing"

	"github.com/chainreactors/words/mask"
)

func protonDoc(id, name, marker, secret string) string {
	return "id: " + id + "\n" +
		"info:\n  name: " + name + "\n  severity: info\n  tags: keys\n" +
		"file:\n  - extensions:\n      - all\n" +
		"    matchers:\n      - type: regex\n        regex:\n          - " + marker + "\n" +
		"    extractors:\n      - type: regex\n        regex:\n          - " + secret + "\n"
}

func firstBuiltinSprayProton(t *testing.T) string {
	t.Helper()
	for id := range protonTemplateMap {
		if id != "" {
			return id
		}
	}
	t.Fatal("no built-in spray_proton template loaded")
	return ""
}

// The proton instance layer covers a built-in id, restores it, survives a
// LoadProtonTemplates rebuild, and keeps the found_keys layer separate.
func TestInstanceProtonsCoverRestoreAndSurviveReload(t *testing.T) {
	t.Cleanup(func() {
		SetInstanceProtons(ProtonKindSprayProton, nil)
		SetInstanceProtons(ProtonKindFoundKeys, nil)
		_ = LoadTemplates()
	})
	if err := LoadTemplates(); err != nil {
		t.Fatalf("LoadTemplates: %v", err)
	}

	const instanceID = "hot-instance-proton"
	doc := []byte(protonDoc(instanceID, "hot instance", "hot-instance-marker", "hot-instance-secret-[0-9a-f]{8}"))
	if err := AddInstanceProton(ProtonKindSprayProton, instanceID, doc); err != nil {
		t.Fatalf("AddInstanceProton: %v", err)
	}
	if protonTemplateMap[instanceID] == nil {
		t.Fatal("the instance proton template is not in the live set")
	}
	if got := InstanceProtons(ProtonKindSprayProton); len(got) != 1 || string(got[instanceID]) != string(doc) {
		t.Fatalf("InstanceProtons = %d docs", len(got))
	}

	// A rebuild resets the live set and the layer puts the instance back.
	if err := LoadTemplates(); err != nil {
		t.Fatalf("LoadTemplates after an instance entry: %v", err)
	}
	if protonTemplateMap[instanceID] == nil {
		t.Fatal("the instance proton template did not survive LoadTemplates")
	}

	// Cover a built-in id: the instance name wins; removing it restores the
	// built-in template of the same id.
	builtinID := firstBuiltinSprayProton(t)
	builtinName := protonTemplateMap[builtinID].Info.Name
	cover := []byte(protonDoc(builtinID, "instance cover", "cover-marker", "cover-secret-[0-9a-f]{8}"))
	if err := AddInstanceProton(ProtonKindSprayProton, builtinID, cover); err != nil {
		t.Fatalf("cover built-in proton: %v", err)
	}
	if got := protonTemplateMap[builtinID].Info.Name; got != "instance cover" {
		t.Fatalf("covered template name = %q; want the instance", got)
	}
	RemoveInstanceProton(ProtonKindSprayProton, builtinID)
	if got := protonTemplateMap[builtinID].Info.Name; got != builtinName {
		t.Fatalf("restored template name = %q; want the built-in %q", got, builtinName)
	}
	RemoveInstanceProton(ProtonKindSprayProton, instanceID)
	if protonTemplateMap[instanceID] != nil {
		t.Fatal("a removed instance proton template is still live")
	}

	// found_keys is a separate layer: it appears when LoadFoundKeys builds the
	// per-call set, and the per-call snapshot restores the base.
	const foundID = "hot-found-keys"
	foundDoc := []byte(protonDoc(foundID, "hot found keys", "hot-found-marker", "hot-found-secret-[0-9a-f]{8}"))
	if err := AddInstanceProton(ProtonKindFoundKeys, foundID, foundDoc); err != nil {
		t.Fatalf("AddInstanceProton(found_keys): %v", err)
	}
	restore := SnapshotPseudoCommandState()
	mask.SpecialWords["suffix"] = []string{"per-call"}
	if err := LoadFoundKeys(); err != nil {
		t.Fatalf("LoadFoundKeys: %v", err)
	}
	if protonTemplateMap[foundID] == nil {
		t.Fatal("the instance found_keys template is not in the --keys set")
	}
	EnableExtractors([]string{"keys"})
	restore()
	if _, ok := mask.SpecialWords["suffix"]; ok {
		t.Fatal("the per-call suffix survived the snapshot restore")
	}
	if protonTemplateMap[foundID] != nil {
		t.Fatal("the per-call found_keys template survived the snapshot restore")
	}
	if strings.Contains(strings.Join(ProtonExtractorNames(), ","), foundID) {
		t.Fatal("the found_keys instance id is still in the base proton names")
	}
}

func TestProtonKindOf(t *testing.T) {
	keys := []byte(protonDoc("k", "k", "m", "s"))
	if got := ProtonKindOf(keys); got != ProtonKindFoundKeys {
		t.Fatalf("ProtonKindOf(keys doc) = %q", got)
	}
	spray := []byte(strings.ReplaceAll(string(keys), "tags: keys", "tags: cloud"))
	if got := ProtonKindOf(spray); got != ProtonKindSprayProton {
		t.Fatalf("ProtonKindOf(spray doc) = %q", got)
	}
}
