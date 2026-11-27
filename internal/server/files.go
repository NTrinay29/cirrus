package server

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const partSuffix = ".cirrus-part"

var errOutside = errors.New("path is outside the storage folder")

// resolve maps a slash-separated path relative to the storage root to an
// absolute filesystem path, refusing anything that escapes the root
// (including through symlinks).
func (s *Server) resolve(rel string) (string, error) {
	root := s.cfg.Get().StorageDir
	if root == "" {
		return "", errors.New("storage not configured")
	}
	clean := path.Clean("/" + strings.ReplaceAll(rel, "\\", "/"))
	abs := filepath.Join(root, filepath.FromSlash(clean))
	if !within(root, abs) {
		return "", errOutside
	}
	// If the path (or its parent) exists, check where symlinks point.
	probe := abs
	for {
		if real, err := filepath.EvalSymlinks(probe); err == nil {
			realRoot, err := filepath.EvalSymlinks(root)
			if err != nil {
				realRoot = root
			}
			if !within(realRoot, real) {
				return "", errOutside
			}
			break
		}
		parent := filepath.Dir(probe)
		if parent == probe || !within(root, parent) {
			break
		}
		probe = parent
	}
	return abs, nil
}

func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func (s *Server) relPath(abs string) string {
	rel, err := filepath.Rel(s.cfg.Get().StorageDir, abs)
	if err != nil || rel == "." {
		return ""
	}
	return filepath.ToSlash(rel)
}

// Entry describes one file or folder in a listing.
type Entry struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	IsDir   bool      `json:"isDir"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"modTime"`
	Mime    string    `json:"mime,omitempty"`
}

func hidden(name string) bool {
	return strings.HasSuffix(name, partSuffix) || name == ".cirrus-write-test" || name == trashDirName
}

func mimeOf(name string) string {
	return mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	rel := r.URL.Query().Get("path")
	abs, err := s.resolve(rel)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	des, err := os.ReadDir(abs)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			writeErr(w, http.StatusNotFound, "folder not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	entries := make([]Entry, 0, len(des))
	for _, d := range des {
		if hidden(d.Name()) {
			continue
		}
		info, err := d.Info()
		if err != nil {
			continue
		}
		isDir := info.IsDir()
		if info.Mode()&fs.ModeSymlink != 0 { // follow symlinks for type/size
			if fi, err := os.Stat(filepath.Join(abs, d.Name())); err == nil {
				info, isDir = fi, fi.IsDir()
			}
		}
		e := Entry{
			Name:    d.Name(),
			Path:    s.relPath(filepath.Join(abs, d.Name())),
			IsDir:   isDir,
			ModTime: info.ModTime(),
		}
		if !isDir {
			e.Size = info.Size()
			e.Mime = mimeOf(d.Name())
		}
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	writeJSON(w, http.StatusOK, map[string]any{"path": s.relPath(abs), "entries": entries})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	if q == "" {
		writeJSON(w, http.StatusOK, map[string]any{"entries": []Entry{}})
		return
	}
	root := s.cfg.Get().StorageDir
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	const limit = 300
	results := []Entry{}
	truncated := false
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			truncated = true
			return fs.SkipAll
		}
		if err != nil || p == root {
			return nil
		}
		if hidden(d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if strings.Contains(strings.ToLower(d.Name()), q) {
			info, err := d.Info()
			if err != nil {
				return nil
			}
			e := Entry{Name: d.Name(), Path: s.relPath(p), IsDir: d.IsDir(), ModTime: info.ModTime()}
			if !d.IsDir() {
				e.Size, e.Mime = info.Size(), mimeOf(d.Name())
			}
			results = append(results, e)
			if len(results) >= limit {
				truncated = true
				return fs.SkipAll
			}
		}
		return nil
	})
	writeJSON(w, http.StatusOK, map[string]any{"entries": results, "truncated": truncated})
}

