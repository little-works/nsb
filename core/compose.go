package core

import (
	"context"
	"encoding/json"
	"fmt"
)

// Compose merges fragments in profile order. Objects deep merge, arrays append,
// and tagged lists keep the last entry with a tag.
func Compose(fragments []Fragment) (Object, []string, error) {
	config := Object{}
	warnings := []string{}
	remotes := 0
	for _, f := range fragments {
		if f.Source == SourceRemote {
			remotes++
		}
	}
	// Tags are namespaced only when several remote snippets can collide.
	multi := remotes > 1
	members := []any{}
	grouped := []any{}
	for _, f := range fragments {
		frag := Clone(f.Singbox)
		// Remote snippets are namespaced; local snippets are written in final
		// configuration terms and keep their tags.
		if f.Source == SourceRemote {
			rewrite(frag, f.Name, multi)
			if multi {
				renameOutbounds(frag, f.Name)
				if route := obj(frag["route"]); route != nil {
					if v := str(route["final"]); v != "" {
						route["final"] = target(v, f.Name, true)
					}
				}
			}
		}
		warnings = append(warnings, finalWarnings(config, frag, f.Name)...)
		merge(config, frag)
		names := []any{}
		for _, v := range arr(frag["outbounds"]) {
			o := obj(v)
			if t := str(o["tag"]); t != "" && t != "PROXY" && o["type"] != "direct" && o["type"] != "block" {
				names = append(names, t)
			}
		}
		if multi && f.Source == SourceRemote {
			grouped = append(grouped, Object{"type": "selector", "tag": f.Name, "outbounds": names})
			if len(names) == 0 {
				warnings = append(warnings, fmt.Sprintf("snippet %q has no usable outbounds", f.Name))
			}
			members = append(members, f.Name)
			continue
		}
		members = append(members, names...)
	}
	out := arr(config["outbounds"])
	if multi {
		for _, v := range grouped {
			tag := str(obj(v)["tag"])
			if reserved(tag) {
				return nil, warnings, fmt.Errorf("snippet name %q conflicts with a reserved tag", tag)
			}
			for _, x := range out {
				if str(obj(x)["tag"]) == tag {
					return nil, warnings, fmt.Errorf("snippet name %q conflicts with an outbound tag", tag)
				}
			}
			out = append(out, v)
		}
		config["outbounds"] = out
	} else if len(members) == 0 {
		members = append(members, "direct")
	}
	filled, err := fillProxy(config, members, multi)
	if err != nil {
		return nil, warnings, err
	}
	if !filled {
		config["outbounds"] = append(arr(config["outbounds"]), Object{"type": "selector", "tag": "PROXY", "outbounds": members})
	}
	dedupe(config)
	return config, warnings, nil
}

func finalWarnings(dst, src Object, name string) []string {
	var out []string
	for _, path := range [][2]string{{"route", "final"}, {"dns", "final"}} {
		v := str(obj(src[path[0]])[path[1]])
		if v == "" {
			continue
		}
		if old := str(obj(dst[path[0]])[path[1]]); old != "" && old != v {
			out = append(out, fmt.Sprintf("%s.final from snippet %q overrides %q", path[0], name, old))
		}
	}
	return out
}

// fillProxy points the template PROXY selector at the composed members.
func fillProxy(config Object, members []any, multi bool) (bool, error) {
	for _, v := range arr(config["outbounds"]) {
		p := obj(v)
		if p["tag"] != "PROXY" {
			continue
		}
		old, ok := p["outbounds"].([]any)
		if !ok {
			return true, fmt.Errorf("PROXY must contain an outbounds array")
		}
		if multi {
			p["outbounds"] = members
			valid := false
			for _, m := range members {
				if m == p["default"] {
					valid = true
				}
			}
			if !valid {
				delete(p, "default")
			}
		} else {
			for _, m := range members {
				exists := false
				for _, x := range old {
					if x == m {
						exists = true
					}
				}
				if !exists {
					old = append(old, m)
				}
			}
			p["outbounds"] = old
		}
		return true, nil
	}
	return false, nil
}

func dedupe(config Object) {
	config["outbounds"] = dedupeTags(arr(config["outbounds"]))
	if route := obj(config["route"]); route != nil {
		if v, ok := route["rule_set"]; ok {
			route["rule_set"] = dedupeTags(arr(v))
		}
	}
	if dns := obj(config["dns"]); dns != nil {
		if v, ok := dns["servers"]; ok {
			dns["servers"] = dedupeTags(arr(v))
		}
	}
	if v, ok := config["inbounds"]; ok {
		config["inbounds"] = dedupeTags(arr(v))
	}
}

// dedupeTags keeps the last entry for each tag, like the compose order itself.
func dedupeTags(items []any) []any {
	seen := map[string]bool{}
	out := []any{}
	for i := len(items) - 1; i >= 0; i-- {
		key := "value:" + Pretty(items[i])
		if o := obj(items[i]); o != nil {
			if t := str(o["tag"]); t != "" {
				key = "tag:" + t
			}
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, items[i])
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// snippetInputs exposes each fragment keyed by its snippet key.
func snippetInputs(fragments []Fragment) Object {
	out := Object{}
	for _, f := range fragments {
		out[f.Key] = Object{"name": f.Name, "source": f.Source, "singbox": f.Singbox}
	}
	return out
}

// BuildConfig composes fragments and runs the profile hook on the result.
func BuildConfig(ctx context.Context, fragments []Fragment, hook string) (string, []string, error) {
	config, warnings, err := Compose(fragments)
	if err != nil {
		return "", warnings, err
	}
	result, err := RunHook(ctx, hook, "onGenerate", Object{"singbox": config, "snippets": snippetInputs(fragments)})
	if err != nil {
		return "", warnings, err
	}
	b, err := json.MarshalIndent(result, "", "  ")
	return string(b), warnings, err
}
