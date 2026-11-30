package pkg

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/chainreactors/logs"
	"github.com/chainreactors/neutron/protocols"
	"github.com/chainreactors/neutron/templates"
	yaml "sigs.k8s.io/yaml/goyaml.v3"
)

// The pseudo-command loads its POC set in BuildPlugin (--poc) from the
// resource bytes or a --poc-config directory. A runtime owner (the sdk neutron
// engine, which also holds the instance POCs) registers a live source here;
// LoadPocTemplates then uses the source's current templates instead. The source
// is a closure, not a snapshot: a hot add/remove/reload is visible on the next
// call. A nil source keeps the upstream resource/dir behavior.
var (
	pocSourceMu sync.RWMutex
	pocSource   func() []*templates.Template
)

// SetPocSource registers the live POC template source. It is a pure addition:
// callers that never set a source keep the upstream behavior.
func SetPocSource(source func() []*templates.Template) {
	pocSourceMu.Lock()
	pocSource = source
	pocSourceMu.Unlock()
}

func injectedPocTemplates() []*templates.Template {
	pocSourceMu.RLock()
	source := pocSource
	pocSourceMu.RUnlock()
	if source == nil {
		return nil
	}
	return source()
}

// LoadPocTemplates loads the per-command POC set. With a runtime source the
// source's current templates are copied (the source slice is never written)
// and, when dir is set, the directory's templates are parsed fresh and placed
// first so an explicit per-call id wins. Without a source it keeps the upstream
// behavior: the directory replaces the set, or the resource bytes load it.
func LoadPocTemplates(dir string) error {
	source := injectedPocTemplates()
	if source == nil {
		if dir != "" {
			return LoadNeutronTemplatesFromDir(dir)
		}
		return LoadNeutron()
	}

	var combined []*templates.Template
	if dir != "" {
		combined = append(combined, loadPocDirTemplates(dir)...)
	}
	combined = append(combined, source...)
	installPocTemplates(combined)
	return nil
}

// loadPocDirTemplates parses and compiles a --poc-config directory the way the
// upstream loader does: bad files and uncompilable templates are skipped, not
// fatal. The templates are fresh, so they cannot leak into a later call.
func loadPocDirTemplates(dir string) []*templates.Template {
	opts := &protocols.ExecuterOptions{
		Options: &protocols.Options{
			Timeout: neutronTimeout,
		},
	}
	var out []*templates.Template
	_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".yaml") && !strings.HasSuffix(path, ".yml") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		var tmpl templates.Template
		if err := yaml.Unmarshal(data, &tmpl); err != nil {
			return nil
		}
		if tmpl.GetRequests() == nil && len(tmpl.RequestsNetwork) == 0 &&
			len(tmpl.RequestsTCP) == 0 && len(tmpl.RequestsUDP) == 0 {
			return nil
		}
		if err := tmpl.Compile(opts); err != nil {
			logs.Log.Debugf("neutron compile %s failed: %s", tmpl.Id, err.Error())
			return nil
		}
		out = append(out, &tmpl)
		return nil
	})
	return out
}

// installPocTemplates replaces the command's POC set and rebuilds the
// finger/brute indexes. The templates are already compiled (the source's by
// the sdk neutron engine, the directory's by loadPocDirTemplates).
func installPocTemplates(list []*templates.Template) {
	neutronMu.Lock()
	defer neutronMu.Unlock()

	neutronTemplates = list
	neutronFingerMap = make(map[string][]*templates.Template)
	neutronBruteMap = make(map[string][]*templates.Template)

	for _, tmpl := range list {
		if tmpl == nil {
			continue
		}
		isBrute := tmpl.Info.Zombie != "" || hasPayloads(tmpl)
		if isBrute {
			if tmpl.Info.Zombie != "" {
				key := strings.ToLower(tmpl.Info.Zombie)
				neutronBruteMap[key] = append(neutronBruteMap[key], tmpl)
			}
			for _, tag := range tmpl.GetTags() {
				key := strings.ToLower(strings.TrimSpace(tag))
				if key != "" {
					neutronBruteMap[key] = append(neutronBruteMap[key], tmpl)
				}
			}
			for _, finger := range tmpl.Fingers {
				key := strings.ToLower(strings.TrimSpace(finger))
				if key != "" {
					neutronBruteMap[key] = append(neutronBruteMap[key], tmpl)
				}
			}
		} else {
			for _, finger := range tmpl.Fingers {
				key := strings.ToLower(strings.TrimSpace(finger))
				if key != "" {
					neutronFingerMap[key] = append(neutronFingerMap[key], tmpl)
				}
			}
			for _, tag := range tmpl.GetTags() {
				key := strings.ToLower(strings.TrimSpace(tag))
				if key != "" {
					neutronFingerMap[key] = append(neutronFingerMap[key], tmpl)
				}
			}
		}
	}

	logs.Log.Importantf("loaded %d neutron templates (check: %d fingers, brute: %d services)",
		len(neutronTemplates), len(neutronFingerMap), len(neutronBruteMap))
}
