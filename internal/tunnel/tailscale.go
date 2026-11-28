//go:build !notailscale

package tunnel

import (
	"context"
	"crypto/tls"
	"log"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"tailscale.com/tsnet"
)

// Manager runs the embedded Tailscale node and serves handler on it.
type Manager struct {
	dataDir string
	handler http.Handler
	logf    func(string, ...any)

	mu       sync.Mutex
	hostname string
	srv      *tsnet.Server
	cancel   context.CancelFunc
	tailLn   net.Listener // plain HTTP on :80, tailnet only
	funnelLn net.Listener // HTTPS on :443, tailnet + public internet
	lastTry  time.Time
	public   bool
	status   Status
	fatalErr string

	loginTried time.Time // last StartLoginInteractive attempt

	logMu   sync.Mutex // separate from mu: tsnet logs while Start holds mu
	logs    []string
	notable []string
}

const maxLogLines = 60

// record keeps the latest backend log lines for the diagnostics panel.
func (m *Manager) record(format string, args ...any) {
	line := time.Now().Format("15:04:05 ") + fmt.Sprintf(format, args...)
	if len(line) > 300 {
		line = line[:300]
	}
	m.logMu.Lock()
	m.logs = append(m.logs, line)
	if len(m.logs) > maxLogLines {
		m.logs = m.logs[len(m.logs)-maxLogLines:]
	}
	low := strings.ToLower(line)
	for _, k := range []string{"cert", "acme", "funnel", "https", "tls", "serve", "listen", "error", "fail", "denied", "refused", "timeout", "deadline"} {
		if strings.Contains(low, k) {
			m.notable = append(m.notable, line)
			if len(m.notable) > 80 {
				m.notable = m.notable[len(m.notable)-80:]
			}
			break
		}
	}
	m.logMu.Unlock()
}

func (m *Manager) logTail() (recent, notable []string) {
	m.logMu.Lock()
	defer m.logMu.Unlock()
	return append([]string(nil), m.logs...), append([]string(nil), m.notable...)
}

// New prepares (but does not start) a manager.
func New(dataDir, hostname string, handler http.Handler, logf func(string, ...any)) *Manager {
	return &Manager{
		dataDir:  dataDir,
		hostname: SanitizeHostname(hostname),
		handler:  handler,
		logf:     logf,
	}
}

func (m *Manager) stateDir() string { return filepath.Join(m.dataDir, "tailscale") }

// SetHostname changes the name used the next time the node starts.
func (m *Manager) SetHostname(name string) {
	m.mu.Lock()
	m.hostname = SanitizeHostname(name)
	m.mu.Unlock()
}

// Start launches the embedded node. It returns quickly; sign-in and
// connection progress are reported through Status.
func (m *Manager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.srv != nil {
		return nil
	}
	if err := os.MkdirAll(m.stateDir(), 0o700); err != nil {
		return err
	}
	srv := &tsnet.Server{
		Dir:      m.stateDir(),
		Hostname: m.hostname,
		// Backend logs are chatty: keep them in a small in-memory ring
		// for the diagnostics panel instead of the log file.
		Logf: m.record,
		UserLogf: func(f string, a ...any) {
			m.record(f, a...)
			m.logf(f, a...)
		},
	}
	m.record("starting embedded Tailscale node %q", m.hostname)
	if err := srv.Start(); err != nil {
		m.fatalErr = err.Error()
		m.record("start failed: %v", err)
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.srv, m.cancel, m.fatalErr = srv, cancel, ""
	go m.watch(ctx, srv)
	return nil
}

// Stop shuts the node down (the login is kept for next time).
func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
}

func (m *Manager) stopLocked() {
	if m.cancel != nil {
		m.cancel()
	}
	if m.funnelLn != nil {
		m.funnelLn.Close()
	}
	if m.tailLn != nil {
		m.tailLn.Close()
	}
	if m.srv != nil {
		m.srv.Close()
	}
	m.srv, m.cancel, m.funnelLn, m.tailLn = nil, nil, nil, nil
	m.status = Status{}
}

// Logout signs the device out of Tailscale and forgets its identity.
func (m *Manager) Logout() error {
	m.mu.Lock()
	srv := m.srv
	m.mu.Unlock()
	if srv != nil {
		if lc, err := srv.LocalClient(); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_ = lc.Logout(ctx)
			cancel()
		}
	}
	m.Stop()
	return os.RemoveAll(m.stateDir())
}

// SetPublic turns the public Funnel link on or off.
func (m *Manager) SetPublic(on bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.public = on
	m.lastTry = time.Time{}
	if !on && m.funnelLn != nil {
		m.funnelLn.Close() // also removes the AllowFunnel serve config
		m.funnelLn = nil
	}
	if !on {
		m.status.PublicURL, m.status.PublicError, m.status.EnableURL = "", "", ""
	}
}

// Status returns the latest state snapshot.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.status
	s.Available = true
	s.Running = m.srv != nil
	s.PublicWanted = m.public
	if m.fatalErr != "" {
		s.Error = m.fatalErr
	}
	if s.State == "" && s.Running {
		s.State = "Starting"
	}
	s.Log, s.Notable = m.logTail()
	return s
}

