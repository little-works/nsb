package app

import (
	"encoding/json"
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/tidwall/jsonc"
)

// Section order used for the root of a sing-box document; other keys follow
// alphabetically.
var jsonSectionOrder = []string{"log", "dns", "ntp", "inbounds", "endpoints", "outbounds", "route", "services", "experimental"}

type jsonNavState struct {
	target *ui.Signal[string]
	source string
	root   any
	path   []any
	err    string
	last   string
	ed     editor.State
	rev    *ui.Signal[int]
	errSig *ui.Signal[string]
}

type jsonNode struct {
	label string
	path  []any
}

// jsonTree renders a JSON document as a key list on the left and the selected
// node on the right. Editing a node writes the formatted document back.
func (a *App) jsonTree(key string, target *ui.Signal[string], editable bool, height int) ui.Element {
	if a.jsonNavs == nil {
		a.jsonNavs = map[string]*jsonNavState{}
	}
	st := a.jsonNavs[key]
	if st == nil || st.target != target {
		st = &jsonNavState{target: target}
		st.ed = editor.State{SoftWrap: true, TabSize: 2, NoScrollPastEnd: true, Label: "json"}
		st.ed.Buffer = editor.NewBuffer("")
		st.ed.Buffer.SetLanguage(editor.LanguageFor("source.json"))
		st.loadPlain(target.Peek())
		st.ed.ReadOnly = !editable
		st.rev = ui.NewSignal(0)
		st.errSig = ui.NewSignal(st.err)
		a.jsonNavs[key] = st
	} else if st.ed.ReadOnly != !editable {
		st.ed.ReadOnly = !editable
		st.ed.Refresh()
	}

	selectPath := func(path []any) {
		st.path = path
		st.err = ""
		st.last = prettyJSON(valueAt(st.root, path))
		st.ed.Buffer.Reset(st.last)
		st.errSig.Set("")
		st.rev.Set(st.rev.Peek() + 1)
	}

	rowStyle := []s.Attr{s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8)}
	if height > 0 {
		rowStyle = append(rowStyle, s.Height(float32(height)))
	} else {
		rowStyle = append(rowStyle, s.Height(s.Fill))
	}
	row := ui.Row().Style(rowStyle...)
	row.Children(func() {
		ui.Column().Style(s.Width(200), s.Height(s.Fill), s.Background(s.Palette.Background), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 1, 0, 0)).Children(func() {
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Label("JSON keys").Children(func() {
				ui.Dynamic(func() {
					st.rev.Get()
					ui.Column().Style(s.Width(s.Fill), s.Padding(6), s.Gap(2)).Children(func() {
						if len(st.path) > 0 {
							navItem(a.t("Root", "根"), false, func() { selectPath(nil) })
						}
						for _, n := range st.nodes() {
							n := n
							selected := samePath(n.path, st.path)
							navItem(n.label, selected, func() { selectPath(n.path) })
						}
					})
				})
			})
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
			ui.Dynamic(func() {
				st.rev.Get()
				ui.Row().Style(s.Width(s.Fill), s.Height(34), s.Padding(4, 10), s.Gap(2), s.Align(s.Center), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
					crumb(a.t("Root", "根"), func() { selectPath(nil) })
					for i := range st.path {
						shown := st.path[:i+1]
						label := st.labelFor(shown)
						prefix := append([]any{}, shown...)
						ui.Text("/").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						crumb(label, func() { selectPath(prefix) })
					}
				})
			})
			// The strip stays mounted so a parse error never shifts or remounts the editor.
			ui.Row().Style(s.Width(s.Fill), s.Height(22), s.Padding(0, 10), s.Align(s.Center)).Children(func() {
				ui.Text(st.errSig).Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.SingleLine(true))
			})
			editor.View(&st.ed).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
	})
	ui.Watch(func() uint64 { return st.ed.Version() }, func(_, _ uint64) {
		if !editable {
			st.last = st.ed.Buffer.String()
			return
		}
		value := st.ed.Buffer.String()
		if value == st.last {
			return
		}
		st.last = value
		var v any
		if err := json.Unmarshal(jsonc.ToJSON([]byte(value)), &v); err != nil {
			st.err = err.Error()
		} else {
			st.err = ""
			if st.root == nil || len(st.path) == 0 {
				st.root = v
			} else {
				st.root = setAt(st.root, st.path, v)
			}
			if b, err := json.MarshalIndent(st.root, "", "  "); err == nil {
				st.source = string(b)
				target.Set(st.source)
			}
		}
		st.errSig.Set(st.err)
		st.rev.Set(st.rev.Peek() + 1)
	})
	ui.Watch(func() string { return target.Get() }, func(v, _ string) {
		if v == st.source {
			return
		}
		st.source = v
		st.path = nil
		st.err = ""
		st.last = v
		st.ed.Buffer.Reset(v)
		var parsed any
		if err := json.Unmarshal(jsonc.ToJSON([]byte(v)), &parsed); err != nil {
			st.root = nil
			st.err = err.Error()
		} else {
			st.root = parsed
		}
		st.errSig.Set(st.err)
		st.rev.Set(st.rev.Peek() + 1)
	})
	return row
}

