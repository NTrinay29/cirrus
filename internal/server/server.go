// Package server implements the Cirrus HTTP API, web UI, share links and WebDAV.
package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"cirrus/internal/config"
	"cirrus/internal/tunnel"
	"cirrus/internal/webdav"
)

// Tunnel is the remote-access manager (embedded Tailscale).
type Tunnel interface {
	Start() error
	Stop()
	SetPublic(on bool)
	SetHostname(name string)
	Logout() error
	Status() tunnel.Status
}

// Options configures a Server.
type Options struct {
	Config         *config.Store
	Web            fs.FS  // embedded web UI
	Version        string // shown in the UI
	DefaultStorage string // suggested storage folder for first-run setup
	Port           int    // local port, for showing LAN URLs
	Platform       string // "android", "windows", "darwin", "linux"
	ThumbDir       string // cache folder for image thumbnails
	// OnSetupComplete runs after first-run setup (e.g. to enable autostart).
	OnSetupComplete func()
}

// Server is the Cirrus HTTP handler.
type Server struct {
	opt Options
	cfg *config.Store
	mux *http.ServeMux

	mu  sync.Mutex
	tun Tunnel
	dav *webdav.Handler

	limiter  *loginLimiter
	davCache *credCache
	usage    *usageCache
}

const sessionCookie = "cirrus_session"
const sessionTTL = 30 * 24 * time.Hour

// New builds a Server. Call SetTunnel before serving.
func New(opt Options) *Server {
	s := &Server{
		opt:      opt,
		cfg:      opt.Config,
		mux:      http.NewServeMux(),
		limiter:  newLoginLimiter(),
		davCache: newCredCache(),
		usage:    &usageCache{},
	}
	s.routes()
	return s
}

// SetTunnel attaches the remote-access manager.
func (s *Server) SetTunnel(t Tunnel) {
	s.mu.Lock()
	s.tun = t
	s.mu.Unlock()
}

func (s *Server) tunnel() Tunnel {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tun
}

func (s *Server) routes() {
	m := s.mux
	// Web UI.
	m.HandleFunc("GET /{$}", s.serveApp)
	m.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServerFS(mustSub(s.opt.Web, "assets"))))
	m.HandleFunc("GET /favicon.svg", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, s.opt.Web, "favicon.svg")
	})

	// Session / setup.
	m.HandleFunc("GET /api/state", s.handleState)
	m.HandleFunc("POST /api/setup", s.handleSetup)
	m.HandleFunc("POST /api/login", s.handleLogin)
	m.HandleFunc("POST /api/logout", s.handleLogout)

	// Authenticated API.
	a := func(pattern string, h http.HandlerFunc) { m.Handle(pattern, s.requireAuth(h)) }
	a("GET /api/status", s.handleStatus)
	a("POST /api/settings", s.handleSettings)
	a("POST /api/password", s.handlePassword)
	a("POST /api/remote", s.handleRemote)
	a("POST /api/remote/public", s.handlePublic)
	a("POST /api/remote/logout", s.handleRemoteLogout)

	a("GET /api/list", s.handleList)
	a("GET /api/search", s.handleSearch)
	a("POST /api/mkdir", s.handleMkdir)
	a("POST /api/rename", s.handleRename)
	a("POST /api/move", s.handleMove)
	a("POST /api/delete", s.handleDelete)
	a("PUT /api/upload", s.handleUpload)
	a("GET /api/file", s.handleFile)
	a("GET /api/zip", s.handleZip)
	a("GET /api/thumb", s.handleThumb)

	a("GET /api/trash", s.handleTrashList)
	a("POST /api/trash/restore", s.handleTrashRestore)
	a("POST /api/trash/delete", s.handleTrashDelete)
	a("POST /api/trash/empty", s.handleTrashEmpty)

	a("GET /api/shares", s.handleListShares)
	a("POST /api/shares", s.handleCreateShare)
	a("DELETE /api/shares/{token}", s.handleDeleteShare)

	// Public share links.
	m.HandleFunc("GET /s/{token}", s.serveSharePage)
	m.HandleFunc("GET /s/{token}/info", s.handleShareInfo)
	m.HandleFunc("GET /s/{token}/file", s.handleShareFile)
	m.HandleFunc("GET /s/{token}/zip", s.handleShareZip)

	// WebDAV for Finder / Explorer / phone file managers.
	m.HandleFunc("/dav", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/dav/", http.StatusMovedPermanently)
	})
	m.HandleFunc("/dav/", s.handleDAV)
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	if !strings.HasPrefix(r.URL.Path, "/dav") {
		h.Set("X-Frame-Options", "SAMEORIGIN")
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) serveApp(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFileFS(w, r, s.opt.Web, "index.html")
}