// watch polls the node and brings listeners up once it is connected.
func (m *Manager) watch(ctx context.Context, srv *tsnet.Server) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		m.tick(ctx, srv)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (m *Manager) tick(ctx context.Context, srv *tsnet.Server) {
	lc, err := srv.LocalClient()
	if err != nil {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	st, err := lc.StatusWithoutPeers(cctx)
	cancel()
	if err != nil {
		m.record("status: %v", err)
		return
	}

	// A node with no saved login sits in NeedsLogin without a sign-in
	// link until someone asks for one. Ask (and re-ask every 20s if the
	// link is still missing), so the UI always gets a link to show.
	if st.BackendState == "NeedsLogin" && st.AuthURL == "" {
		m.mu.Lock()
		due := m.srv == srv && time.Since(m.loginTried) > 20*time.Second
		if due {
			m.loginTried = time.Now()
		}
		m.mu.Unlock()
		if due {
			m.record("requesting a sign-in link")
			lctx, lcancel := context.WithTimeout(ctx, 10*time.Second)
			if lerr := lc.StartLoginInteractive(lctx); lerr != nil {
				m.record("sign-in request failed: %v", lerr)
			}
			lcancel()
		}
	}

	m.mu.Lock()
	if m.srv != srv { // stopped or restarted meanwhile
		m.mu.Unlock()
		return
	}
	if m.status.State != st.BackendState {
		m.record("state: %s", st.BackendState)
	}
	m.status.State = st.BackendState
	m.status.AuthURL = st.AuthURL
	if st.Self != nil {
		if u, ok := st.User[st.Self.UserID]; ok {
			m.status.Account = u.LoginName
		}
		dns := strings.TrimSuffix(st.Self.DNSName, ".")
		if dns != "" {
			m.status.TailnetURL = "http://" + dns
		}
		if len(st.Self.TailscaleIPs) > 0 {
			m.status.TailnetIP = st.Self.TailscaleIPs[0].String()
		}
	}
	running := st.BackendState == "Running"
	needTail := running && m.tailLn == nil
	needFunnel := running && m.public && m.funnelLn == nil && time.Since(m.lastTry) > 15*time.Second
	if needFunnel {
		m.lastTry = time.Now()
	}
	m.mu.Unlock()

	if needTail {
		ln, err := srv.Listen("tcp", ":80")
		if err != nil {
			m.logf("tailnet listen: %v", err)
		} else {
			m.mu.Lock()
			if m.srv == srv {
				m.tailLn = ln
				go m.serve(ln)
			} else {
				ln.Close()
			}
			m.mu.Unlock()
		}
	}

	if needFunnel {
		m.startFunnel(ctx, srv)
	}
}

func (m *Manager) startFunnel(ctx context.Context, srv *tsnet.Server) {
	ln, err := srv.ListenFunnel("tcp", ":443")
	if err != nil {
		enableURL := ""
		if lc, lerr := srv.LocalClient(); lerr == nil {
			qctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			if q, qerr := lc.QueryFeature(qctx, "funnel"); qerr == nil && q != nil && !q.Complete {
				enableURL = q.URL
			}
			cancel()
		}
		m.mu.Lock()
		m.status.PublicURL = ""
		m.status.PublicError = friendlyFunnelError(err)
		m.status.EnableURL = enableURL
		m.mu.Unlock()
		return
	}
	domains := srv.CertDomains()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.srv != srv || !m.public {
		ln.Close()
		return
	}
	m.funnelLn = ln
	m.status.PublicError, m.status.EnableURL = "", ""
	m.status.CertError, m.status.CertOK = "", false
	if len(domains) > 0 {
		m.status.PublicURL = "https://" + domains[0]
		go m.checkCert(srv, domains[0])
	}
	go func() {
		err := m.serve(ln)
		if err != nil && !errors.Is(err, net.ErrClosed) {
			m.logf("funnel serve: %v", err)
		}
		m.mu.Lock()
		if m.funnelLn == ln {
			m.funnelLn = nil
			m.status.PublicURL = ""
		}
		m.mu.Unlock()
	}()
}

// checkCert asks for the HTTPS certificate right away (instead of waiting for
// the first visitor) and reports the exact reason if it fails, because a
// failing certificate is what makes public links show a TLS "internal error".
func (m *Manager) checkCert(srv *tsnet.Server, domain string) {
	lc, err := srv.LocalClient()
	if err != nil {
		return
	}
	for attempt := 1; attempt <= 4; attempt++ {
		m.mu.Lock()
		stale := m.srv != srv || !m.public
		m.mu.Unlock()
		if stale {
			return
		}
		type result struct{ err error }
		done := make(chan result, 1)
		go func() {
			_, err := lc.GetCertificate(&tls.ClientHelloInfo{ServerName: domain})
			done <- result{err}
		}()
		var cerr error
		select {
		case r := <-done:
			cerr = r.err
		case <-time.After(150 * time.Second):
			cerr = errors.New("timed out after 150 seconds waiting for the certificate")
		}
		m.mu.Lock()
		if m.srv != srv {
			m.mu.Unlock()
			return
		}
		if cerr == nil {
			m.status.CertOK, m.status.CertError = true, ""
			m.mu.Unlock()
			m.record("certificate for %s is ready", domain)
			return
		}
		m.status.CertOK, m.status.CertError = false, cerr.Error()
		m.mu.Unlock()
		m.record("certificate error (attempt %d): %v", attempt, cerr)
		time.Sleep(time.Duration(attempt) * 30 * time.Second)
	}
}

// recordWriter feeds net/http's error log (which includes failed TLS
// handshakes from visitors, with the exact reason) into the diagnostics.
type recordWriter struct{ m *Manager }

func (w recordWriter) Write(p []byte) (int, error) {
	w.m.record("http: %s", strings.TrimSpace(string(p)))
	return len(p), nil
}

func (m *Manager) serve(ln net.Listener) error {
	srv := &http.Server{Handler: m.handler, ErrorLog: log.New(recordWriter{m}, "", 0)}
	return srv.Serve(ln)
}

func friendlyFunnelError(err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "HTTPS must be enabled"):
		return "HTTPS certificates are not enabled for your Tailscale account yet."
	case strings.Contains(msg, "funnel"):
		return "Public links (Tailscale Funnel) are not enabled for your Tailscale account yet."
	}
	return msg
}
