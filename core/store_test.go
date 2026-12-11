package core

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func exampleConfig() Config {
	c := DefaultConfig()
	message := "previous failure"
	c.Snippets = append(c.Snippets, Snippet{ID: "snippet-1", Key: "default", Name: "Default", Source: SourceLocal, Content: DefaultSnippet, UpdatedAt: 9, LastAttemptAt: 8, LastUpdateError: &message})
	c.Profiles = append(c.Profiles, Profile{ID: "profile-1", Name: "Main", Snippets: []string{"snippet-1"}, UpdatedAt: 12, NextUpdateAt: 34, LastAttemptAt: 56, Revision: 7})
	id := "profile-1"
	c.CurrentProfileID = &id
	return c
}
func testStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	return &Store{ConfigDir: filepath.Join(dir, "config"), DataDir: filepath.Join(dir, "data")}
}
func TestStoreCompatibility(t *testing.T) {
	s := testStore(t)
	if _, e := s.Load(); e != nil {
		t.Fatal(e)
	}
	c := exampleConfig()
	if e := s.Save(c); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(filepath.Join(s.ConfigDir, "profiles", "profile-1.json"))
	if e != nil {
		t.Fatal(e)
	}
	for _, key := range []string{"updated_at", "next_update_at", "last_attempt_at", "last_update_error", "revision"} {
		if bytes.Contains(b, []byte(key)) {
			t.Fatalf("portable profile leaks %s", key)
		}
	}
	shared, e := os.ReadFile(filepath.Join(s.ConfigDir, "app-config.json"))
	if e != nil {
		t.Fatal(e)
	}
	for _, key := range []string{"app_port", "app_language", "app_theme"} {
		if !bytes.Contains(shared, []byte(key)) {
			t.Fatalf("shared config misses %s", key)
		}
	}
	for _, key := range []string{"profiles", "snippets", "system_proxy_enabled", "current_profile_id"} {
		if bytes.Contains(shared, []byte(key)) {
			t.Fatalf("shared config leaks %s", key)
		}
	}
	snippetFile, e := os.ReadFile(filepath.Join(s.ConfigDir, "snippets", "snippet-1.json"))
	if e != nil {
		t.Fatal(e)
	}
	for _, key := range []string{"updated_at", "last_attempt_at", "last_update_error"} {
		if bytes.Contains(snippetFile, []byte(key)) {
			t.Fatalf("portable snippet leaks %s", key)
		}
	}
	loaded, e := s.Load()
	if e != nil {
		t.Fatal(e)
	}
	if Pretty(loaded) != Pretty(c) {
		t.Fatalf("round trip: %s", Pretty(loaded))
	}
	rt, e := os.ReadFile(filepath.Join(s.DataDir, "app-runtime.json"))
	if e != nil {
		t.Fatal(e)
	}
	for _, key := range []string{"system_proxy_enabled", "current_profile_id"} {
		if !bytes.Contains(rt, []byte(key)) {
			t.Fatalf("runtime misses %s", key)
		}
	}
	if bytes.Contains(rt, []byte("app_theme")) {
		t.Fatal("runtime duplicates shared preferences")
	}
}
func TestFreshInstallSeedsSnippet(t *testing.T) {
	s := testStore(t)
	c, e := s.Load()
	if e != nil {
		t.Fatal(e)
	}
	if len(c.Snippets) != 1 || c.Snippets[0].Source != SourceLocal {
		t.Fatalf("%+v", c.Snippets)
	}
}
func TestStoreSkipsUnchangedWrites(t *testing.T) {
	s := testStore(t)
	if _, e := s.Load(); e != nil {
		t.Fatal(e)
	}
	c := exampleConfig()
	if e := s.Save(c); e != nil {
		t.Fatal(e)
	}
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	files := []string{
		filepath.Join(s.ConfigDir, "app-config.json"),
		filepath.Join(s.ConfigDir, "profiles", "profile-1.json"),
		filepath.Join(s.ConfigDir, "snippets", "snippet-1.json"),
		filepath.Join(s.DataDir, "app-runtime.json"),
	}
	for _, f := range files {
		if e := os.Chtimes(f, old, old); e != nil {
			t.Fatal(e)
		}
	}
	if e := s.Save(c); e != nil {
		t.Fatal(e)
	}
	for _, f := range files {
		info, e := os.Stat(f)
		if e != nil {
			t.Fatal(e)
		}
		if !info.ModTime().Equal(old) {
			t.Fatalf("%s rewritten without changes", filepath.Base(f))
		}
	}
}
func TestRemovedProfileFileDeleted(t *testing.T) {
	s := testStore(t)
	if _, e := s.Load(); e != nil {
		t.Fatal(e)
	}
	c := exampleConfig()
	c.Profiles = append(c.Profiles, Profile{ID: "profile-2", Name: "Second", Snippets: []string{"snippet-1"}})
	if e := s.Save(c); e != nil {
		t.Fatal(e)
	}
	second := filepath.Join(s.ConfigDir, "profiles", "profile-2.json")
	if _, e := os.Stat(second); e != nil {
		t.Fatal(e)
	}
	c.Profiles = c.Profiles[:1]
	if e := s.Save(c); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(second); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("stale profile file kept")
	}
}
func TestConflictCopyIgnored(t *testing.T) {
	s := testStore(t)
	if _, e := s.Load(); e != nil {
		t.Fatal(e)
	}
	c := exampleConfig()
	if e := s.Save(c); e != nil {
		t.Fatal(e)
	}
	copyPath := filepath.Join(s.ConfigDir, "profiles", "profile-1-DESKTOP-2.json")
	if e := AtomicWrite(copyPath, []byte(Pretty(c.Profiles[0]))); e != nil {
		t.Fatal(e)
	}
	loaded, e := s.Load()
	if e != nil || len(loaded.Profiles) != 1 {
		t.Fatalf("%d %v", len(loaded.Profiles), e)
	}
	if e := s.Save(loaded); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(copyPath); e != nil {
		t.Fatal("conflict copy removed")
	}
}

