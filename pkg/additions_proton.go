package pkg

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/chainreactors/neutron/protocols"
	protonTmpl "github.com/chainreactors/proton/template"
	yaml "sigs.k8s.io/yaml/goyaml.v3"
)

// The two proton resource kinds spray consumes: spray_proton (the extraction
// templates loaded at init) and found_keys (the credential templates loaded by
// --keys). Both are keyed by the template id and both can be overlaid with
// instance templates. The instance layer stores the raw YAML docs (the brick
// reads them from files); the spray library compiles them. The spray_proton
// overlay is re-applied to the live proton set after every LoadProtonTemplates
// rebuild; the found_keys overlay is prepended to the built-in docs on each
// --keys load, which the pseudo-command's per-call snapshot discards again.
//
// Lock order: protonMu (the live global set) before protons.mu (the layer).
// Add/Remove/Set release protons.mu before taking protonMu.
const (
	ProtonKindSprayProton = "spray_proton"
	ProtonKindFoundKeys   = "found_keys"
)

type protonLayer struct {
	mu       sync.RWMutex
	builtin  []*protonTmpl.Template
	docs     map[string]map[string][]byte
	compiled map[string]map[string]*protonTmpl.Template
}

var protons protonLayer

func normalizeProtonKind(kind string) (string, error) {
	switch strings.TrimSpace(kind) {
	case ProtonKindSprayProton, "spray-proton":
		return ProtonKindSprayProton, nil
	case ProtonKindFoundKeys, "found-keys":
		return ProtonKindFoundKeys, nil
	default:
		return "", fmt.Errorf("unknown proton kind %q", kind)
	}
}

// SnapshotBuiltinProtons remembers the templates a LoadProtonTemplates call
// just compiled, before the instance layer is applied on top. LoadProtonTemplates
// calls the locked form directly.
func SnapshotBuiltinProtons() {
	protonMu.Lock()
	defer protonMu.Unlock()
	snapshotBuiltinProtonsLocked()
}

func snapshotBuiltinProtonsLocked() {
	protons.mu.Lock()
	defer protons.mu.Unlock()
	protons.builtin = append([]*protonTmpl.Template(nil), protonTemplates...)
}

// ReloadInstanceProtons re-applies the spray_proton instance layer to the live
// proton set. LoadProtonTemplates calls the locked form directly.
func ReloadInstanceProtons() {
	protonMu.Lock()
	defer protonMu.Unlock()
	reloadInstanceProtonsLocked()
}

// reloadInstanceProtonsLocked assumes the caller holds protonMu; it takes the
// layer lock only long enough to copy the built-in and instance templates.
func reloadInstanceProtonsLocked() {
	protons.mu.RLock()
	builtin := protons.builtin
	instance := make(map[string]*protonTmpl.Template, len(protons.compiled[ProtonKindSprayProton]))
	for id, tmpl := range protons.compiled[ProtonKindSprayProton] {
		instance[id] = tmpl
	}
	protons.mu.RUnlock()
	if builtin == nil {
		return
	}

	drop := make(map[string]bool, len(instance))
	for id := range instance {
		drop[id] = true
	}
	templates := make([]*protonTmpl.Template, 0, len(builtin)+len(instance))
	for _, tmpl := range builtin {
		if tmpl == nil || drop[tmpl.Id] {
			continue
		}
		templates = append(templates, tmpl)
	}
	for _, tmpl := range instance {
		templates = append(templates, tmpl)
	}

	protonTemplates = templates
	rebuildProtonIndexLocked()
	rebuildScanner()
}

func rebuildProtonIndexLocked() {
	protonTemplateMap = make(map[string]*protonTmpl.Template, len(protonTemplates))
	protonTagMap = make(map[string][]string)
	for _, tmpl := range protonTemplates {
		if tmpl == nil {
			continue
		}
		protonTemplateMap[tmpl.Id] = tmpl
		for _, tag := range tmpl.GetTags() {
			tag = strings.TrimSpace(tag)
			if tag != "" {
				protonTagMap[tag] = append(protonTagMap[tag], tmpl.Id)
			}
		}
	}
}

func compileProtonDoc(doc []byte) (*protonTmpl.Template, error) {
	var tmpl protonTmpl.Template
	if err := yaml.Unmarshal(doc, &tmpl); err != nil {
		return nil, err
	}
	if len(tmpl.RequestsFile) == 0 {
		return nil, fmt.Errorf("template %s has no file requests", tmpl.Id)
	}
	opts := &protocols.ExecuterOptions{Options: &protocols.Options{}}
	if err := tmpl.Compile(opts); err != nil {
		return nil, err
	}
	return &tmpl, nil
}

