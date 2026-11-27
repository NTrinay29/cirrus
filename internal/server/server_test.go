package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"cirrus/internal/config"
)

func newTestServer(t *testing.T) (*httptest.Server, *http.Client, string) {
	t.Helper()
	dir := t.TempDir()
	cfg, err := config.Open(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	web := fstest.MapFS{
		"index.html":    {Data: []byte("app")},
		"share.html":    {Data: []byte("share")},
		"favicon.svg":   {Data: []byte("<svg/>")},
		"assets/app.js": {Data: []byte("")},
	}
	store := filepath.Join(dir, "store")
	s := New(Options{Config: cfg, Web: web, DefaultStorage: store, Port: 8080, ThumbDir: filepath.Join(dir, "thumbs")})
	ts := httptest.NewServer(s)
	t.Cleanup(ts.Close)
	jar, _ := cookiejar.New(nil)
	return ts, &http.Client{Jar: jar}, store
}

func call(t *testing.T, c *http.Client, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var r io.Reader
	if b, ok := body.([]byte); ok {
		r = bytes.NewReader(b)
	} else if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, url, r)
	req.Header.Set("X-Cirrus", "1")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestFlow(t *testing.T) {
	ts, c, store := newTestServer(t)
	u := ts.URL

	if code, _ := call(t, c, "GET", u+"/api/list", nil); code != http.StatusPreconditionFailed {
		t.Fatalf("list before setup: %d", code)
	}
	if code, out := call(t, c, "POST", u+"/api/setup", map[string]string{"password": "password123", "deviceName": "t"}); code != 200 {
		t.Fatalf("setup: %d %v", code, out)
	}
	if code, out := call(t, c, "PUT", u+"/api/upload?path=a/b/hello.txt", []byte("hi")); code != 200 {
		t.Fatalf("upload: %d %v", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(store, "a", "b", "hello.txt")); string(b) != "hi" {
		t.Fatalf("file content %q", b)
	}
	for _, bad := range []string{"../x.txt", "a/../../x.txt", "..%2Fx.txt"} {
		if code, _ := call(t, c, "PUT", u+"/api/upload?path="+bad, []byte("x")); code == 200 {
			t.Fatalf("traversal upload %q accepted", bad)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(store), "x.txt")); err == nil {
		t.Fatal("file escaped the storage folder")
	}

	// Delete goes to Trash and can be restored.
	call(t, c, "POST", u+"/api/delete", map[string]any{"paths": []string{"a"}})
	if _, err := os.Stat(filepath.Join(store, "a")); !os.IsNotExist(err) {
		t.Fatal("folder not removed")
	}
	_, tr := call(t, c, "GET", u+"/api/trash", nil)
	items := tr["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("trash items: %v", items)
	}
	id := items[0].(map[string]any)["id"].(string)
	call(t, c, "POST", u+"/api/trash/restore", map[string]any{"ids": []string{id}})
	if _, err := os.Stat(filepath.Join(store, "a", "b", "hello.txt")); err != nil {
		t.Fatal("not restored")
	}

	// Share links work without a session.
	_, sh := call(t, c, "POST", u+"/api/shares", map[string]any{"path": "a/b/hello.txt"})
	resp, err := http.Get(u + "/s/" + sh["token"].(string) + "/file")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "hi" {
		t.Fatalf("share content %q", b)
	}

	// Requests without a session or CSRF header are refused.
	if resp, _ := http.Get(u + "/api/list"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous list: %d", resp.StatusCode)
	}
	req, _ := http.NewRequest("POST", u+"/api/mkdir", strings.NewReader(`{"name":"x"}`))
	if resp, _ := c.Do(req); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("missing CSRF header: %d", resp.StatusCode)
	}
}

func TestSetupOnlyFromDevice(t *testing.T) {
	ts, c, _ := newTestServer(t)
	req, _ := http.NewRequest("POST", ts.URL+"/api/setup", strings.NewReader(`{"password":"password123"}`))
	req.RemoteAddr = "192.168.1.20:5555"
	rec := httptest.NewRecorder()
	ts.Config.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("remote setup: %d", rec.Code)
	}
	_ = c
}

func TestOrientation(t *testing.T) {
	// Minimal JPEG: SOI + APP1 Exif with IFD0 orientation=6 (big endian).
	tiff := []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0, 0, 0, 0, 0, 0, 0}
	seg := append([]byte("Exif\x00\x00"), tiff...)
	n := len(seg) + 2
	jpg := append([]byte{0xFF, 0xD8, 0xFF, 0xE1, byte(n >> 8), byte(n)}, seg...)
	jpg = append(jpg, 0xFF, 0xDA)
	if o := jpegOrientation(bytes.NewReader(jpg)); o != 6 {
		t.Fatalf("orientation = %d, want 6", o)
	}
}
