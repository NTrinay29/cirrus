// Package config stores Cirrus settings in a JSON file in the data directory.
package config

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Tuned so login stays well under a second on old phones.
const pbkdf2Iterations = 310_000

// Share is a public, read-only link to a file or folder.
type Share struct {
	Token     string    `json:"token"`
	Path      string    `json:"path"` // relative to storage root, slash-separated
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt,omitzero"`
	Downloads int       `json:"downloads"`
}

// Expired reports whether the share has passed its expiry time.
func (s Share) Expired() bool {
	return !s.ExpiresAt.IsZero() && time.Now().After(s.ExpiresAt)
}

// Settings is the persisted configuration.
type Settings struct {
	DeviceName    string           `json:"deviceName"`
	StorageDir    string           `json:"storageDir"`
	PasswordHash  string           `json:"passwordHash"` // pbkdf2$iter$salt$hash
	SessionSecret string           `json:"sessionSecret"`
	RemoteEnabled bool             `json:"remoteEnabled"` // embedded Tailscale on
	PublicEnabled bool             `json:"publicEnabled"` // Funnel public link on
	Shares        map[string]Share `json:"shares"`
}

// Store guards Settings and persists them atomically.
type Store struct {
	mu   sync.RWMutex
	path string
	s    Settings
}

// Open loads (or initialises) the config file in dataDir.
func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	st := &Store{path: filepath.Join(dataDir, "config.json")}
	b, err := os.ReadFile(st.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(b, &st.s); err != nil {
			return nil, fmt.Errorf("parse %s: %w", st.path, err)
		}
	}
	if st.s.Shares == nil {
		st.s.Shares = map[string]Share{}
	}
	if st.s.SessionSecret == "" {
		st.s.SessionSecret = RandomToken(32)
		if err := st.saveLocked(); err != nil {
			return nil, err
		}
	}
	return st, nil
}

// Get returns a copy of the current settings.
func (st *Store) Get() Settings {
	st.mu.RLock()
	defer st.mu.RUnlock()
	c := st.s
	c.Shares = make(map[string]Share, len(st.s.Shares))
	for k, v := range st.s.Shares {
		c.Shares[k] = v
	}
	return c
}

// Configured reports whether first-run setup has been completed.
func (st *Store) Configured() bool {
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.s.PasswordHash != "" && st.s.StorageDir != ""
}

// Update applies fn to the settings and saves them.
func (st *Store) Update(fn func(s *Settings)) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	fn(&st.s)
	return st.saveLocked()
}

func (st *Store) saveLocked() error {
	b, err := json.MarshalIndent(st.s, "", "  ")
	if err != nil {
		return err
	}
	tmp := st.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, st.path)
}

// HashPassword returns an encoded PBKDF2-SHA256 hash.
func HashPassword(pw string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, pw, salt, pbkdf2Iterations, 32)
	if err != nil {
		return "", err
	}
	enc := base64.RawStdEncoding
	return fmt.Sprintf("pbkdf2$%d$%s$%s", pbkdf2Iterations, enc.EncodeToString(salt), enc.EncodeToString(key)), nil
}

// CheckPassword verifies pw against an encoded hash in constant time.
func CheckPassword(encoded, pw string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2" {
		return false
	}
	var iter int
	if _, err := fmt.Sscanf(parts[1], "%d", &iter); err != nil || iter < 1 {
		return false
	}
	enc := base64.RawStdEncoding
	salt, err1 := enc.DecodeString(parts[2])
	want, err2 := enc.DecodeString(parts[3])
	if err1 != nil || err2 != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, pw, salt, iter, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

// RandomToken returns a URL-safe random string of n bytes of entropy.
func RandomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
