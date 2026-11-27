package server

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"

	"cirrus/internal/config"
)

func (s *Server) handleListShares(w http.ResponseWriter, r *http.Request) {
	st := s.cfg.Get()
	out := make([]config.Share, 0, len(st.Shares))
	for _, sh := range st.Shares {
		out = append(out, sh)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	writeJSON(w, http.StatusOK, map[string]any{"shares": out})
}

func (s *Server) handleCreateShare(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path         string `json:"path"`
		ExpiresHours int    `json:"expiresHours"` // 0 = never
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	abs, err := s.resolve(req.Path)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := os.Stat(abs); err != nil {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	sh := config.Share{
		Token:     config.RandomToken(18),
		Path:      s.relPath(abs),
		CreatedAt: time.Now(),
	}
	if req.ExpiresHours > 0 {
		sh.ExpiresAt = sh.CreatedAt.Add(time.Duration(req.ExpiresHours) * time.Hour)
	}
	if err := s.cfg.Update(func(c *config.Settings) {
		// Drop expired shares while we're here.
		for k, v := range c.Shares {
			if v.Expired() {
				delete(c.Shares, k)
			}
		}
		c.Shares[sh.Token] = sh
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sh)
}

func (s *Server) handleDeleteShare(w http.ResponseWriter, r *http.Request) {
	tok := r.PathValue("token")
	_ = s.cfg.Update(func(c *config.Settings) { delete(c.Shares, tok) })
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// lookupShare returns the share and its absolute path, or writes a 404.
func (s *Server) lookupShare(w http.ResponseWriter, r *http.Request) (config.Share, string, os.FileInfo, bool) {
	sh, ok := s.cfg.Get().Shares[r.PathValue("token")]
	if !ok || sh.Expired() {
		writeErr(w, http.StatusNotFound, "this link has expired or was removed")
		return sh, "", nil, false
	}
	abs, err := s.resolve(sh.Path)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not found")
		return sh, "", nil, false
	}
	fi, err := os.Stat(abs)
	if err != nil {
		writeErr(w, http.StatusNotFound, "the shared file no longer exists")
		return sh, "", nil, false
	}
	return sh, abs, fi, true
}

func (s *Server) serveSharePage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFileFS(w, r, s.opt.Web, "share.html")
}

func (s *Server) handleShareInfo(w http.ResponseWriter, r *http.Request) {
	sh, abs, fi, ok := s.lookupShare(w, r)
	if !ok {
		return
	}
	info := map[string]any{
		"name":      fi.Name(),
		"isDir":     fi.IsDir(),
		"size":      fi.Size(),
		"modTime":   fi.ModTime(),
		"mime":      mimeOf(fi.Name()),
		"expiresAt": sh.ExpiresAt,
		"device":    s.cfg.Get().DeviceName,
	}
	if fi.IsDir() {
		var count int
		var total int64
		_ = filepath.Walk(abs, func(_ string, i os.FileInfo, err error) error {
			if err == nil && !i.IsDir() && !hidden(i.Name()) {
				count++
				total += i.Size()
			}
			return nil
		})
		info["files"], info["size"] = count, total
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) countDownload(tok string) {
	_ = s.cfg.Update(func(c *config.Settings) {
		if sh, ok := c.Shares[tok]; ok {
			sh.Downloads++
			c.Shares[tok] = sh
		}
	})
}

func (s *Server) handleShareFile(w http.ResponseWriter, r *http.Request) {
	sh, abs, fi, ok := s.lookupShare(w, r)
	if !ok {
		return
	}
	if fi.IsDir() {
		writeErr(w, http.StatusBadRequest, "this link is a folder; download it as a zip")
		return
	}
	dl := r.URL.Query().Get("dl") == "1"
	if dl && r.Header.Get("Range") == "" {
		s.countDownload(sh.Token)
	}
	serveFile(w, r, abs, dl)
}

func (s *Server) handleShareZip(w http.ResponseWriter, r *http.Request) {
	sh, abs, fi, ok := s.lookupShare(w, r)
	if !ok {
		return
	}
	s.countDownload(sh.Token)
	streamZip(w, fi.Name()+".zip", []string{abs})
}