func TestCorruptConfigNotOverwritten(t *testing.T) {
	s := testStore(t)
	path := filepath.Join(s.ConfigDir, "app-config.json")
	if e := AtomicWrite(path, []byte("{broken")); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Load(); e == nil {
		t.Fatal("corrupt config accepted")
	}
	if e := s.Save(DefaultConfig()); e == nil {
		t.Fatal("save after failed load allowed")
	}
	b, _ := os.ReadFile(path)
	if string(b) != "{broken" {
		t.Fatal("corrupt file was overwritten")
	}
}
func TestNullConfigIsNotOverwritten(t *testing.T) {
	s := testStore(t)
	path := filepath.Join(s.ConfigDir, "app-config.json")
	if e := AtomicWrite(path, []byte("null")); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Load(); e == nil {
		t.Fatal("null config accepted")
	}
	if e := s.Save(DefaultConfig()); e == nil {
		t.Fatal("save after invalid config allowed")
	}
	b, _ := os.ReadFile(path)
	if string(b) != "null" {
		t.Fatal("invalid config overwritten")
	}
}
func TestCacheAndUnsafeIDs(t *testing.T) {
	s := testStore(t)
	for _, id := range []string{"../escape", "..", `a\b`, "C:foo", ""} {
		if e := s.WriteProfile(id, "{}"); e == nil {
			t.Fatalf("unsafe id accepted %q", id)
		}
	}
	if e := s.WriteRemote("https://example.test", "hello"); e != nil {
		t.Fatal(e)
	}
	b, e := s.ReadRemote("https://example.test")
	if e != nil || b != "hello" {
		t.Fatal(e)
	}
	if e = s.WriteProfile("test", "{}"); e != nil {
		t.Fatal(e)
	}
	b, e = s.ReadProfile("test")
	if e != nil || b != "{}" {
		t.Fatal(e)
	}
}
func TestArchive(t *testing.T) {
	c := exampleConfig()
	archive := Export(c)
	b := []byte(Pretty(archive))
	for _, k := range []string{"revision", "current_profile_id", "updated_at"} {
		if bytes.Contains(b, []byte(k)) {
			t.Fatalf("archive leaks %s", k)
		}
	}
	got, r, e := Import(b, DefaultConfig())
	if e != nil || r.Added != 2 || len(got.Profiles) != 1 || len(got.Snippets) != 1 {
		t.Fatalf("%+v %v", r, e)
	}
	if got.Profiles[0].Snippets[0] != got.Snippets[0].ID {
		t.Fatal("profile does not reference the imported snippet")
	}
	id := got.Profiles[0].ID
	again, r, e := Import(b, got)
	if e != nil || r.Overwritten != 2 || again.Profiles[0].ID != id {
		t.Fatalf("%+v %v", r, e)
	}
	archive.Profiles = append(archive.Profiles, PortableProfile{Name: "Broken"})
	_, r, e = Import([]byte(Pretty(archive)), got)
	if e != nil || r.Skipped != 1 {
		t.Fatalf("%+v %v", r, e)
	}
	archive.Version = 3
	if _, _, e = Import([]byte(Pretty(archive)), c); e == nil {
		t.Fatal("unknown version accepted")
	}
}
func TestSchedules(t *testing.T) {
	hours := uint32(2)
	p := Profile{UpdateIntervalHours: &hours}
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	next, e := NextUpdate(p, now)
	if e != nil || next != uint64(now.Add(2*time.Hour).Unix()) {
		t.Fatal(next, e)
	}
	cron := "0 30 * * * * *"
	p.UpdateCron = &cron
	next, e = NextUpdate(p, now)
	if e != nil || next != uint64(now.Add(30*time.Minute).Unix()) {
		t.Fatal(next, e)
	}
	bad := "bad"
	p.UpdateCron = &bad
	if ValidateSchedule(p) == nil {
		t.Fatal("invalid cron accepted")
	}
}
func TestCronYearAndWeekdayCompatibility(t *testing.T) {
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		expression string
		want       time.Time
	}{{"0 0 0 1 1 * 2028", time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)}, {"0 0 0 * * 1", time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}, {"0 0 0 1 * 2", time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)}, {"0 0 0 29 2 2", time.Date(2044, 2, 29, 0, 0, 0, 0, time.UTC)}} {
		s, e := parseSchedule(tc.expression)
		if e != nil {
			t.Fatal(e)
		}
		if got := s.Next(now); !got.Equal(tc.want) {
			t.Errorf("%s: %s, want %s", tc.expression, got, tc.want)
		}
	}
}

func TestSaveAllowsEmptyProfile(t *testing.T) {
	s := testStore(t)
	if _, e := s.Load(); e != nil {
		t.Fatal(e)
	}
	c := DefaultConfig()
	c.Snippets = []Snippet{{ID: "s", Key: "s", Name: "S", Source: SourceLocal, Content: `{"outbounds":[]}`}}
	c.Profiles = []Profile{{ID: "p1", Name: "Empty"}, {ID: "p2", Name: "Main", Snippets: []string{"s"}}}
	if e := s.Save(c); e != nil {
		t.Fatal(e)
	}
	loaded, e := s.Load()
	if e != nil {
		t.Fatal(e)
	}
	if len(loaded.Profiles) != 2 {
		t.Fatalf("profiles: %d", len(loaded.Profiles))
	}
}
