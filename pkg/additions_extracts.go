package pkg

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/chainreactors/neutron/operators"
	"github.com/chainreactors/neutron/protocols"
	"github.com/chainreactors/proton/proton/file"
	protonTmpl "github.com/chainreactors/proton/template"
	"github.com/chainreactors/utils/parsers"
	yaml "sigs.k8s.io/yaml/goyaml.v3"
)

// The extract layer is the instance extract presets' overlay on top of the
// built-in presets (4zrcin docs/rules.md). LoadTemplates rebuilds
// ExtractRegexps from the resource bytes on every call; this layer remembers
// the built-ins of that rebuild and re-applies the instance entries, so a
// preset added by the rule hot-reload brick survives a reload and a deleted
// one really goes away. The name is the identity: an instance preset with a
// built-in name replaces it, and removing it puts the built-in back.
//
// `spray --extract <name>` resolves a preset name through the proton template
// set (id spray-<name>, id <name>, or tag <name>). The instance layer also
// registers each instance preset as a proton template custom-<name>, so a name
// that is not one of those still extracts with the preset's regexps.
type extractLayer struct {
	mu         sync.RWMutex
	builtin    []*parsers.Extractor
	instance   map[string]*parsers.Extractor
	registered map[string]struct{} // proton template ids this layer added
}

var extracts extractLayer

// SnapshotBuiltinExtracts remembers the preset list a LoadTemplates call just
// built, before the instance layer is applied on top. It is called by
// LoadTemplates; a standalone spray keeps working when it never runs.
func SnapshotBuiltinExtracts(builtin []*parsers.Extractor) {
	extracts.mu.Lock()
	defer extracts.mu.Unlock()
	extracts.builtin = extracts.builtin[:0]
	for _, extract := range builtin {
		if extract == nil || strings.TrimSpace(extract.Name) == "" {
			continue
		}
		extracts.builtin = append(extracts.builtin, extract)
	}
}

// ReloadInstanceExtracts applies the instance layer to the current
// ExtractRegexps. It is called at the end of LoadTemplates, after the rebuild
// and after the proton templates are loaded (the instance presets register
// their extractors there); callers may also call it on their own.
func ReloadInstanceExtracts() {
	extracts.mu.Lock()
	defer extracts.mu.Unlock()
	applyInstanceExtractsLocked()
}

// SetInstanceExtracts replaces the instance layer whole and applies it. Each
// doc is one extract YAML list; the name is the identity, so a later doc (or a
// later entry in the same doc) wins. An entry that disappears puts the
// built-in of the same name back.
func SetInstanceExtracts(docs [][]byte) error {
	next := make(map[string]*parsers.Extractor)
	for _, doc := range docs {
		parsed, err := parseExtractDocs(doc)
		if err != nil {
			return err
		}
		for _, extract := range parsed {
			next[extract.Name] = extract
		}
	}
	extracts.mu.Lock()
	defer extracts.mu.Unlock()
	extracts.instance = next
	applyInstanceExtractsLocked()
	return nil
}

// AddInstanceExtract adds or replaces the presets of one extract doc. The next
// spray call that names one reads it from ExtractRegexps (or scans it as the
// custom-<name> proton template). It returns the names the doc carried.
func AddInstanceExtract(doc []byte) ([]string, error) {
	parsed, err := parseExtractDocs(doc)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(parsed))
	extracts.mu.Lock()
	if extracts.instance == nil {
		extracts.instance = make(map[string]*parsers.Extractor)
	}
	for _, extract := range parsed {
		extracts.instance[extract.Name] = extract
		names = append(names, extract.Name)
	}
	applyInstanceExtractsLocked()
	extracts.mu.Unlock()
	return names, nil
}

// RemoveInstanceExtract drops one instance preset; the built-in of the same
// name, if any, comes back.
func RemoveInstanceExtract(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	extracts.mu.Lock()
	defer extracts.mu.Unlock()
	delete(extracts.instance, name)
	applyInstanceExtractsLocked()
}

// InstanceExtracts returns a copy of the instance layer's name index.
func InstanceExtracts() map[string]*parsers.Extractor {
	extracts.mu.RLock()
	defer extracts.mu.RUnlock()
	next := make(map[string]*parsers.Extractor, len(extracts.instance))
	for name, extract := range extracts.instance {
		next[name] = cloneExtract(extract)
	}
	return next
}

