package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	assets "nsb/gui"
)

var logo, _ = ui.DecodeBitmap(assets.Icon)

func svg(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + path + `</svg>`))
}

var icons = map[string]*ui.SVG{
	"overview":    svg(`<rect x="3" y="3" width="18" height="18" rx="4"/><path d="M7 16v-4m5 4V7m5 9v-6"/>`),
	"proxies":     svg(`<circle cx="6" cy="17" r="3"/><circle cx="18" cy="7" r="3"/><path d="M6 14V7a3 3 0 0 1 3-3h2m7 6v7a3 3 0 0 1-3 3h-2M9 17l6-10"/>`),
	"profiles":    svg(`<rect x="4" y="3" width="16" height="18" rx="3"/><path d="M8 8h8m-8 4h5m-5 4h3"/><circle cx="16" cy="16" r="1"/>`),
	"snippets":    svg(`<rect x="4" y="4" width="16" height="16" rx="3"/><path d="M4 10h16m-10 0v10M8 7h.01m3 0h.01"/>`),
	"logs":        svg(`<rect x="3" y="4" width="18" height="16" rx="3"/><path d="m7 9 3 3-3 3m6 0h4"/>`),
	"connections": svg(`<rect x="3" y="9" width="5" height="6" rx="1.5"/><rect x="16" y="3" width="5" height="6" rx="1.5"/><rect x="16" y="15" width="5" height="6" rx="1.5"/><path d="M8 12h4m4-6h-4v12h4"/>`),
	"settings":    svg(`<path d="M4 7h4m4 0h8M4 17h8m4 0h4"/><circle cx="10" cy="7" r="2"/><circle cx="14" cy="17" r="2"/>`),
	"refresh":     svg(`<path d="M20 4v5h-5M4 20v-5h5m-4.2-6a7.5 7.5 0 0 1 12.4-3L20 9M4 15l2.8 3A7.5 7.5 0 0 0 19.2 15"/>`),
	"appearance":  svg(`<rect x="3" y="4" width="18" height="13" rx="3"/><path d="M9 21h6m-3-4v4M12 4v13"/>`),
	"kernel":      svg(`<rect x="6" y="6" width="12" height="12" rx="3"/><rect x="10" y="10" width="4" height="4" rx="1"/><path d="M9 3v3m6-3v3M9 18v3m6-3v3M3 9h3m-3 6h3m12-6h3m-3 6h3"/>`),
	"archive":     svg(`<rect x="3" y="4" width="18" height="5" rx="1.5"/><path d="M5 9v10a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V9m-9 4h4"/>`),
	"check":       svg(`<path d="m5 12 4 4L19 6"/>`),
	"speed":       svg(`<path d="M4 18a9 9 0 1 1 16 0M12 13l5-6M5 13h1m12 0h1M8 6l1 1"/><circle cx="12" cy="13" r="2"/>`),
	"locate":      svg(`<circle cx="12" cy="12" r="7"/><circle cx="12" cy="12" r="2"/><path d="M12 2v3m0 14v3M2 12h3m14 0h3"/>`),
	"stop":        svg(`<rect x="6" y="6" width="12" height="12" rx="2"/>`),
	"edit":        svg(`<path d="m15 4 5 5M4 20l5-1L20 8a2.1 2.1 0 0 0-5-5L4 14Z"/>`),
	"code":        svg(`<path d="m8 6-6 6 6 6m8-12 6 6-6 6m-3-15-2 18"/>`),
	"delete":      svg(`<path d="M3 6h18M9 6V3h6v3M5 6l1 14h12l1-14M10 10v6m4-6v6"/>`),
}

func appTheme(base *ui.Theme, locale string) *ui.Theme {
	t := *base
	t.Radius = 6
	t.FontSize = 14
	t.Spacing = 4
	t.Font = "Segoe UI"
	if strings.HasPrefix(locale, "zh") {
		t.Font = "Microsoft YaHei UI"
	}
	if t.Dark {
		t.Background = s.Hex("#152129")
		t.Surface = s.Hex("#1D2D36")
		t.SurfaceHover = s.Hex("#283F49")
		t.SurfacePressed = s.Hex("#304E57")
		t.Border = s.Hex("#3B515D")
		t.Text = s.Hex("#E5EDF0")
		t.TextMuted = s.Hex("#AEC0CA")
		t.Accent = s.Hex("#65D4CF")
		t.AccentHover = s.Hex("#8AE3DE")
		t.AccentPressed = s.Hex("#4BBDB8")
		t.AccentText = s.Hex("#102C32")
		t.Success = s.Hex("#7AD6AC")
		t.Warning = s.Hex("#EDBD72")
		t.Danger = s.Hex("#FF9AA5")
	} else {
		t.Background = s.Hex("#F5F7F8")
		t.Surface = s.Hex("#FFFFFF")
		t.SurfaceHover = s.Hex("#EAF3F3")
		t.SurfacePressed = s.Hex("#DCECEC")
		t.Border = s.Hex("#D5DFE3")
		t.Text = s.Hex("#223442")
		t.TextMuted = s.Hex("#566977")
		t.Accent = s.Hex("#007F86")
		t.AccentHover = s.Hex("#006D74")
		t.AccentPressed = s.Hex("#005C63")
		t.AccentText = s.Hex("#FFFFFF")
		t.Success = s.Hex("#237A57")
		t.Warning = s.Hex("#936018")
		t.Danger = s.Hex("#BC3549")
	}
	t.Focus = t.Accent
	t.Selection = t.Accent.Alpha(.24)
	return &t
}

