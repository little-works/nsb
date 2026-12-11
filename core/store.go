package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Store struct {
	ConfigDir, DataDir string
	mu                 sync.Mutex
	writable           bool
}
type profileRuntime struct {
	UpdatedAt       uint64  `json:"updated_at"`
	NextUpdateAt    uint64  `json:"next_update_at"`
	LastAttemptAt   uint64  `json:"last_attempt_at"`
	LastUpdateError *string `json:"last_update_error"`
	Revision        uint64  `json:"revision"`
}
type preferences struct {
	AppPort     uint16 `json:"app_port"`
	AppLanguage string `json:"app_language"`
	AppTheme    string `json:"app_theme"`
}
type snippetRuntime struct {
	UpdatedAt       uint64  `json:"updated_at"`
	LastAttemptAt   uint64  `json:"last_attempt_at"`
	LastUpdateError *string `json:"last_update_error"`
}
type runtimeState struct {
	CurrentProfileID *string                   `json:"current_profile_id"`
	Profiles         map[string]profileRuntime `json:"profiles"`
	Snippets         map[string]snippetRuntime `json:"snippets"`
	SystemProxy      *bool                     `json:"system_proxy_enabled"`
	Preferences      *struct {
		SystemProxyEnabled bool `json:"system_proxy_enabled"`
	} `json:"preferences"`
}

var profileRuntimeFields = []string{"updated_at", "next_update_at", "last_attempt_at", "last_update_error", "revision"}
var snippetRuntimeFields = []string{"updated_at", "last_attempt_at", "last_update_error"}

func (s *Store) profilesDir() string { return filepath.Join(s.ConfigDir, "profiles") }
func (s *Store) snippetsDir() string { return filepath.Join(s.ConfigDir, "snippets") }

// Load reads per-entry files from the config directory and machine-local state from the data directory.
func (s *Store) Load() (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writable = false
	c := DefaultConfig()
	_, err := os.Stat(s.profilesDir())
	fresh := errors.Is(err, os.ErrNotExist)
	if err == nil {
		var e error
		if c.Profiles, e = s.loadProfiles(); e != nil {
			return c, e
		}
		if c.Snippets, e = s.loadSnippets(); e != nil {
			return c, e
		}
	} else if !fresh {
		return c, err
	}
	if fresh && len(c.Snippets) == 0 {
		c.Snippets = append(c.Snippets, Snippet{ID: NewID(), Name: "Default", Source: SourceLocal, Content: DefaultSnippet})
	}
	if e := s.loadPreferences(&c); e != nil {
		return c, e
	}
	rt, e := s.loadRuntime()
	if e != nil {
		return c, e
	}
	if rt.SystemProxy != nil {
		c.SystemProxyEnabled = *rt.SystemProxy
	} else if rt.Preferences != nil {
		c.SystemProxyEnabled = rt.Preferences.SystemProxyEnabled
	}
	if rt.CurrentProfileID != nil {
		c.CurrentProfileID = rt.CurrentProfileID
	}
	validCurrent := false
	for i := range c.Profiles {
		p := &c.Profiles[i]
		if p.ID == "" {
			p.ID = NewID()
		}
		if v, ok := rt.Profiles[p.ID]; ok {
			p.UpdatedAt = v.UpdatedAt
			p.NextUpdateAt = v.NextUpdateAt
			p.LastAttemptAt = v.LastAttemptAt
			p.LastUpdateError = v.LastUpdateError
			p.Revision = v.Revision
		}
		if c.CurrentProfileID != nil && p.ID == *c.CurrentProfileID {
			validCurrent = true
		}
	}
	if !validCurrent {
		c.CurrentProfileID = nil
	}
	for i := range c.Snippets {
		sn := &c.Snippets[i]
		if v, ok := rt.Snippets[sn.ID]; ok {
			sn.UpdatedAt = v.UpdatedAt
			sn.LastAttemptAt = v.LastAttemptAt
			sn.LastUpdateError = v.LastUpdateError
		}
	}
	names := map[string]bool{}
	unique := func(name, fallback string) string {
		base := strings.TrimSpace(name)
		if base == "" {
			base = fallback
		}
		v := base
		for n := 2; names[v]; n++ {
			v = fmt.Sprintf("%s %d", base, n)
		}
		names[v] = true
		return v
	}
	for i := range c.Snippets {
		c.Snippets[i].Name = unique(c.Snippets[i].Name, "Snippet")
	}
	keys := map[string]bool{}
	for i := range c.Snippets {
		c.Snippets[i].Key = UniqueSnippetKey(c.Snippets[i].Key, c.Snippets[i].Name, keys)
	}
	names = map[string]bool{}
	for i := range c.Profiles {
		c.Profiles[i].Name = unique(c.Profiles[i].Name, "Profile")
	}
	s.writable = true
	return c, nil
}

