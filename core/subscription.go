package core

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/tidwall/jsonc"
	"gopkg.in/yaml.v3"
)

// Fragment is one resolved snippet: the sing-box object that will be composed.
// Clash keeps the parsed subscription document so hooks can read the source.
type Fragment struct {
	Key      string
	Name     string
	Source   string
	Format   string
	Singbox  Object
	Clash    Object
	Warnings []string
}

// ParseFragment converts a subscription body into a sing-box fragment. The
// format is detected from the body: JSONC, then Clash YAML, then links.
func ParseFragment(s Snippet, body string) (Fragment, error) {
	f := Fragment{Key: s.Key, Name: s.Name, Source: s.Source, Warnings: []string{}}
	if ok, err := parseSingboxBody(&f, s, body); ok {
		return f, err
	}
	if ok, err := parseClashBody(&f, s, body); ok {
		return f, err
	}
	if outbounds, warnings, err := parseLinks(s.Name, body); err == nil {
		f.Format = "links"
		f.Singbox = Object{"outbounds": outbounds}
		f.Warnings = warnings
		return f, nil
	}
	return f, fmt.Errorf("remote %s is not a sing-box config, a Clash document with proxies, or a supported link list", s.Name)
}

func parseSingboxBody(f *Fragment, s Snippet, body string) (bool, error) {
	var o Object
	if err := json.Unmarshal(jsonc.ToJSON([]byte(body)), &o); err != nil || o == nil {
		return false, nil
	}
	if arr(o["outbounds"]) == nil {
		if arr(o["proxies"]) != nil {
			return false, nil // Clash document written as JSON
		}
		return true, fmt.Errorf("remote %s is missing outbounds", s.Name)
	}
	for _, v := range arr(o["outbounds"]) {
		item := obj(v)
		if item == nil {
			return true, fmt.Errorf("outbound in remote %s must be an object", s.Name)
		}
		if err := normalizeTag(item, s.Name); err != nil {
			return true, err
		}
	}
	f.Format = "singbox"
	f.Singbox = o
	return true, nil
}

func parseClashBody(f *Fragment, s Snippet, body string) (bool, error) {
	var o Object
	if err := yaml.Unmarshal([]byte(body), &o); err != nil || o == nil || o["proxies"] == nil {
		return false, nil
	}
	if arr(o["proxies"]) == nil {
		return true, fmt.Errorf("remote %s has an invalid proxies list", s.Name)
	}
	outbounds, warnings := parseClash(s.Name, o)
	f.Format = "clash"
	f.Clash = o
	f.Singbox = Object{"outbounds": outbounds}
	f.Warnings = warnings
	return true, nil
}

func reserved(s string) bool { return s == "PROXY" || s == "direct" || s == "block" }

func qualified(tag, name string, multi bool) string {
	v := tag
	if multi {
		v = name + ":" + v
	}
	if reserved(tag) {
		v = "source:" + v
	}
	return v
}

func target(tag, name string, multi bool) string {
	if strings.EqualFold(tag, "DIRECT") {
		return "direct"
	}
	if tag == "REJECT" || tag == "REJECT-DROP" {
		return "block"
	}
	return qualified(tag, name, multi)
}

// rewrite prefixes outbound references and maps Clash's DIRECT/REJECT targets.
func rewrite(v any, name string, multi bool) {
	switch x := v.(type) {
	case map[string]any:
		for k, v := range x {
			if k == "outbounds" || k == "outbound" || k == "detour" {
				switch y := v.(type) {
				case string:
					x[k] = target(y, name, multi)
				case []any:
					for i, t := range y {
						if s, ok := t.(string); ok {
							y[i] = target(s, name, multi)
						}
					}
				}
			}
			rewrite(v, name, multi)
		}
	case []any:
		for _, v := range x {
			rewrite(v, name, multi)
		}
	}
}

func normalizeTag(o Object, name string) error {
	tag, ok := o["tag"].(string)
	if !ok {
		tag, ok = o["name"].(string)
	}
	if !ok || tag == "" {
		return fmt.Errorf("outbound in remote %s is missing a name", name)
	}
	delete(o, "name")
	o["tag"] = tag
	return nil
}

// renameOutbounds prefixes every outbound tag for multi-remote profiles.
func renameOutbounds(f Object, name string) {
	for _, v := range arr(f["outbounds"]) {
		o := obj(v)
		if t := str(o["tag"]); t != "" {
			o["tag"] = qualified(t, name, true)
		}
	}
}

func merge(dst, src Object) {
	for k, v := range src {
		if a, b := obj(dst[k]), obj(v); a != nil && b != nil {
			merge(a, b)
		} else if a, b := arr(dst[k]), arr(v); a != nil && b != nil {
			dst[k] = append(a, b...)
		} else {
			dst[k] = v
		}
	}
}