func mustSub(f fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(f, dir)
	if err != nil {
		panic(err)
	}
	return sub
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func readJSON(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	return json.NewDecoder(r.Body).Decode(v)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// isLocal reports whether the request came from this device itself.
func isLocal(r *http.Request) bool {
	ip := net.ParseIP(clientIP(r))
	return ip != nil && ip.IsLoopback()
}

// ---- sessions ----

func (s *Server) sign(payload string) string {
	st := s.cfg.Get()
	// Including the password hash means changing the password logs
	// every existing session out.
	mac := hmac.New(sha256.New, []byte(st.SessionSecret+"|"+st.PasswordHash))
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Server) newSessionValue() string {
	exp := strconv.FormatInt(time.Now().Add(sessionTTL).Unix(), 10)
	return exp + "." + s.sign(exp)
}

func (s *Server) validSession(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	exp, sig, ok := strings.Cut(c.Value, ".")
	if !ok {
		return false
	}
	n, err := strconv.ParseInt(exp, 10, 64)
	if err != nil || time.Now().Unix() > n {
		return false
	}
	return hmac.Equal([]byte(sig), []byte(s.sign(exp)))
}

func (s *Server) setSession(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    s.newSessionValue(),
		Path:     "/",
		MaxAge:   int(sessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) requireAuth(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.cfg.Configured() {
			writeErr(w, http.StatusPreconditionFailed, "setup required")
			return
		}
		if !s.validSession(r) {
			writeErr(w, http.StatusUnauthorized, "sign in required")
			return
		}
		// Mutating requests must carry a custom header, which a
		// cross-site form cannot send (CSRF protection).
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("X-Cirrus") != "1" {
			writeErr(w, http.StatusForbidden, "missing X-Cirrus header")
			return
		}
		h(w, r)
	})
}

// ---- login rate limiting ----

type loginLimiter struct {
	mu   sync.Mutex
	fail map[string][]time.Time
}

func newLoginLimiter() *loginLimiter { return &loginLimiter{fail: map[string][]time.Time{}} }

const (
	maxFailures   = 10
	failureWindow = 15 * time.Minute
)

func (l *loginLimiter) blocked(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cut := time.Now().Add(-failureWindow)
	keep := l.fail[ip][:0]
	for _, t := range l.fail[ip] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	l.fail[ip] = keep
	return len(keep) >= maxFailures
}

func (l *loginLimiter) record(ip string) {
	l.mu.Lock()
	l.fail[ip] = append(l.fail[ip], time.Now())
	l.mu.Unlock()
}

func (l *loginLimiter) reset(ip string) {
	l.mu.Lock()
	delete(l.fail, ip)
	l.mu.Unlock()
}

// ---- WebDAV ----

// credCache avoids re-running the slow password hash on every WebDAV
// request (clients send Basic auth with each one).
type credCache struct {
	mu sync.Mutex
	ok map[[32]byte]time.Time
}

func newCredCache() *credCache { return &credCache{ok: map[[32]byte]time.Time{}} }

func (c *credCache) check(key [32]byte) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	exp, ok := c.ok[key]
	return ok && time.Now().Before(exp)
}

func (c *credCache) add(key [32]byte) {
	c.mu.Lock()
	c.ok[key] = time.Now().Add(10 * time.Minute)
	c.mu.Unlock()
}

func (c *credCache) clear() {
	c.mu.Lock()
	c.ok = map[[32]byte]time.Time{}
	c.mu.Unlock()
}

func (s *Server) davHandler() *webdav.Handler {
	s.mu.Lock()
	defer s.mu.Unlock()
	root := s.cfg.Get().StorageDir
	if s.dav == nil || string(s.dav.FileSystem.(webdav.Dir)) != root {
		s.dav = &webdav.Handler{
			Prefix:     "/dav",
			FileSystem: webdav.Dir(root),
			LockSystem: webdav.NewMemLS(),
			Logger: func(r *http.Request, err error) {
				if err != nil && !errors.Is(err, fs.ErrNotExist) {
					log.Printf("webdav %s %s: %v", r.Method, r.URL.Path, err)
				}
			},
		}
	}
	return s.dav
}

func (s *Server) handleDAV(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Configured() {
		http.Error(w, "setup required", http.StatusPreconditionFailed)
		return
	}
	user, pass, ok := r.BasicAuth()
	authed := s.validSession(r)
	if !authed && ok {
		key := sha256.Sum256([]byte(s.cfg.Get().PasswordHash + "\x00" + user + "\x00" + pass))
		switch {
		case s.davCache.check(key):
			authed = true
		case s.limiter.blocked(clientIP(r)):
			http.Error(w, "too many attempts", http.StatusTooManyRequests)
			return
		case config.CheckPassword(s.cfg.Get().PasswordHash, pass):
			s.davCache.add(key)
			authed = true
		default:
			s.limiter.record(clientIP(r))
		}
	}
	if !authed {
		w.Header().Set("WWW-Authenticate", `Basic realm="Cirrus", charset="UTF-8"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	s.davHandler().ServeHTTP(w, r)
}