// loadPreferences reads shared UI preferences; profiles and templates live in their own files.
func (s *Store) loadPreferences(c *Config) error {
	b, err := os.ReadFile(filepath.Join(s.ConfigDir, "app-config.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var root Object
	if err = json.Unmarshal(b, &root); err != nil || root == nil {
		return fmt.Errorf("configuration must be a JSON object; original file was not modified")
	}
	p := preferences{c.AppPort, c.AppLanguage, c.AppTheme}
	if err = json.Unmarshal(b, &p); err != nil {
		return fmt.Errorf("configuration was not modified: %w", err)
	}
	c.AppPort, c.AppLanguage, c.AppTheme = p.AppPort, p.AppLanguage, p.AppTheme
	return nil
}

func (s *Store) loadProfiles() ([]Profile, error) {
	entries, err := os.ReadDir(s.profilesDir())
	if err != nil {
		return nil, err
	}
	profiles := []Profile{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		if !safeID(id) {
			return nil, fmt.Errorf("invalid profile file %q", entry.Name())
		}
		b, err := os.ReadFile(filepath.Join(s.profilesDir(), entry.Name()))
		if err != nil {
			return nil, err
		}
		var root Object
		if err = json.Unmarshal(b, &root); err != nil || root == nil {
			return nil, fmt.Errorf("profile %q must be a JSON object; original file was not modified", id)
		}
		var p Profile
		if err = json.Unmarshal(b, &p); err != nil {
			return nil, fmt.Errorf("profile %q was not modified: %w", id, err)
		}
		if p.ID != id {
			continue // sync conflict copy; keep the file for the user to inspect
		}
		profiles = append(profiles, p)
	}
	return profiles, nil
}

func (s *Store) loadSnippets() ([]Snippet, error) {
	entries, err := os.ReadDir(s.snippetsDir())
	if errors.Is(err, os.ErrNotExist) {
		return []Snippet{}, nil
	}
	if err != nil {
		return nil, err
	}
	snippets := []Snippet{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		if !safeID(id) {
			return nil, fmt.Errorf("invalid snippet file %q", entry.Name())
		}
		b, err := os.ReadFile(filepath.Join(s.snippetsDir(), entry.Name()))
		if err != nil {
			return nil, err
		}
		var root Object
		if err = json.Unmarshal(b, &root); err != nil || root == nil {
			return nil, fmt.Errorf("snippet %q must be a JSON object; original file was not modified", id)
		}
		var sn Snippet
		if err = json.Unmarshal(b, &sn); err != nil {
			return nil, fmt.Errorf("snippet %q was not modified: %w", id, err)
		}
		if sn.ID != id {
			continue // sync conflict copy; keep the file for the user to inspect
		}
		snippets = append(snippets, sn)
	}
	return snippets, nil
}

func (s *Store) loadRuntime() (runtimeState, error) {
	rt := runtimeState{}
	b, err := os.ReadFile(filepath.Join(s.DataDir, "app-runtime.json"))
	if errors.Is(err, os.ErrNotExist) {
		return rt, nil
	}
	if err != nil {
		return rt, err
	}
	var root Object
	if err = json.Unmarshal(b, &root); err != nil || root == nil {
		return rt, fmt.Errorf("runtime state must be a JSON object")
	}
	if err = json.Unmarshal(b, &rt); err != nil {
		return rt, err
	}
	return rt, nil
}

// Save writes one file per snippet and profile, then machine-local state to the data directory.
func (s *Store) Save(c Config) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.writable {
		return fmt.Errorf("configuration cannot be saved until successfully loaded")
	}
	if err := c.Validate(); err != nil {
		return err
	}
	if err := s.saveSnippets(c.Snippets); err != nil {
		return err
	}
	if err := s.saveProfiles(c.Profiles); err != nil {
		return err
	}
	if err := writeIfChanged(filepath.Join(s.ConfigDir, "app-config.json"), []byte(Pretty(preferences{c.AppPort, c.AppLanguage, c.AppTheme}))); err != nil {
		return err
	}
	rt := runtimeState{
		CurrentProfileID: c.CurrentProfileID,
		SystemProxy:      &c.SystemProxyEnabled,
		Profiles:         map[string]profileRuntime{},
		Snippets:         map[string]snippetRuntime{},
	}
	for _, p := range c.Profiles {
		rt.Profiles[p.ID] = profileRuntime{p.UpdatedAt, p.NextUpdateAt, p.LastAttemptAt, p.LastUpdateError, p.Revision}
	}
	for _, sn := range c.Snippets {
		rt.Snippets[sn.ID] = snippetRuntime{sn.UpdatedAt, sn.LastAttemptAt, sn.LastUpdateError}
	}
	return writeIfChanged(filepath.Join(s.DataDir, "app-runtime.json"), []byte(Pretty(rt)))
}

func (s *Store) saveProfiles(profiles []Profile) error {
	if err := os.MkdirAll(s.profilesDir(), 0700); err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, p := range profiles {
		if !safeID(p.ID) {
			return fmt.Errorf("invalid profile id %q", p.ID)
		}
		portable := objJSON(p)
		for _, k := range profileRuntimeFields {
			delete(portable, k)
		}
		name := p.ID + ".json"
		keep[name] = true
		if err := writeIfChanged(filepath.Join(s.profilesDir(), name), []byte(Pretty(portable))); err != nil {
			return err
		}
	}
	return removeStale(s.profilesDir(), keep)
}

func (s *Store) saveSnippets(snippets []Snippet) error {
	if err := os.MkdirAll(s.snippetsDir(), 0700); err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, sn := range snippets {
		if !safeID(sn.ID) {
			return fmt.Errorf("invalid snippet id %q", sn.ID)
		}
		portable := objJSON(sn)
		for _, k := range snippetRuntimeFields {
			delete(portable, k)
		}
		name := sn.ID + ".json"
		keep[name] = true
		if err := writeIfChanged(filepath.Join(s.snippetsDir(), name), []byte(Pretty(portable))); err != nil {
			return err
		}
	}
	return removeStale(s.snippetsDir(), keep)
}

func removeStale(dir string, keep map[string]bool) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") || keep[entry.Name()] {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		// Only remove entries this store wrote; sync conflict copies keep foreign ids and stay.
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var v struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(b, &v) != nil || v.ID != strings.TrimSuffix(entry.Name(), ".json") {
			continue
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func writeIfChanged(path string, b []byte) error {
	old, err := os.ReadFile(path)
	if err == nil && bytes.Equal(old, b) {
		return nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return AtomicWrite(path, b)
}

func objJSON(v any) Object {
	b, _ := json.Marshal(v)
	var o Object
	_ = json.Unmarshal(b, &o)
	return o
}
func AtomicWrite(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".nsb-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err = f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return replaceFile(tmp, path)
}
func safeID(id string) bool {
	return id != "" && id != "." && id != ".." && !strings.ContainsAny(id, "/\\:")
}
func (s *Store) ProfilePath(id string) (string, error) {
	if !safeID(id) {
		return "", fmt.Errorf("invalid profile id")
	}
	return filepath.Join(s.DataDir, "runtime", "profiles", id+".json"), nil
}
func (s *Store) ReadProfile(id string) (string, error) {
	p, e := s.ProfilePath(id)
	if e != nil {
		return "", e
	}
	b, e := os.ReadFile(p)
	if errors.Is(e, os.ErrNotExist) {
		b, e = os.ReadFile(strings.TrimSuffix(p, ".json"))
	}
	return string(b), e
}
func (s *Store) WriteProfile(id, content string) error {
	p, e := s.ProfilePath(id)
	if e != nil {
		return e
	}
	if e = AtomicWrite(p, []byte(content)); e != nil {
		return e
	}
	if e = os.Remove(p + ".invalid"); e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	return nil
}
func (s *Store) InvalidateProfile(id string) error {
	p, e := s.ProfilePath(id)
	if e != nil {
		return e
	}
	return AtomicWrite(p+".invalid", []byte("definition changed"))
}
func (s *Store) ProfileInvalid(id string) bool {
	p, e := s.ProfilePath(id)
	if e != nil {
		return true
	}
	_, e = os.Stat(p + ".invalid")
	return !errors.Is(e, os.ErrNotExist)
}
func (s *Store) remotePath(url string) string {
	return filepath.Join(s.DataDir, "runtime", "remotes", fmt.Sprintf("%x.raw.txt", sha256.Sum256([]byte(url))))
}
func (s *Store) ReadRemote(url string) (string, error) {
	b, e := os.ReadFile(s.remotePath(url))
	return string(b), e
}
func (s *Store) WriteRemote(url, body string) error {
	return AtomicWrite(s.remotePath(url), []byte(body))
}
