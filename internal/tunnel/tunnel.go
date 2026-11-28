// Package tunnel makes the Cirrus web server reachable from anywhere by
// embedding a Tailscale node (tsnet) in the process. With Tailscale Funnel
// enabled, the device also gets a public https://<device>.<tailnet>.ts.net
// link that opens in any browser, on any network, with no app installed.
package tunnel

import (
	"strings"
	"unicode"
)

// Status is a snapshot of the remote-access state, shown in the UI.
type Status struct {
	// Available is false when the binary was built without Tailscale.
	Available bool `json:"available"`
	// Running is true when the embedded node has been started.
	Running bool `json:"running"`
	// State is the Tailscale backend state: NoState, NeedsLogin,
	// NeedsMachineAuth, Starting, Running, Stopped.
	State string `json:"state"`
	// AuthURL is the link the user opens to sign in (when State is NeedsLogin).
	AuthURL string `json:"authURL,omitempty"`
	// Account is the signed-in Tailscale login name.
	Account string `json:"account,omitempty"`
	// TailnetURL works from the user's own devices that run Tailscale.
	TailnetURL string `json:"tailnetURL,omitempty"`
	// TailnetIP is the device's 100.x.y.z address.
	TailnetIP string `json:"tailnetIP,omitempty"`
	// PublicWanted mirrors the user's "public link" setting.
	PublicWanted bool `json:"publicWanted"`
	// PublicURL is set once Funnel is serving.
	PublicURL string `json:"publicURL,omitempty"`
	// PublicError explains why Funnel is not serving yet.
	PublicError string `json:"publicError,omitempty"`
	// EnableURL, when set, is a link where the user can turn on the
	// Tailscale features (HTTPS/Funnel) that the public link needs.
	EnableURL string `json:"enableURL,omitempty"`
	// Error is a fatal start-up error, if any.
	Error string `json:"error,omitempty"`
	// Log holds the most recent connection log lines, so a stuck
	// connection can be diagnosed from the UI without a debugger.
	Log []string `json:"log,omitempty"`
	// CertError is the reason the HTTPS certificate for the public link
	// could not be obtained (empty while pending or after success).
	CertError string `json:"certError,omitempty"`
	// CertOK is true once the certificate was obtained successfully.
	CertOK bool `json:"certOK,omitempty"`
	// Notable holds recent log lines that mention certificates, HTTPS,
	// Funnel or errors, kept longer than Log so they are not pushed out
	// by routine chatter.
	Notable []string `json:"notable,omitempty"`
}

// SanitizeHostname turns a friendly device name into a DNS-safe label.
func SanitizeHostname(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
			lastDash = false
		case !lastDash && b.Len() > 0:
			b.WriteByte('-')
			lastDash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > 50 {
		s = strings.Trim(s[:50], "-")
	}
	if s == "" {
		s = "cirrus"
	}
	return s
}
