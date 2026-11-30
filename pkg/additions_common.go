package pkg

import (
	"strings"
	"sync"

	"github.com/chainreactors/words/mask"
)

// The spray-common layer is the instance rules' overlay on top of the built-in
// mask keywords (4zrcin docs/rules.md). LoadTemplates writes the built-in
// spray_common keys into the words library's global SpecialWords map; this
// layer remembers those keys and re-applies the instance entries, so a keyword
// added by the rule hot-reload brick survives a reload and a deleted one puts
// the built-in value back (or removes the key when there was none).
type commonLayer struct {
	mu       sync.RWMutex
	builtin  map[string][]string
	instance map[string][]string
}

var commons commonLayer

// SnapshotBuiltinCommon remembers the spray_common keywords a LoadTemplates
// call just wrote. Only keys that came from the parsed resource are recorded:
// the per-call suffix/prefix/ext writes are not part of the built-in layer.
func SnapshotBuiltinCommon(keywords map[string]interface{}) {
	commons.mu.Lock()
	defer commons.mu.Unlock()
	commons.builtin = make(map[string][]string, len(keywords))
	for key := range keywords {
		if values, ok := mask.SpecialWords[key]; ok {
			commons.builtin[key] = copyStrings(values)
		}
	}
}

// ReloadInstanceCommon applies the instance layer to SpecialWords. It is
// called at the end of LoadTemplates, after the rebuild.
func ReloadInstanceCommon() {
	commons.mu.Lock()
	defer commons.mu.Unlock()
	applyInstanceCommonLocked()
}

// SetInstanceCommon replaces the instance layer whole and applies it. A key
// that disappears puts the built-in value back, or removes the key when there
// was none.
func SetInstanceCommon(next map[string][]string) {
	normalized := make(map[string][]string, len(next))
	for key, values := range next {
		if key = commonName(key); key != "" {
			normalized[key] = copyStrings(values)
		}
	}
	commons.mu.Lock()
	defer commons.mu.Unlock()
	for key := range commons.instance {
		if _, keep := normalized[key]; !keep {
			restoreCommonLocked(key)
		}
	}
	commons.instance = make(map[string][]string, len(normalized))
	for key, values := range normalized {
		commons.instance[key] = copyStrings(values)
		mask.SpecialWords[key] = copyStrings(values)
	}
}

// AddInstanceCommon adds or replaces one instance keyword.
func AddInstanceCommon(key string, values []string) {
	key = commonName(key)
	if key == "" {
		return
	}
	commons.mu.Lock()
	defer commons.mu.Unlock()
	if mask.SpecialWords == nil {
		mask.SpecialWords = make(map[string][]string)
	}
	if commons.instance == nil {
		commons.instance = make(map[string][]string)
	}
	commons.instance[key] = copyStrings(values)
	mask.SpecialWords[key] = copyStrings(values)
}

// RemoveInstanceCommon removes one instance keyword and puts the built-in value
// back (or removes the key when there is none).
func RemoveInstanceCommon(key string) {
	key = commonName(key)
	commons.mu.Lock()
	defer commons.mu.Unlock()
	delete(commons.instance, key)
	restoreCommonLocked(key)
}

// InstanceCommon returns a copy of the instance layer.
func InstanceCommon() map[string][]string {
	commons.mu.RLock()
	defer commons.mu.RUnlock()
	out := make(map[string][]string, len(commons.instance))
	for key, values := range commons.instance {
		out[key] = copyStrings(values)
	}
	return out
}

func applyInstanceCommonLocked() {
	if mask.SpecialWords == nil {
		mask.SpecialWords = make(map[string][]string)
	}
	for key, values := range commons.instance {
		mask.SpecialWords[key] = copyStrings(values)
	}
}

func restoreCommonLocked(key string) {
	if builtin, ok := commons.builtin[key]; ok {
		mask.SpecialWords[key] = copyStrings(builtin)
		return
	}
	delete(mask.SpecialWords, key)
}

func commonName(key string) string {
	return strings.TrimSpace(key)
}

func copyStrings(values []string) []string {
	if values == nil {
		return nil
	}
	out := make([]string, len(values))
	copy(out, values)
	return out
}