func applyInstanceExtractsLocked() {
	ExtractRegexps = make(parsers.Extractors)
	for _, extract := range extracts.builtin {
		if _, overridden := extracts.instance[extract.Name]; overridden {
			continue
		}
		indexExtractLocked(extract)
	}
	instanceNames := make([]string, 0, len(extracts.instance))
	for name := range extracts.instance {
		instanceNames = append(instanceNames, name)
	}
	sort.Strings(instanceNames)
	for _, name := range instanceNames {
		indexExtractLocked(extracts.instance[name])
	}
	registerInstanceExtractTemplatesLocked()
}

// indexExtractLocked rebuilds the name and tag entries of one preset.
func indexExtractLocked(extract *parsers.Extractor) {
	ExtractRegexps[extract.Name] = []*parsers.Extractor{extract}
	for _, tag := range extract.Tags {
		ExtractRegexps[tag] = append(ExtractRegexps[tag], extract)
	}
}

// registerInstanceExtractTemplatesLocked re-registers the instance presets as
// proton templates custom-<name>. LoadProtonTemplates resets the proton set on
// every LoadTemplates call, so this runs after it; without the registration
// `--extract <new-name>` would filter the scanner down to a template that does
// not exist and extract nothing.
func registerInstanceExtractTemplatesLocked() {
	protonMu.Lock()
	defer protonMu.Unlock()
	if protonTemplateMap == nil {
		extracts.registered = nil
		return
	}
	want := make(map[string]struct{}, len(extracts.instance))
	for name := range extracts.instance {
		want["custom-"+name] = struct{}{}
	}
	changed := false
	// Drop the templates this layer registered last time that are gone now.
	for id := range extracts.registered {
		if _, keep := want[id]; keep {
			continue
		}
		removeProtonTemplateLocked(id)
		changed = true
	}
	// Re-register every current instance preset, replacing its old template.
	for name, extract := range extracts.instance {
		id := "custom-" + name
		removeProtonTemplateLocked(id)
		req := &file.Request{Extensions: []string{"all"}}
		for _, pattern := range extract.Regexps {
			req.Operators.Extractors = append(req.Operators.Extractors, &operators.Extractor{
				Name:  name,
				Type:  "regex",
				Regex: []string{pattern},
			})
		}
		opts := &protocols.ExecuterOptions{Options: &protocols.Options{}}
		if err := req.Compile(opts); err != nil {
			continue
		}
		tmpl := &protonTmpl.Template{
			Id:           id,
			RequestsFile: []*file.Request{req},
		}
		tmpl.Info.Name = name
		tmpl.Info.Severity = "info"
		tmpl.Info.Tags = "spray, custom"
		protonTemplates = append(protonTemplates, tmpl)
		protonTemplateMap[id] = tmpl
		changed = true
	}
	extracts.registered = want
	if changed {
		rebuildScanner()
	}
}

// removeProtonTemplateLocked removes one proton template id from the template
// set. The template set may have been rebuilt since the id was registered, so
// a missing id is not an error.
func removeProtonTemplateLocked(id string) {
	delete(protonTemplateMap, id)
	for i := 0; i < len(protonTemplates); i++ {
		if protonTemplates[i] != nil && protonTemplates[i].Id == id {
			protonTemplates = append(protonTemplates[:i], protonTemplates[i+1:]...)
			i--
		}
	}
}

// cloneExtract copies one preset so a reader cannot change the layer or the
// lookup index through the returned pointer.
func cloneExtract(extract *parsers.Extractor) *parsers.Extractor {
	if extract == nil {
		return nil
	}
	return &parsers.Extractor{
		Name:            extract.Name,
		Regexps:         append([]string(nil), extract.Regexps...),
		Tags:            append([]string(nil), extract.Tags...),
		CompiledRegexps: append([]*regexp.Regexp(nil), extract.CompiledRegexps...),
		Cases:           append([]string(nil), extract.Cases...),
	}
}

// compileExtract turns parsers.Extractor.Compile's panic on a bad pattern into
// an error, so a malformed instance file is rejected instead of crashing the
// scan node.
func compileExtract(extract *parsers.Extractor) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("extract %q: %v", extract.Name, recovered)
		}
	}()
	extract.Compile()
	return nil
}

// parseExtractDocs reads one extract YAML list and compiles its presets.
func parseExtractDocs(doc []byte) ([]*parsers.Extractor, error) {
	var parsed []*parsers.Extractor
	if err := yaml.Unmarshal(doc, &parsed); err != nil {
		return nil, err
	}
	extracts := make([]*parsers.Extractor, 0, len(parsed))
	for _, extract := range parsed {
		if extract == nil {
			continue
		}
		extract.Name = strings.TrimSpace(extract.Name)
		if extract.Name == "" {
			continue
		}
		if err := compileExtract(extract); err != nil {
			return nil, err
		}
		extracts = append(extracts, extract)
	}
	return extracts, nil
}