func validName(name string) error {
	name = strings.TrimSpace(name)
	switch {
	case name == "" || name == "." || name == "..":
		return errors.New("invalid name")
	case strings.ContainsAny(name, `/\`+"\x00"):
		return errors.New(`names cannot contain / or \`)
	case len(name) > 255:
		return errors.New("name too long")
	}
	return nil
}

func (s *Server) handleMkdir(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"` // parent folder
		Name string `json:"name"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	if err := validName(req.Name); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	abs, err := s.resolve(path.Join(req.Path, strings.TrimSpace(req.Name)))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := os.Mkdir(abs, 0o755); err != nil {
		if errors.Is(err, fs.ErrExist) {
			writeErr(w, http.StatusConflict, "a file or folder with that name already exists")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": s.relPath(abs)})
}

func (s *Server) handleRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path    string `json:"path"`
		NewName string `json:"newName"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	if err := validName(req.NewName); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	src, err := s.resolve(req.Path)
	if err != nil || s.relPath(src) == "" {
		writeErr(w, http.StatusBadRequest, "invalid path")
		return
	}
	dst := filepath.Join(filepath.Dir(src), strings.TrimSpace(req.NewName))
	if _, err := os.Lstat(dst); err == nil && !strings.EqualFold(src, dst) {
		writeErr(w, http.StatusConflict, "a file or folder with that name already exists")
		return
	}
	if err := os.Rename(src, dst); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": s.relPath(dst)})
}

func (s *Server) handleMove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths []string `json:"paths"`
		Dest  string   `json:"dest"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	destAbs, err := s.resolve(req.Dest)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if fi, err := os.Stat(destAbs); err != nil || !fi.IsDir() {
		writeErr(w, http.StatusBadRequest, "destination folder not found")
		return
	}
	var failed []string
	for _, p := range req.Paths {
		src, err := s.resolve(p)
		if err != nil || s.relPath(src) == "" {
			failed = append(failed, p)
			continue
		}
		if within(src, destAbs) { // moving a folder into itself
			failed = append(failed, p)
			continue
		}
		dst := uniquePath(filepath.Join(destAbs, filepath.Base(src)))
		if filepath.Dir(src) == destAbs {
			continue
		}
		if err := os.Rename(src, dst); err != nil {
			failed = append(failed, p)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"failed": failed})
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths     []string `json:"paths"`
		Permanent bool     `json:"permanent"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	var failed []string
	for _, p := range req.Paths {
		abs, err := s.resolve(p)
		if err != nil || s.relPath(abs) == "" { // never delete the root
			failed = append(failed, p)
			continue
		}
		if req.Permanent {
			err = os.RemoveAll(abs)
		} else {
			err = s.moveToTrash(abs)
		}
		if err != nil {
			failed = append(failed, p)
		}
	}
	s.usage.invalidate()
	writeJSON(w, http.StatusOK, map[string]any{"failed": failed})
}

// uniquePath returns p, or "name (1).ext", "name (2).ext"... if taken.
func uniquePath(p string) string {
	if _, err := os.Lstat(p); errors.Is(err, fs.ErrNotExist) {
		return p
	}
	dir, base := filepath.Split(p)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; ; i++ {
		c := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if _, err := os.Lstat(c); errors.Is(err, fs.ErrNotExist) {
			return c
		}
	}
}

// handleUpload stores the raw request body at ?path=<folder/sub/name.ext>.
// One file per request keeps uploads streaming (no multipart buffering)
// and lets the browser show per-file progress. Missing parent folders are
// created, so whole folder trees can be uploaded.
func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	rel := r.URL.Query().Get("path")
	overwrite := r.URL.Query().Get("overwrite") == "1"
	for _, seg := range strings.Split(strings.ReplaceAll(rel, "\\", "/"), "/") {
		if seg == ".." {
			writeErr(w, http.StatusBadRequest, "invalid path")
			return
		}
	}
	abs, err := s.resolve(rel)
	if err != nil || s.relPath(abs) == "" {
		writeErr(w, http.StatusBadRequest, "invalid path")
		return
	}
	if err := validName(filepath.Base(abs)); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if fi, err := os.Stat(abs); err == nil && fi.IsDir() {
		writeErr(w, http.StatusConflict, "a folder with that name already exists")
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(abs), "."+filepath.Base(abs)+".*"+partSuffix)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	tmpName := tmp.Name()
	n, err := io.Copy(tmp, r.Body)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmpName)
		writeErr(w, http.StatusInternalServerError, "upload interrupted: "+err.Error())
		return
	}
	if r.ContentLength >= 0 && n != r.ContentLength {
		os.Remove(tmpName)
		writeErr(w, http.StatusBadRequest, "upload incomplete")
		return
	}
	dst := abs
	if !overwrite {
		dst = uniquePath(abs)
	}
	if err := os.Rename(tmpName, dst); err != nil {
		os.Remove(tmpName)
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if lm := r.Header.Get("X-Last-Modified"); lm != "" { // keep original timestamps
		if t, err := time.Parse(time.RFC3339, lm); err == nil {
			_ = os.Chtimes(dst, t, t)
		}
	}
	s.usage.invalidate()
	writeJSON(w, http.StatusOK, Entry{
		Name: filepath.Base(dst), Path: s.relPath(dst), Size: n,
		ModTime: time.Now(), Mime: mimeOf(dst),
	})
}

