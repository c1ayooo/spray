package pkg

import (
	"strings"
	"sync"
)

// The dictionary layer is the instance rules' overlay on top of the built-in
// dictionaries (4zrcin docs/rules.md). LoadTemplates rebuilds Dicts from the
// resource bytes on every call; this layer remembers the built-ins of that
// rebuild and re-applies the instance entries, so an entry added by the rule
// hot-reload brick survives a reload and a deleted one really goes away.
type dictLayer struct {
	mu       sync.RWMutex
	builtin  map[string][]string
	instance map[string][]string
}

var dicts dictLayer

// SnapshotBuiltinDicts remembers the dictionaries a LoadTemplates call just
// built, before the instance layer is applied on top. It is called by
// LoadTemplates; a standalone spray keeps working when it never runs.
func SnapshotBuiltinDicts() {
	dicts.mu.Lock()
	defer dicts.mu.Unlock()
	dicts.builtin = make(map[string][]string, len(Dicts))
	for name, words := range Dicts {
		dicts.builtin[name] = copyWords(words)
	}
}

// ReloadInstanceDicts applies the instance layer to the current Dicts. It is
// called at the end of LoadTemplates, after the rebuild, so a reset does not
// drop the instance entries; callers may also call it on their own.
func ReloadInstanceDicts() {
	dicts.mu.Lock()
	defer dicts.mu.Unlock()
	applyInstanceDictsLocked()
}

// SetInstanceDicts replaces the instance layer whole and applies it. Names
// are compared with the .txt suffix trimmed, the way spray loads them; an
// entry that disappears puts the built-in of the same name back.
func SetInstanceDicts(next map[string][]string) {
	normalized := make(map[string][]string, len(next))
	for name, words := range next {
		if name = dictName(name); name != "" {
			normalized[name] = words
		}
	}
	dicts.mu.Lock()
	defer dicts.mu.Unlock()
	for name := range dicts.instance {
		if _, keep := normalized[name]; !keep {
			restoreDictLocked(name)
		}
	}
	dicts.instance = make(map[string][]string, len(normalized))
	for name, words := range normalized {
		dicts.instance[name] = copyWords(words)
		Dicts[name] = copyWords(words)
	}
}

// AddInstanceDict adds or replaces one instance dictionary. The next spray
// call that names it reads it from Dicts.
func AddInstanceDict(name string, words []string) {
	name = dictName(name)
	if name == "" {
		return
	}
	dicts.mu.Lock()
	defer dicts.mu.Unlock()
	if Dicts == nil {
		Dicts = make(map[string][]string)
	}
	if dicts.instance == nil {
		dicts.instance = make(map[string][]string)
	}
	dicts.instance[name] = copyWords(words)
	Dicts[name] = copyWords(words)
}

// RemoveInstanceDict removes one instance dictionary and puts the built-in of
// the same name back (or removes the name when there is none).
func RemoveInstanceDict(name string) {
	name = dictName(name)
	dicts.mu.Lock()
	defer dicts.mu.Unlock()
	delete(dicts.instance, name)
	restoreDictLocked(name)
}

// InstanceDicts returns a copy of the instance layer, for a caller that wants
// to inspect or replay it.
func InstanceDicts() map[string][]string {
	dicts.mu.RLock()
	defer dicts.mu.RUnlock()
	out := make(map[string][]string, len(dicts.instance))
	for name, words := range dicts.instance {
		out[name] = copyWords(words)
	}
	return out
}

func applyInstanceDictsLocked() {
	if Dicts == nil {
		Dicts = make(map[string][]string)
	}
	for name, words := range dicts.instance {
		Dicts[name] = copyWords(words)
	}
}

func restoreDictLocked(name string) {
	if Dicts == nil {
		return
	}
	if builtin, ok := dicts.builtin[name]; ok {
		Dicts[name] = copyWords(builtin)
		return
	}
	delete(Dicts, name)
}

func dictName(name string) string {
	return strings.TrimSuffix(strings.TrimSpace(name), ".txt")
}

func copyWords(words []string) []string {
	if words == nil {
		return nil
	}
	out := make([]string, len(words))
	copy(out, words)
	return out
}
