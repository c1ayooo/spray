package pkg

import (
	"github.com/chainreactors/neutron/templates"
	"github.com/chainreactors/proton/proton/file"
	protonTmpl "github.com/chainreactors/proton/template"
	"github.com/chainreactors/words/mask"
)

// The pseudo-command's per-call flags (--keys, --prefix/--suffix/--ext, and a
// per-call --extract-config) write package globals: the words mask keywords and
// the proton template set/scanner. They must not outlive the invocation. The
// command takes this snapshot before Prepare and restores it on the way out;
// the instance layers themselves are separate maps and stay in the baseline.
type pseudoCommandState struct {
	specialWords          map[string][]string
	protonTemplates       []*protonTmpl.Template
	protonTemplateMap     map[string]*protonTmpl.Template
	protonTagMap          map[string][]string
	protonScanner         *file.Scanner
	neutronTemplates      []*templates.Template
	neutronFingerMap      map[string][]*templates.Template
	neutronBruteMap       map[string][]*templates.Template
	neutronEnabled        bool
	neutronPocMode        PocMode
	enableAllFingerEngine bool
}

// SnapshotPseudoCommandState returns the restore function the command defers.
func SnapshotPseudoCommandState() func() {
	state := pseudoCommandState{
		specialWords: make(map[string][]string, len(mask.SpecialWords)),
	}
	for key, values := range mask.SpecialWords {
		state.specialWords[key] = copyStrings(values)
	}

	protonMu.RLock()
	state.protonTemplates = append([]*protonTmpl.Template(nil), protonTemplates...)
	state.protonTemplateMap = make(map[string]*protonTmpl.Template, len(protonTemplateMap))
	for id, tmpl := range protonTemplateMap {
		state.protonTemplateMap[id] = tmpl
	}
	state.protonTagMap = make(map[string][]string, len(protonTagMap))
	for tag, ids := range protonTagMap {
		state.protonTagMap[tag] = append([]string(nil), ids...)
	}
	state.protonScanner = ProtonScanner
	protonMu.RUnlock()

	neutronMu.RLock()
	state.neutronTemplates = append([]*templates.Template(nil), neutronTemplates...)
	state.neutronFingerMap = copyTemplateSlices(neutronFingerMap)
	state.neutronBruteMap = copyTemplateSlices(neutronBruteMap)
	neutronMu.RUnlock()
	state.neutronEnabled = NeutronEnabled
	state.neutronPocMode = NeutronPocMode
	state.enableAllFingerEngine = EnableAllFingerEngine

	return func() {
		for key := range mask.SpecialWords {
			delete(mask.SpecialWords, key)
		}
		for key, values := range state.specialWords {
			mask.SpecialWords[key] = values
		}

		protonMu.Lock()
		protonTemplates = state.protonTemplates
		protonTemplateMap = state.protonTemplateMap
		protonTagMap = state.protonTagMap
		ProtonScanner = state.protonScanner
		protonMu.Unlock()

		neutronMu.Lock()
		neutronTemplates = state.neutronTemplates
		neutronFingerMap = state.neutronFingerMap
		neutronBruteMap = state.neutronBruteMap
		neutronMu.Unlock()
		NeutronEnabled = state.neutronEnabled
		NeutronPocMode = state.neutronPocMode
		EnableAllFingerEngine = state.enableAllFingerEngine
	}
}

// copyTemplateSlices copies the template-list values so a per-call replace
// cannot mutate the snapshot through a shared slice.
func copyTemplateSlices(source map[string][]*templates.Template) map[string][]*templates.Template {
	out := make(map[string][]*templates.Template, len(source))
	for key, values := range source {
		out[key] = append([]*templates.Template(nil), values...)
	}
	return out
}