func setAppTheme() {
	c := ui.Current()
	locale := c.Locale()
	c.SetThemes(appTheme(ui.LightTheme(), locale), appTheme(ui.DarkTheme(), locale))
}

func panel() ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(16), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10))
}
func pageContent() ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1320), s.AlignSelf(s.Center), s.Padding(0, 28, 28, 28))
}
func pageToolbar() ui.Element {
	return ui.Row().Style(s.Width(s.Fill), s.MaxWidth(1320), s.AlignSelf(s.Center), s.Padding(0, 28), s.Gap(12), s.Align(s.Center))
}
func pageScroll() ui.Element {
	return ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Label("Page content")
}
func muted[V ui.StringValue](v V) ui.Element {
	return ui.Text(v).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
}
func iconButton(icon *ui.SVG, label string) ui.Element {
	return ui.Button("").Label(label).Style(s.Gap(7)).Children(func() {
		ui.Icon(icon).Style(s.Width(16), s.Height(16))
		if label != "" {
			ui.Text(label)
		}
	})
}

func busyIcon() ui.Element {
	return ui.ButtonBase().Style(s.Width(36), s.Height(36), s.Radius(6)).Disabled(true).Children(func() {
		ui.Spinner().Style(s.Width(16), s.Height(16))
	})
}

func textIconButton(icon *ui.SVG, label string) ui.Element {
	b := ui.ButtonBase().Style(s.Width(36), s.Height(36), s.Radius(6), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed))).Label(label).Tooltip(label)
	return b.Children(func() { ui.Icon(icon).Style(s.Width(18), s.Height(18)) })
}

// deleteButton marks a destructive row action with the danger color.
func deleteButton(label string) ui.Element {
	b := ui.ButtonBase().Style(s.Width(36), s.Height(36), s.Radius(6), s.TextColor(s.Palette.Danger), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed))).Label(label).Tooltip(label)
	return b.Children(func() { ui.Icon(icons["delete"]).Style(s.Width(18), s.Height(18)) })
}

func section(icon *ui.SVG, title string) {
	ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Icon(icon).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.TextMuted))
		ui.Text(title).Style(s.FontSize(16), s.FontWeight(600))
	})
}
func emptyState(icon *ui.SVG, title, description string) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(36), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Icon(icon).Style(s.Width(32), s.Height(32), s.TextColor(s.Palette.TextMuted))
		ui.Text(title).Style(s.FontSize(16), s.FontWeight(600))
		muted(description).Style(s.Wrap(true), s.TextAlign(s.Center))
	})
}
func bytesLabel(v any) string {
	n, _ := v.(float64)
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", n/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", n/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", n/(1<<10))
	default:
		return fmt.Sprintf("%.0f B", n)
	}
}

type codeState struct {
	target   *ui.Signal[string]
	source   string
	readOnly bool
	editor   editor.State
}

func (a *App) codeEditor(key string, value *ui.Signal[string], language string) ui.Element {
	return a.codeEditorWith(key, value, language, false)
}

func (a *App) codeEditorWith(key string, value *ui.Signal[string], language string, readOnly bool) ui.Element {
	if a.code == nil {
		a.code = map[string]*codeState{}
	}
	initial := value.Peek()
	st := a.code[key]
	if st == nil || st.target != value || st.readOnly != readOnly {
		st = &codeState{target: value, source: initial, readOnly: readOnly, editor: editor.State{Buffer: editor.NewBuffer(initial), SoftWrap: true, TabSize: 2, NoScrollPastEnd: true, Label: language, ReadOnly: readOnly}}
		st.editor.Buffer.SetLanguage(editor.LanguageFor("source." + language))
		a.code[key] = st
	} else if initial != st.source {
		st.source = initial
		st.editor.Buffer.Reset(initial)
		st.editor.Refresh()
	}
	e := editor.View(&st.editor).Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8))
	ui.Watch(func() uint64 { return st.editor.Version() }, func(_, _ uint64) {
		current := st.editor.Buffer.String()
		if current != st.source {
			st.source = current
			value.Set(current)
		}
	})
	ui.Watch(func() string { return value.Get() }, func(v, _ string) {
		if v != st.source {
			st.source = v
			st.editor.Buffer.Reset(v)
			st.editor.Refresh()
		}
	})
	return e
}
