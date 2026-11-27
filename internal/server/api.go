package server

import (
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"cirrus/internal/config"
	"cirrus/internal/tunnel"
)

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	st := s.cfg.Get()
	writeJSON(w, http.StatusOK, map[string]any{
		"configured":     s.cfg.Configured(),
		"authed":         s.cfg.Configured() && s.validSession(r),
		"local":          isLocal(r),
		"deviceName":     st.DeviceName,
		"version":        s.opt.Version,
		"platform":       s.opt.Platform,
		"defaultStorage": s.opt.DefaultStorage,
	})
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Configured() {
		writeErr(w, http.StatusConflict, "already set up")
		return
	}
	// Only someone using this device can claim it; otherwise anyone on
	// the same Wi-Fi could finish setup first.
	if !isLocal(r) {
		writeErr(w, http.StatusForbidden, "finish setup on the device itself")
		return
	}
	var req struct {
		DeviceName string `json:"deviceName"`
		Password   string `json:"password"`
		StorageDir string `json:"storageDir"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	req.DeviceName = strings.TrimSpace(req.DeviceName)
	if req.DeviceName == "" {
		req.DeviceName = "My Cirrus"
	}
	if len(req.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}
	dir, err := prepareStorage(req.StorageDir, s.opt.DefaultStorage)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	hash, err := config.HashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.cfg.Update(func(c *config.Settings) {
		c.DeviceName = req.DeviceName
		c.StorageDir = dir
		c.PasswordHash = hash
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if t := s.tunnel(); t != nil {
		t.SetHostname(req.DeviceName)
	}
	s.setSession(w, r)
	if s.opt.OnSetupComplete != nil {
		go s.opt.OnSetupComplete()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "storageDir": dir})
}

// prepareStorage resolves, creates and write-tests the storage folder.
func prepareStorage(dir, def string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		dir = def
	}
	if strings.HasPrefix(dir, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, strings.TrimPrefix(dir, "~"))
		}
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return "", fmt.Errorf("cannot create %s: %v", abs, err)
	}
	probe := filepath.Join(abs, ".cirrus-write-test")
	if err := os.WriteFile(probe, []byte("ok"), 0o600); err != nil {
		return "", fmt.Errorf("cannot write to %s: %v", abs, err)
	}
	os.Remove(probe)
	return abs, nil
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Configured() {
		writeErr(w, http.StatusPreconditionFailed, "setup required")
		return
	}
	ip := clientIP(r)
	if s.limiter.blocked(ip) {
		writeErr(w, http.StatusTooManyRequests, "too many attempts, try again in 15 minutes")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	if !config.CheckPassword(s.cfg.Get().PasswordHash, req.Password) {
		s.limiter.record(ip)
		time.Sleep(300 * time.Millisecond)
		writeErr(w, http.StatusUnauthorized, "wrong password")
		return
	}
	s.limiter.reset(ip)
	s.setSession(w, r)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	st := s.cfg.Get()
	var ts tunnel.Status
	if t := s.tunnel(); t != nil {
		ts = t.Status()
	}
	total, free, _ := diskSpace(st.StorageDir)
	writeJSON(w, http.StatusOK, map[string]any{
		"deviceName":    st.DeviceName,
		"storageDir":    st.StorageDir,
		"used":          s.usage.get(st.StorageDir),
		"diskTotal":     total,
		"diskFree":      free,
		"localURLs":     lanURLs(s.opt.Port),
		"remoteEnabled": st.RemoteEnabled,
		"publicEnabled": st.PublicEnabled,
		"remote":        ts,
		"shares":        len(st.Shares),
		"version":       s.opt.Version,
		"platform":      s.opt.Platform,
	})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeviceName string `json:"deviceName"`
	}
	if err := readJSON(r, &req); err != nil || strings.TrimSpace(req.DeviceName) == "" {
		writeErr(w, http.StatusBadRequest, "device name required")
		return
	}
	name := strings.TrimSpace(req.DeviceName)
	if err := s.cfg.Update(func(c *config.Settings) { c.DeviceName = name }); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if t := s.tunnel(); t != nil {
		t.SetHostname(name)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handlePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	if !config.CheckPassword(s.cfg.Get().PasswordHash, req.Current) {
		writeErr(w, http.StatusUnauthorized, "current password is wrong")
		return
	}
	if len(req.New) < 8 {
		writeErr(w, http.StatusBadRequest, "new password must be at least 8 characters")
		return
	}
	hash, err := config.HashPassword(req.New)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.cfg.Update(func(c *config.Settings) { c.PasswordHash = hash }); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.davCache.clear()
	s.setSession(w, r) // keep this browser signed in; others are logged out
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRemote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	t := s.tunnel()
	if t == nil {
		writeErr(w, http.StatusServiceUnavailable, "remote access unavailable")
		return
	}
	if req.Enabled {
		t.SetPublic(s.cfg.Get().PublicEnabled)
		if err := t.Start(); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	} else {
		t.Stop()
	}
	_ = s.cfg.Update(func(c *config.Settings) { c.RemoteEnabled = req.Enabled })
	writeJSON(w, http.StatusOK, t.Status())
}

func (s *Server) handlePublic(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	if t := s.tunnel(); t != nil {
		t.SetPublic(req.Enabled)
	}
	_ = s.cfg.Update(func(c *config.Settings) { c.PublicEnabled = req.Enabled })
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRemoteLogout(w http.ResponseWriter, r *http.Request) {
	t := s.tunnel()
	if t == nil {
		writeErr(w, http.StatusServiceUnavailable, "remote access unavailable")
		return
	}
	if err := t.Logout(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.cfg.Update(func(c *config.Settings) { c.RemoteEnabled = false })
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// lanURLs lists http://<ip>:<port> for each private IPv4 address.
func lanURLs(port int) []string {
	out := []string{}
	addrs, err := net.InterfaceAddrs()
	if err != nil || len(addrs) == 0 {
		// Android blocks interface listing for apps. Asking the kernel
		// which local address would route outward reveals the Wi-Fi IP
		// without sending any packets.
		if c, err := net.Dial("udp", "192.0.2.1:9"); err == nil {
			if ua, ok := c.LocalAddr().(*net.UDPAddr); ok && ua.IP.IsPrivate() {
				out = append(out, fmt.Sprintf("http://%s:%d", ua.IP, port))
			}
			c.Close()
		}
		return out
	}
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip := ipn.IP.To4()
		if ip == nil || !ip.IsPrivate() {
			continue
		}
		out = append(out, fmt.Sprintf("http://%s:%d", ip, port))
	}
	return out
}

// usageCache computes the storage folder size in the background.
type usageCache struct {
	mu      sync.Mutex
	dir     string
	bytes   int64
	at      time.Time
	running bool
}

func (u *usageCache) get(dir string) int64 {
	u.mu.Lock()
	defer u.mu.Unlock()
	if (u.dir != dir || time.Since(u.at) > 2*time.Minute) && !u.running {
		u.running = true
		go func() {
			var total int64
			_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if !d.IsDir() {
					if info, err := d.Info(); err == nil {
						total += info.Size()
					}
				}
				return nil
			})
			u.mu.Lock()
			u.dir, u.bytes, u.at, u.running = dir, total, time.Now(), false
			u.mu.Unlock()
		}()
	}
	if u.dir != dir {
		return -1
	}
	return u.bytes
}

// invalidate forces a recount on the next status request.
func (u *usageCache) invalidate() {
	u.mu.Lock()
	u.at = time.Time{}
	u.mu.Unlock()
}
