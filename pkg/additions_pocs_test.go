package pkg

import (
	"testing"

	"github.com/chainreactors/neutron/templates"
)

func pocIDs() []string {
	neutronMu.RLock()
	defer neutronMu.RUnlock()
	ids := make([]string, 0, len(neutronTemplates))
	for _, tpl := range neutronTemplates {
		if tpl != nil {
			ids = append(ids, tpl.Id)
		}
	}
	return ids
}

// The POC source is read again on every load: a hot add/remove in the sdk
// neutron engine is visible on the next call, and clearing the source restores
// the upstream resource load.
func TestLoadPocTemplatesUsesLiveSource(t *testing.T) {
	first := &templates.Template{Id: "source-a", Fingers: []string{"finger-a"}}
	second := &templates.Template{Id: "source-b", Fingers: []string{"finger-b"}}
	current := []*templates.Template{first}
	SetPocSource(func() []*templates.Template { return current })
	t.Cleanup(func() { SetPocSource(nil) })

	if err := LoadPocTemplates(""); err != nil {
		t.Fatalf("LoadPocTemplates: %v", err)
	}
	if got := pocIDs(); len(got) != 1 || got[0] != "source-a" {
		t.Fatalf("first load = %v, want [source-a]", got)
	}

	current = []*templates.Template{second}
	if err := LoadPocTemplates(""); err != nil {
		t.Fatalf("second LoadPocTemplates: %v", err)
	}
	if got := pocIDs(); len(got) != 1 || got[0] != "source-b" {
		t.Fatalf("second load = %v, want [source-b] (snapshot?)", got)
	}

	// Clearing the source falls back to the resource bytes. A minimal
	// provider keeps the assertion independent of whether this checkout embeds
	// neutron data.
	SetResourceProvider(func(typ string) []byte {
		if typ == "neutron" {
			return []byte("- id: builtin-a\n  info:\n    name: builtin-a\n    severity: info\n  http:\n    - method: GET\n      path:\n        - \"{{BaseURL}}/\"\n")
		}
		return nil
	})
	t.Cleanup(ResetResourceProvider)
	SetPocSource(nil)
	if err := LoadPocTemplates(""); err != nil {
		t.Fatalf("LoadPocTemplates after clearing the source: %v", err)
	}
	ids := pocIDs()
	if len(ids) != 1 || ids[0] != "builtin-a" {
		t.Fatalf("nil source loaded %v, want the provider's builtin-a", ids)
	}
}
