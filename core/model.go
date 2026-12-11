package core

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

type Object = map[string]any

type Header struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

const (
	SourceLocal  = "local"
	SourceRemote = "remote"
)

// Snippet is one sing-box fragment. A local snippet carries JSON edited in the
// app; a remote snippet is resolved from a subscription URL.
type Snippet struct {
	ID string `json:"id"`
	// Key identifies the snippet inside hooks; it must stay unique.
	Key             string   `json:"key"`
	Name            string   `json:"name"`
	Source          string   `json:"source"`
	Content         string   `json:"content,omitempty"`
	URL             string   `json:"url,omitempty"`
	Headers         []Header `json:"headers,omitempty"`
	Hook            *string  `json:"hook,omitempty"`
	UpdatedAt       uint64   `json:"updated_at"`
	LastAttemptAt   uint64   `json:"last_attempt_at"`
	LastUpdateError *string  `json:"last_update_error"`
}

type Profile struct {
	ID                  string   `json:"id"`
	Name                string   `json:"name"`
	Snippets            []string `json:"snippets"`
	Hook                *string  `json:"hook"`
	UpdateIntervalHours *uint32  `json:"update_interval_hours"`
	UpdateCron          *string  `json:"update_cron"`
	UpdatedAt           uint64   `json:"updated_at"`
	NextUpdateAt        uint64   `json:"next_update_at"`
	LastAttemptAt       uint64   `json:"last_attempt_at"`
	LastUpdateError     *string  `json:"last_update_error"`
	Revision            uint64   `json:"revision"`
}

type Config struct {
	AppPort            uint16    `json:"app_port"`
	SystemProxyEnabled bool      `json:"system_proxy_enabled"`
	AppLanguage        string    `json:"app_language"`
	AppTheme           string    `json:"app_theme,omitempty"`
	Profiles           []Profile `json:"profiles"`
	Snippets           []Snippet `json:"snippets"`
	CurrentProfileID   *string   `json:"current_profile_id"`
}

func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

func DefaultConfig() Config {
	return Config{AppPort: 8787, AppLanguage: "zh-CN", AppTheme: "system", Profiles: []Profile{}, Snippets: []Snippet{}}
}

func (s Snippet) Validate() error {
	switch s.Source {
	case SourceLocal:
		var o Object
		if err := json.Unmarshal([]byte(s.Content), &o); err != nil || o == nil {
			return fmt.Errorf("snippet %q must be a JSON object", s.Name)
		}
	case SourceRemote:
		u, err := url.Parse(s.URL)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("invalid URL for snippet %q", s.Name)
		}
	default:
		return fmt.Errorf("invalid source %q in snippet %q", s.Source, s.Name)
	}
	return nil
}

// RemoveSnippet deletes a snippet and every reference to it.
func (c *Config) RemoveSnippet(id string) {
	for i, s := range c.Snippets {
		if s.ID == id {
			c.Snippets = append(c.Snippets[:i], c.Snippets[i+1:]...)
			break
		}
	}
	for i := range c.Profiles {
		p := &c.Profiles[i]
		kept := p.Snippets[:0]
		for _, sid := range p.Snippets {
			if sid != id {
				kept = append(kept, sid)
			}
		}
		p.Snippets = kept
	}
}

func (c Config) Snippet(id string) (Snippet, bool) {
	for _, s := range c.Snippets {
		if s.ID == id {
			return s, true
		}
	}
	return Snippet{}, false
}

// SnippetKey derives a snippet key from its name when none is set.
func SnippetKey(name string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(name)), "-")
}

// UniqueSnippetKey fills a missing key and numbers collisions with earlier entries.
func UniqueSnippetKey(key, name string, used map[string]bool) string {
	base := strings.TrimSpace(key)
	if base == "" {
		base = SnippetKey(name)
	}
	v := base
	for n := 2; used[v]; n++ {
		v = fmt.Sprintf("%s-%d", base, n)
	}
	used[v] = true
	return v
}

func (c Config) Validate() error {
	ids := map[string]bool{}
	names := map[string]bool{}
	keys := map[string]bool{}
	for _, s := range c.Snippets {
		if s.ID == "" || ids[s.ID] || strings.TrimSpace(s.Name) == "" || names[s.Name] {
			return fmt.Errorf("invalid or duplicate snippet: %q", s.Name)
		}
		if strings.TrimSpace(s.Key) == "" || keys[s.Key] {
			return fmt.Errorf("invalid or duplicate snippet key: %q", s.Key)
		}
		if err := s.Validate(); err != nil {
			return err
		}
		ids[s.ID] = true
		names[s.Name] = true
		keys[s.Key] = true
	}
	profiles := map[string]bool{}
	profileNames := map[string]bool{}
	for _, p := range c.Profiles {
		if p.ID == "" || profiles[p.ID] || strings.TrimSpace(p.Name) == "" || profileNames[p.Name] {
			return fmt.Errorf("invalid or duplicate profile: %q", p.Name)
		}
		profiles[p.ID] = true
		profileNames[p.Name] = true
		used := map[string]bool{}
		for _, id := range p.Snippets {
			if _, ok := c.Snippet(id); !ok {
				return fmt.Errorf("profile %q references a missing snippet", p.Name)
			}
			if used[id] {
				return fmt.Errorf("profile %q references the same snippet twice", p.Name)
			}
			used[id] = true
		}
		if err := ValidateSchedule(p); err != nil {
			return err
		}
	}
	return nil
}

func Clone[T any](v T) T {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out T
	if err = json.Unmarshal(b, &out); err != nil {
		panic(err)
	}
	return out
}

func str(v any) string { s, _ := v.(string); return s }
func obj(v any) Object { o, _ := v.(map[string]any); return o }
func arr(v any) []any  { a, _ := v.([]any); return a }

func Pretty(v any) string { b, _ := json.MarshalIndent(v, "", "  "); return string(b) }