func (s *jsonNavState) loadPlain(text string) {
	s.source = text
	s.path = nil
	s.err = ""
	s.last = text
	s.ed.Buffer.Reset(text)
	var v any
	if err := json.Unmarshal(jsonc.ToJSON([]byte(text)), &v); err != nil {
		s.root = nil
		s.err = err.Error()
		return
	}
	s.root = v
}

func (s *jsonNavState) nodes() []jsonNode {
	v := valueAt(s.root, s.path)
	out := []jsonNode{}
	switch x := v.(type) {
	case map[string]any:
		for _, k := range orderedKeys(x, len(s.path) == 0) {
			out = append(out, jsonNode{label: k, path: appendPath(s.path, k)})
		}
	case []any:
		for i := range x {
			out = append(out, jsonNode{label: s.labelFor(appendPath(s.path, i)), path: appendPath(s.path, i)})
		}
	}
	return out
}

func (s *jsonNavState) labelFor(path []any) string {
	if len(path) == 0 {
		return ""
	}
	if key, ok := path[len(path)-1].(string); ok {
		return key
	}
	index, _ := path[len(path)-1].(int)
	label := fmt.Sprintf("[%d]", index)
	if o, ok := valueAt(s.root, path).(map[string]any); ok {
		for _, key := range []string{"tag", "outbound", "name", "type"} {
			if v, ok := o[key].(string); ok && v != "" {
				return label + " " + v
			}
		}
	}
	return label
}

func orderedKeys(o map[string]any, root bool) []string {
	out := []string{}
	seen := map[string]bool{}
	if root {
		for _, k := range jsonSectionOrder {
			if _, ok := o[k]; ok {
				out = append(out, k)
				seen[k] = true
			}
		}
	}
	for _, k := range sortedKeys(o) {
		if !seen[k] {
			out = append(out, k)
		}
	}
	return out
}

func valueAt(v any, path []any) any {
	for _, seg := range path {
		switch s := seg.(type) {
		case string:
			o, ok := v.(map[string]any)
			if !ok {
				return nil
			}
			v = o[s]
		case int:
			list, ok := v.([]any)
			if !ok || s < 0 || s >= len(list) {
				return nil
			}
			v = list[s]
		}
	}
	return v
}

func setAt(v any, path []any, next any) any {
	if len(path) == 0 {
		return next
	}
	switch s := path[0].(type) {
	case string:
		if o, ok := v.(map[string]any); ok {
			o[s] = setAt(o[s], path[1:], next)
		}
	case int:
		if list, ok := v.([]any); ok && s >= 0 && s < len(list) {
			list[s] = setAt(list[s], path[1:], next)
		}
	}
	return v
}

func appendPath(path []any, seg any) []any {
	out := make([]any, len(path)+1)
	copy(out, path)
	out[len(path)] = seg
	return out
}

func samePath(a, b []any) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func navItem(label string, selected bool, onClick func()) {
	base := []s.Attr{s.Width(s.Fill), s.Height(30), s.Radius(6), s.Padding(4, 8), s.Hover(s.Background(s.Palette.SurfaceHover))}
	if selected {
		base = append(base, s.Background(s.Palette.SurfacePressed))
	}
	b := ui.ButtonBase().Style(base...).Label(label).Tooltip(label)
	b.Children(func() {
		color := s.Palette.Text
		if selected {
			color = s.Palette.Accent
		}
		ui.Text(label).Style(s.FontSize(13), s.SingleLine(true), s.TextColor(color), s.Width(s.Fill), s.TextAlign(s.Start))
	})
	b.OnClick(onClick)
}

func crumb(label string, onClick func()) {
	ui.ButtonBase().Style(s.Height(24), s.Radius(4), s.Padding(2, 4)).Label(label).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.Accent), s.SingleLine(true))
	}).OnClick(onClick)
}

// prettyJSON formats any JSON value for the node editor.
func prettyJSON(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return ""
	}
	return string(b)
}
