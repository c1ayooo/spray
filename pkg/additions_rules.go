package pkg

import (
	"strings"
	"sync"
)

// The spray-rule layer is the instance rules' overlay on top of the built-in
// rule presets (4zrcin docs/rules.md). LoadTemplates rebuilds Rules from the
// resource bytes on every call; this layer remembers the built-ins of that
// rebuild and re-applies the instance entries, so a rule added by the rule
// hot-reload brick survives a reload and a deleted one really goes away.
type ruleLayer struct {
	mu       sync.RWMutex
	builtin  map[string]string
	instance map[string]string
}

var rules ruleLayer

// SnapshotBuiltinRules remembers the rule presets a LoadTemplates call just
// built, before the instance layer is applied on top. It is called by
// LoadTemplates; a standalone spray keeps working when it never runs.
func SnapshotBuiltinRules() {
	rules.mu.Lock()
	defer rules.mu.Unlock()
	rules.builtin = make(map[string]string, len(Rules))
	for name, text := range Rules {
		rules.builtin[name] = text
	}
}

// ReloadInstanceRules applies the instance layer to the current Rules. It is
// called at the end of LoadTemplates, after the rebuild, so a reset does not
// drop the instance entries; callers may also call it on their own.
func ReloadInstanceRules() {
	rules.mu.Lock()
	defer rules.mu.Unlock()
	applyInstanceRulesLocked()
}

// SetInstanceRules replaces the instance layer whole and applies it. Names are
// compared with the .rule suffix trimmed, the way spray loads them; an entry
// that disappears puts the built-in of the same name back.
func SetInstanceRules(next map[string]string) {
	normalized := make(map[string]string, len(next))
	for name, text := range next {
		if name = ruleName(name); name != "" {
			normalized[name] = text
		}
	}
	rules.mu.Lock()
	defer rules.mu.Unlock()
	for name := range rules.instance {
		if _, keep := normalized[name]; !keep {
			restoreRuleLocked(name)
		}
	}
	rules.instance = make(map[string]string, len(normalized))
	for name, text := range normalized {
		rules.instance[name] = text
		Rules[name] = text
	}
}

// AddInstanceRule adds or replaces one instance rule. The next spray call that
// names it reads it from Rules.
func AddInstanceRule(name, text string) {
	name = ruleName(name)
	if name == "" {
		return
	}
	rules.mu.Lock()
	defer rules.mu.Unlock()
	if Rules == nil {
		Rules = make(map[string]string)
	}
	if rules.instance == nil {
		rules.instance = make(map[string]string)
	}
	rules.instance[name] = text
	Rules[name] = text
}

// RemoveInstanceRule removes one instance rule and puts the built-in of the
// same name back (or removes the name when there is none).
func RemoveInstanceRule(name string) {
	name = ruleName(name)
	rules.mu.Lock()
	defer rules.mu.Unlock()
	delete(rules.instance, name)
	restoreRuleLocked(name)
}

// InstanceRules returns a copy of the instance layer.
func InstanceRules() map[string]string {
	rules.mu.RLock()
	defer rules.mu.RUnlock()
	out := make(map[string]string, len(rules.instance))
	for name, text := range rules.instance {
		out[name] = text
	}
	return out
}

func applyInstanceRulesLocked() {
	if Rules == nil {
		Rules = make(map[string]string)
	}
	for name, text := range rules.instance {
		Rules[name] = text
	}
}

func restoreRuleLocked(name string) {
	if Rules == nil {
		return
	}
	if builtin, ok := rules.builtin[name]; ok {
		Rules[name] = builtin
		return
	}
	delete(Rules, name)
}

func ruleName(name string) string {
	return strings.TrimSuffix(strings.TrimSpace(name), ".rule")
}
