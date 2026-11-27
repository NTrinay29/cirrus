package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"cirrus/internal/config"
)

// Deleted items are moved into <storage>/.cirrus-trash/<id>/<name>, with
// the original location recorded in <storage>/.cirrus-trash/<id>.json.
// Keeping the trash inside the storage folder means "delete" is a cheap
// rename on the same disk, even for huge folders.

const trashDirName = ".cirrus-trash"

// TrashRetention is how long deleted items are kept before being purged.
const TrashRetention = 30 * 24 * time.Hour

type trashMeta struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	OrigPath  string    `json:"origPath"` // relative to storage root
	IsDir     bool      `json:"isDir"`
	Size      int64     `json:"size"`
	DeletedAt time.Time `json:"deletedAt"`
}

func (s *Server) trashRoot() string {
	return filepath.Join(s.cfg.Get().StorageDir, trashDirName)
}

// validTrashID guards against path tricks in client-supplied IDs.
func validTrashID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// moveToTrash moves abs (inside storage) into the trash.
func (s *Server) moveToTrash(abs string) error {
	root := s.trashRoot()
	if within(root, abs) {
		return os.RemoveAll(abs) // deleting something already in the trash
	}
	fi, err := os.Lstat(abs)
	if err != nil {
		return err
	}
	id := config.RandomToken(12)
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	meta := trashMeta{
		ID: id, Name: fi.Name(), OrigPath: s.relPath(abs),
		IsDir: fi.IsDir(), DeletedAt: time.Now(),
	}
	if fi.IsDir() {
		meta.Size = dirSize(abs)
	} else {
		meta.Size = fi.Size()
	}
	if err := os.Rename(abs, filepath.Join(dir, fi.Name())); err != nil {
		os.Remove(dir)
		return err
	}
	b, _ := json.Marshal(meta)
	return os.WriteFile(filepath.Join(root, id+".json"), b, 0o644)
}

func dirSize(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if i, err := d.Info(); err == nil {
				total += i.Size()
			}
		}
		return nil
	})
	return total
}

func (s *Server) readTrash() []trashMeta {
	root := s.trashRoot()
	des, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []trashMeta
	for _, d := range des {
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, d.Name()))
		if err != nil {
			continue
		}
		var m trashMeta
		if json.Unmarshal(b, &m) != nil || !validTrashID(m.ID) {
			continue
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DeletedAt.After(out[j].DeletedAt) })
	return out
}

func (s *Server) removeTrashItem(id string) error {
	if !validTrashID(id) {
		return errors.New("invalid id")
	}
	root := s.trashRoot()
	if err := os.RemoveAll(filepath.Join(root, id)); err != nil {
		return err
	}
	err := os.Remove(filepath.Join(root, id+".json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// PurgeTrash permanently deletes items older than TrashRetention.
func (s *Server) PurgeTrash() {
	if !s.cfg.Configured() {
		return
	}
	cut := time.Now().Add(-TrashRetention)
	for _, m := range s.readTrash() {
		if m.DeletedAt.Before(cut) {
			_ = s.removeTrashItem(m.ID)
		}
	}
}

func (s *Server) handleTrashList(w http.ResponseWriter, r *http.Request) {
	items := s.readTrash()
	if items == nil {
		items = []trashMeta{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "retentionDays": int(TrashRetention.Hours() / 24)})
}

type idsReq struct {
	IDs []string `json:"ids"`
}

func (s *Server) handleTrashRestore(w http.ResponseWriter, r *http.Request) {
	var req idsReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	byID := map[string]trashMeta{}
	for _, m := range s.readTrash() {
		byID[m.ID] = m
	}
	var failed []string
	for _, id := range req.IDs {
		m, ok := byID[id]
		if !ok {
			failed = append(failed, id)
			continue
		}
		dst, err := s.resolve(m.OrigPath)
		if err != nil || s.relPath(dst) == "" || within(s.trashRoot(), dst) {
			failed = append(failed, id)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			failed = append(failed, id)
			continue
		}
		dst = uniquePath(dst)
		if err := os.Rename(filepath.Join(s.trashRoot(), id, m.Name), dst); err != nil {
			failed = append(failed, id)
			continue
		}
		_ = s.removeTrashItem(id)
	}
	s.usage.invalidate()
	writeJSON(w, http.StatusOK, map[string]any{"failed": failed})
}

func (s *Server) handleTrashDelete(w http.ResponseWriter, r *http.Request) {
	var req idsReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	var failed []string
	for _, id := range req.IDs {
		if err := s.removeTrashItem(id); err != nil {
			failed = append(failed, id)
		}
	}
	s.usage.invalidate()
	writeJSON(w, http.StatusOK, map[string]any{"failed": failed})
}

func (s *Server) handleTrashEmpty(w http.ResponseWriter, r *http.Request) {
	err := os.RemoveAll(s.trashRoot())
	s.usage.invalidate()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
