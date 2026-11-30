package pkg

import (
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
	specialWords      map[string][]string
	protonTemplates   []*protonTmpl.Template
	protonTemplateMap map[string]*protonTmpl.Template
	protonTagMap      map[string][]string
	protonScanner     *file.Scanner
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
	}
}
