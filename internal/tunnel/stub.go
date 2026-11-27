//go:build notailscale

package tunnel

import (
	"errors"
	"net/http"
)

// Manager is a no-op stand-in used when building with -tags notailscale
// (local-network only builds, and development on older Go toolchains).
type Manager struct{ public bool }

// New returns a stub manager.
func New(dataDir, hostname string, handler http.Handler, logf func(string, ...any)) *Manager {
	return &Manager{}
}

var errUnavailable = errors.New("this build of Cirrus was compiled without remote access")

func (m *Manager) Start() error            { return errUnavailable }
func (m *Manager) Stop()                   {}
func (m *Manager) SetPublic(on bool)       { m.public = on }
func (m *Manager) SetHostname(name string) {}
func (m *Manager) Logout() error           { return errUnavailable }
func (m *Manager) Status() Status          { return Status{Available: false, PublicWanted: m.public} }