func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) {
	abs, err := s.resolve(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	serveFile(w, r, abs, r.URL.Query().Get("dl") == "1")
}

// serveFile streams a file with Range support (video seeking, resumable
// downloads). Inline responses are sandboxed so an uploaded HTML/SVG file
// cannot run scripts with access to the Cirrus session.
func serveFile(w http.ResponseWriter, r *http.Request, abs string, download bool) {
	f, err := os.Open(abs)
	if err != nil {
		writeErr(w, http.StatusNotFound, "file not found")
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.IsDir() {
		writeErr(w, http.StatusBadRequest, "not a file")
		return
	}
	h := w.Header()
	ct := mimeOf(fi.Name())
	if !download && activeContent(ct) {
		h.Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'")
	}
	h.Set("Cache-Control", "private, max-age=300")
	disp := "inline"
	if download {
		disp = "attachment"
	}
	h.Set("Content-Disposition", contentDisposition(disp, fi.Name()))
	if ct != "" {
		h.Set("Content-Type", ct)
	}
	http.ServeContent(w, r, fi.Name(), fi.ModTime(), f)
}

func contentDisposition(kind, name string) string {
	ascii := strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)
	return fmt.Sprintf(`%s; filename="%s"; filename*=UTF-8''%s`, kind, ascii, url.PathEscape(name))
}

func (s *Server) handleZip(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	paths := q["path"]
	if len(paths) == 0 {
		paths = []string{""}
	}
	var abss []string
	for _, p := range paths {
		abs, err := s.resolve(p)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		abss = append(abss, abs)
	}
	name := q.Get("name")
	if name == "" {
		if len(abss) == 1 && s.relPath(abss[0]) != "" {
			name = filepath.Base(abss[0])
		} else {
			name = s.cfg.Get().DeviceName
		}
	}
	streamZip(w, name+".zip", abss)
}

// streamZip writes the given files/folders as a zip, without buffering.
func streamZip(w http.ResponseWriter, filename string, roots []string) {
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", contentDisposition("attachment", filename))
	zw := zip.NewWriter(w)
	defer zw.Close()
	for _, root := range roots {
		base := filepath.Dir(root)
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if hidden(d.Name()) {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			rel, err := filepath.Rel(base, p)
			if err != nil {
				return nil
			}
			name := filepath.ToSlash(rel)
			info, err := d.Info()
			if err != nil {
				return nil
			}
			if d.IsDir() {
				_, _ = zw.CreateHeader(&zip.FileHeader{Name: name + "/", Modified: info.ModTime()})
				return nil
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			hdr, err := zip.FileInfoHeader(info)
			if err != nil {
				return nil
			}
			hdr.Name = name
			hdr.Method = zip.Deflate
			if isCompressed(name) {
				hdr.Method = zip.Store // already compressed; don't waste CPU
			}
			fw, err := zw.CreateHeader(hdr)
			if err != nil {
				return err
			}
			f, err := os.Open(p)
			if err != nil {
				return nil
			}
			_, err = io.Copy(fw, f)
			f.Close()
			return err
		})
	}
}

func isCompressed(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".heic", ".mp4", ".mov", ".mkv",
		".webm", ".mp3", ".m4a", ".aac", ".ogg", ".opus", ".zip", ".gz", ".7z", ".rar", ".pdf", ".apk":
		return true
	}
	return false
}

// activeContent reports whether a type could run script when opened
// directly (HTML, SVG, XML) or is unknown and might be sniffed as such.
func activeContent(ct string) bool {
	if ct == "" {
		return true
	}
	ct = strings.ToLower(ct)
	return strings.Contains(ct, "html") || strings.Contains(ct, "svg") || strings.Contains(ct, "xml") || strings.Contains(ct, "javascript")
}
