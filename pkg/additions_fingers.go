package pkg

import (
	"sync"

	"github.com/chainreactors/fingers"
	"github.com/chainreactors/fingers/common"
	fingerslib "github.com/chainreactors/fingers/fingers"
)

// LoadFingers rebuilds the engine from the resource bytes on every call. A
// runtime caller that owns a live engine (the sdk, whose container also holds
// the instance fingerprints) registers it here instead. The source is a
// closure, not a snapshot: a Reload that replaces the sdk container must be
// visible on the next call. A nil source restores the upstream rebuild path.
var (
	fingerSourceMu sync.RWMutex
	fingerSource   func() *fingers.Engine
)

// SetFingerSource registers the live finger engine source. It is a pure
// addition: callers that never set a source keep the upstream behavior.
func SetFingerSource(source func() *fingers.Engine) {
	fingerSourceMu.Lock()
	fingerSource = source
	fingerSourceMu.Unlock()
}

func injectedFingerEngine() *fingers.Engine {
	fingerSourceMu.RLock()
	source := fingerSource
	fingerSourceMu.RUnlock()
	if source == nil {
		return nil
	}
	return source()
}

// perCallFingerEngine returns a per-call copy of the source container.
// LoadFingers assigns it to pkg.FingerEngine, and LoadDynamicFingers appends
// --finger-file / URL fingerprints to it. Copying the native finger slices and
// socket group keeps those per-call writes out of the sdk's live container;
// the other engines, aliases, favicon data and port preset are shared
// read-only. A call without a per-call file therefore sees exactly the source's
// current fingerprints, and the next call cannot inherit the previous file.
func perCallFingerEngine(source *fingers.Engine) *fingers.Engine {
	if source == nil {
		return nil
	}
	impl := source.Fingers()
	if impl == nil {
		// No native implementation to copy. Returning the source would let a
		// per-call file write the live container; return nil instead.
		return nil
	}
	native := *impl
	native.HTTPFingers = append(fingerslib.Fingers(nil), impl.HTTPFingers...)
	native.HTTPFingersActiveFingers = append(fingerslib.Fingers(nil), impl.HTTPFingersActiveFingers...)
	native.SocketFingers = append(fingerslib.Fingers(nil), impl.SocketFingers...)
	if impl.SocketGroup != nil {
		native.SocketGroup = make(fingerslib.FingerMapper, len(impl.SocketGroup))
		for port, list := range impl.SocketGroup {
			native.SocketGroup[port] = append(fingerslib.Fingers(nil), list...)
		}
	}
	clone := &fingers.Engine{
		EnginesImpl:  make(map[string]fingers.EngineImpl, len(source.EnginesImpl)),
		Enabled:      make(map[string]bool, len(source.Enabled)),
		Capabilities: make(map[string]common.EngineCapability, len(source.Capabilities)),
		Aliases:      source.Aliases,
	}
	for name, engine := range source.EnginesImpl {
		clone.EnginesImpl[name] = engine
	}
	clone.EnginesImpl[fingers.FingersEngine] = &native
	for name, enabled := range source.Enabled {
		clone.Enabled[name] = enabled
	}
	for name, capability := range source.Capabilities {
		clone.Capabilities[name] = capability
	}
	return clone
}
