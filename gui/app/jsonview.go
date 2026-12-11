package app

import (
	"encoding/json"
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/tidwall/jsonc"
)

// Section order used for the root of a sing-box document; other keys follow
// alphabetically.
var jsonSectionOrder = []string{"log", "dns", "ntp", "inbounds", "endpoints", "outbounds", "route", "services", "experimental"}

type jsonNavState struct {
	target *string
	source string
	root   any
	path   []any
	err    string
	last   string
	ed     editor.State
}

type jsonNode struct {
	label string
	path  []any
}

// jsonTree renders a JSON document as a key list on the left and the selected
// node on the right. Editing a node writes the formatted document back.
func (a *App) jsonTree(c *ui.Context, key string, target *string, editable bool, height int) ui.Element {
	if a.jsonNavs == nil {
		a.jsonNavs = map[string]*jsonNavState{}
	}
	st := a.jsonNavs[key]
	if st == nil || st.target != target {
		st = &jsonNavState{target: target}
		st.ed = editor.State{SoftWrap: true, TabSize: 2, NoScrollPastEnd: true, Label: "json"}
		st.ed.Buffer = editor.NewBuffer("")
		st.ed.Buffer.SetLanguage(editor.LanguageFor("source.json"))
		a.jsonNavs[key] = st
		st.load(*target)
	} else if *target != st.source {
		st.load(*target)
	}
	st.ed.ReadOnly = !editable

	selectPath := func(path []any) {
		st.path = path
		st.err = ""
		st.last = prettyJSON(valueAt(st.root, path))
		st.ed.Buffer.Reset(st.last)
	}

	row := ui.Row(c).FillWidth().Border(1, c.Theme().Border).Radius(8)
	if height > 0 {
		row.Height(float32(height))
	} else {
		row.Fill()
	}
	row.Children(func() {
		ui.Column(c).Width(200).FillHeight().Background(c.Theme().Background).BorderWidth(0, 1, 0, 0).BorderColor(c.Theme().Border).Children(func() {
			ui.Scroll(c).FillWidth().Grow(1).MinHeight(0).Label("JSON keys").Children(func() {
				ui.Column(c).FillWidth().Padding(6).Gap(2).Children(func() {
					if len(st.path) > 0 {
						navItem(c, a.t("Root", "根"), len(st.path) == 0, func() { selectPath(nil) })
					}
					for _, n := range st.nodes() {
						n := n
						selected := samePath(n.path, st.path)
						navItem(c, n.label, selected, func() { selectPath(n.path) })
					}
				})
			})
		})
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
			ui.Row(c).FillWidth().Height(34).Padding(4, 10).Gap(2).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(c.Theme().Border).Children(func() {
				crumb(c, a.t("Root", "根"), func() { selectPath(nil) })
				for i := range st.path {
					shown := st.path[:i+1]
					label := st.labelFor(shown)
					prefix := append([]any{}, shown...)
					ui.Text(c, "/").FontSize(12).TextColor(c.Theme().TextMuted)
					crumb(c, label, func() { selectPath(prefix) })
				}
			})
			// The strip stays mounted so a parse error never shifts or remounts the editor.
			ui.Row(c).FillWidth().Height(22).Padding(0, 10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, st.err).FontSize(12).TextColor(c.Theme().Danger).SingleLine()
			})
			editor.View(c, &st.ed).Fill()
		})
	})
	if editable {
		value := st.ed.Buffer.String()
		if value != st.last {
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
					*target = st.source
				}
			}
		}
	} else {
		st.last = st.ed.Buffer.String()
	}
	return row
}

func (s *jsonNavState) load(text string) {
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

func navItem(c *ui.Context, label string, selected bool, onClick func()) {
	b := ui.ButtonBase(c).FillWidth().Height(30).Radius(6).Padding(4, 8).Label(label).Tooltip(label)
	if selected {
		b.Background(c.Theme().SurfacePressed)
	} else if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.Children(func() {
		color := c.Theme().Text
		if selected {
			color = c.Theme().Accent
		}
		ui.Text(c, label).FontSize(13).SingleLine().TextColor(color).FillWidth().TextAlign(ui.Start)
	})
	b.OnClick(onClick)
}

func crumb(c *ui.Context, label string, onClick func()) {
	ui.ButtonBase(c).Height(24).Radius(4).Padding(2, 4).Label(label).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(c.Theme().Accent).SingleLine()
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