// AddInstanceProton adds or replaces one proton template. The id defaults to
// the compiled template's own id; the doc is the raw YAML of one template.
func AddInstanceProton(kind, id string, doc []byte) error {
	kind, err := normalizeProtonKind(kind)
	if err != nil {
		return err
	}
	tmpl, err := compileProtonDoc(doc)
	if err != nil {
		return err
	}
	if id = strings.TrimSpace(id); id == "" {
		id = tmpl.Id
	}
	if id == "" {
		return fmt.Errorf("proton template has no id")
	}
	protons.mu.Lock()
	if protons.docs == nil {
		protons.docs = make(map[string]map[string][]byte, 2)
		protons.compiled = make(map[string]map[string]*protonTmpl.Template, 2)
	}
	if protons.docs[kind] == nil {
		protons.docs[kind] = make(map[string][]byte)
		protons.compiled[kind] = make(map[string]*protonTmpl.Template)
	}
	protons.docs[kind][id] = append([]byte(nil), doc...)
	protons.compiled[kind][id] = tmpl
	protons.mu.Unlock()

	if kind == ProtonKindSprayProton {
		ReloadInstanceProtons()
	}
	return nil
}

// AddInstanceProtonAuto routes the doc by its tags: a template tagged keys is
// a found_keys template, everything else is a spray_proton template. A caller
// that knows the kind from its own context should call AddInstanceProton.
func AddInstanceProtonAuto(id string, doc []byte) error {
	return AddInstanceProton(ProtonKindOf(doc), id, doc)
}

// ProtonKindOf returns the proton resource kind a template document belongs
// to: found_keys when its tags contain keys, spray_proton otherwise.
func ProtonKindOf(doc []byte) string {
	var tmpl protonTmpl.Template
	if err := yaml.Unmarshal(doc, &tmpl); err != nil {
		return ProtonKindSprayProton
	}
	for _, tag := range tmpl.GetTags() {
		if strings.EqualFold(strings.TrimSpace(tag), "keys") {
			return ProtonKindFoundKeys
		}
	}
	return ProtonKindSprayProton
}

// RemoveInstanceProton removes one instance template and, for spray_proton,
// puts the built-in of the same id back into the live set.
func RemoveInstanceProton(kind, id string) {
	kind, err := normalizeProtonKind(kind)
	if err != nil {
		return
	}
	id = strings.TrimSpace(id)
	protons.mu.Lock()
	if protons.docs[kind] != nil {
		delete(protons.docs[kind], id)
		delete(protons.compiled[kind], id)
	}
	protons.mu.Unlock()

	if kind == ProtonKindSprayProton {
		ReloadInstanceProtons()
	}
}

// SetInstanceProtons replaces one kind's instance layer whole. Every document
// is compiled first; a bad document rejects the whole replacement.
func SetInstanceProtons(kind string, next map[string][]byte) error {
	kind, err := normalizeProtonKind(kind)
	if err != nil {
		return err
	}
	docs := make(map[string][]byte, len(next))
	compiled := make(map[string]*protonTmpl.Template, len(next))
	ids := make([]string, 0, len(next))
	for id := range next {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		tmpl, err := compileProtonDoc(next[id])
		if err != nil {
			return err
		}
		if id = strings.TrimSpace(id); id == "" {
			id = tmpl.Id
		}
		docs[id] = append([]byte(nil), next[id]...)
		compiled[id] = tmpl
	}
	protons.mu.Lock()
	if protons.docs == nil {
		protons.docs = make(map[string]map[string][]byte, 2)
		protons.compiled = make(map[string]map[string]*protonTmpl.Template, 2)
	}
	protons.docs[kind] = docs
	protons.compiled[kind] = compiled
	protons.mu.Unlock()

	if kind == ProtonKindSprayProton {
		ReloadInstanceProtons()
	}
	return nil
}

// InstanceProtons returns a copy of one kind's instance documents.
func InstanceProtons(kind string) map[string][]byte {
	kind, err := normalizeProtonKind(kind)
	if err != nil {
		return nil
	}
	protons.mu.RLock()
	defer protons.mu.RUnlock()
	out := make(map[string][]byte, len(protons.docs[kind]))
	for id, doc := range protons.docs[kind] {
		out[id] = append([]byte(nil), doc...)
	}
	return out
}

// instanceProtonDocs returns one kind's instance documents in id order;
// LoadFoundKeys prepends them to the built-in docs.
func instanceProtonDocs(kind string) [][]byte {
	protons.mu.RLock()
	defer protons.mu.RUnlock()
	source := protons.docs[kind]
	if len(source) == 0 {
		return nil
	}
	ids := make([]string, 0, len(source))
	for id := range source {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	docs := make([][]byte, 0, len(ids))
	for _, id := range ids {
		docs = append(docs, append([]byte(nil), source[id]...))
	}
	return docs
}
