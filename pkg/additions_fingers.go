package pkg

import (
	"sync"

	"github.com/chainreactors/fingers"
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
