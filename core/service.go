package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Service struct {
	Client *http.Client
	Store  *Store
	// Observe reports each snippet resolution so the desktop can keep runtime
	// status for remote snippets.
	Observe func(id string, at uint64, err error)
}

func (s Service) Download(ctx context.Context, name, address string, headers []Header) (string, error) {
	u, e := url.Parse(address)
	if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("invalid subscription URL")
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if e != nil {
		return "", e
	}
	req.Header.Set("User-Agent", "ClashforWindows/0.20.16 clash-verge/2.5.2 NSB/0.1.0")
	for _, h := range headers {
		req.Header.Set(strings.TrimSpace(h.Key), h.Value)
	}
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	resp, e := client.Do(req)
	if e != nil {
		return "", fmt.Errorf("download %s failed: %w", name, e)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("%s returned HTTP %d", name, resp.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, 32<<20+1))
	if e != nil {
		return "", e
	}
	if len(b) > 32<<20 {
		return "", fmt.Errorf("subscription exceeds 32 MiB")
	}
	return string(b), nil
}

// Resolve turns one snippet into a fragment, fetching remote content when needed
// and running the snippet hook before composition.
func (s Service) Resolve(ctx context.Context, sn Snippet, refresh bool) (Fragment, error) {
	f, e := s.ResolveRaw(ctx, sn, refresh)
	if e != nil {
		return f, e
	}
	return s.transform(ctx, sn, f)
}

// ResolveRaw resolves a snippet without running its hook, for previews.
func (s Service) ResolveRaw(ctx context.Context, sn Snippet, refresh bool) (Fragment, error) {
	if sn.Source == SourceLocal {
		var o Object
		if e := json.Unmarshal([]byte(sn.Content), &o); e != nil || o == nil {
			return Fragment{}, fmt.Errorf("snippet %s must be a JSON object", sn.Name)
		}
		return Fragment{Key: sn.Key, Name: sn.Name, Source: sn.Source, Singbox: o, Warnings: []string{}}, nil
	}
	var body string
	if !refresh && s.Store != nil {
		body, _ = s.Store.ReadRemote(sn.URL)
	}
	if body == "" {
		var e error
		body, e = s.Download(ctx, sn.Name, sn.URL, sn.Headers)
		if e != nil {
			return Fragment{}, e
		}
	}
	f, e := ParseFragment(sn, body)
	if e != nil {
		return Fragment{}, fmt.Errorf("%s: %w", sn.Name, e)
	}
	if s.Store != nil {
		if e = s.Store.WriteRemote(sn.URL, body); e != nil {
			return Fragment{}, e
		}
	}
	return f, nil
}

func (s Service) transform(ctx context.Context, sn Snippet, f Fragment) (Fragment, error) {
	if sn.Hook == nil || strings.TrimSpace(*sn.Hook) == "" {
		return f, nil
	}
	out, e := RunHook(ctx, *sn.Hook, "onSnippet", snippetHookInput(sn, f))
	if e != nil {
		return f, fmt.Errorf("snippet %s: %w", sn.Name, e)
	}
	f.Singbox = out
	return f, nil
}

func snippetHookInput(sn Snippet, f Fragment) Object {
	input := Object{"snippet": Object{"key": sn.Key, "name": sn.Name, "source": sn.Source}, "singbox": f.Singbox, "remote": nil}
	if sn.Source == SourceRemote {
		input["remote"] = Object{"url": sn.URL, "format": f.Format}
		if f.Clash != nil {
			input["clash"] = f.Clash
		}
	}
	return input
}

// SnippetHookInput resolves a snippet without its hook, for the hook editor.
func (s Service) SnippetHookInput(ctx context.Context, sn Snippet, refresh bool) (Object, error) {
	f, e := s.ResolveRaw(ctx, sn, refresh)
	if e != nil {
		return nil, e
	}
	return snippetHookInput(sn, f), nil
}

func (s Service) fragments(ctx context.Context, c Config, p Profile, refresh bool) ([]Fragment, []string, error) {
	fragments := []Fragment{}
	warnings := []string{}
	if len(p.Snippets) == 0 {
		return nil, warnings, fmt.Errorf("profile %s has no snippets", p.Name)
	}
	for _, id := range p.Snippets {
		if e := ctx.Err(); e != nil {
			return nil, warnings, e
		}
		sn, ok := c.Snippet(id)
		if !ok {
			return nil, warnings, fmt.Errorf("profile %s references a missing snippet", p.Name)
		}
		f, e := s.Resolve(ctx, sn, refresh)
		if s.Observe != nil && sn.Source == SourceRemote {
			s.Observe(id, uint64(time.Now().Unix()), e)
		}
		if e != nil {
			return nil, warnings, e
		}
		warnings = append(warnings, f.Warnings...)
		fragments = append(fragments, f)
	}
	return fragments, warnings, nil
}

// ProfileHookInput composes a profile without its hook, for the hook editor.
func (s Service) ProfileHookInput(ctx context.Context, c Config, p Profile, refresh bool) (Object, error) {
	fragments, _, e := s.fragments(ctx, c, p, refresh)
	if e != nil {
		return nil, e
	}
	config, _, e := Compose(fragments)
	if e != nil {
		return nil, e
	}
	return Object{"singbox": config, "snippets": snippetInputs(fragments)}, nil
}

// FinalizeHookInput generates a profile for the onFinalize debugger.
func (s Service) FinalizeHookInput(ctx context.Context, c Config, p Profile, refresh bool) (Object, error) {
	body, _, e := s.Generate(ctx, c, p, refresh)
	if e != nil {
		return nil, e
	}
	var o Object
	if e = json.Unmarshal([]byte(body), &o); e != nil {
		return nil, e
	}
	return Object{"singbox": o}, nil
}

func (s Service) Generate(ctx context.Context, c Config, p Profile, refresh bool) (string, []string, error) {
	fragments, warnings, e := s.fragments(ctx, c, p, refresh)
	if e != nil {
		return "", warnings, e
	}
	hook := ""
	if p.Hook != nil {
		hook = *p.Hook
	}
	body, more, e := BuildConfig(ctx, fragments, hook)
	warnings = append(warnings, more...)
	return body, warnings, e
}

func ValidateSchedule(p Profile) error {
	if p.UpdateCron != nil && strings.TrimSpace(*p.UpdateCron) != "" {
		_, e := parseSchedule(*p.UpdateCron)
		return e
	}
	if p.UpdateIntervalHours != nil && *p.UpdateIntervalHours == 0 {
		return fmt.Errorf("update interval must be positive")
	}
	return nil
}
func NextUpdate(p Profile, now time.Time) (uint64, error) {
	if p.UpdateCron != nil && strings.TrimSpace(*p.UpdateCron) != "" {
		s, e := parseSchedule(*p.UpdateCron)
		if e != nil {
			return 0, e
		}
		next := s.Next(now)
		if next.IsZero() {
			return 0, nil
		}
		return uint64(next.Unix()), nil
	}
	if p.UpdateIntervalHours != nil {
		return uint64(now.Add(time.Duration(*p.UpdateIntervalHours) * time.Hour).Unix()), nil
	}
	return 0, nil
}
