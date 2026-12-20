package app

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"nsb/core"
	"nsb/gui/desktop"
)

func testApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	m, e := desktop.Open(filepath.Join(dir, "config"), filepath.Join(dir, "data"))
	if e != nil {
		t.Fatal(e)
	}
	a := New(m)
	t.Cleanup(a.cancel)
	return a
}
func click(t *testing.T, view *ui.Tester, label string) {
	t.Helper()
	if e := view.Click(label); e != nil {
		t.Fatal(e)
	}
	view.Frame()
}
func TestNativeNavigationAndEditorLifetime(t *testing.T) {
	a := testApp(t)
	view := ui.NewTester(a.View, 1180, 820)
	view.Frame()
	for _, label := range []string{"方案", "片段", "日志", "连接", "设置", "代理", "方案"} {
		click(t, view, label)
		view.Frame()
	}
	click(t, view, "新建方案")
	if a.editor.Peek() == nil {
		t.Fatal("profile editor did not open")
	}
	view.Frame()
	view.Frame()
	if !view.HasText("规则按顺序优先匹配") {
		t.Fatal("snippet list hint missing")
	}
	click(t, view, "取消")
	view.Frame()
	click(t, view, "新建方案")
	view.Frame()
	if a.editor.Peek() == nil {
		t.Fatal("editor did not return")
	}
	click(t, view, "取消")
	click(t, view, "片段")
	click(t, view, "新建片段")
	view.Frame()
	click(t, view, "取消")
	view.Frame()
	click(t, view, "日志")
	view.Frame()
	click(t, view, "代理")
	view.Frame()
}
func TestProfileTypingPersistsAcrossFrames(t *testing.T) {
	a := testApp(t)
	a.page.Set("profiles")
	a.editor.Set(newProfileEditor(core.Profile{ID: "p", Name: "before", Snippets: []string{"s"}}, core.DefaultConfig()))
	view := ui.NewTester(a.View, 1180, 820)
	view.Frame()
	box, ok := view.Find("名称")
	if !ok {
		t.Fatal("name label missing")
	}
	// The label is followed by its input in the vertical form.
	view.ClickAt(ui.Point{X: box.X + 80, Y: box.Y + box.H + 20})
	view.Key(ui.Ctrl, ui.KeyA)
	view.Type("after")
	view.Frame()
	view.Frame()
	if got := a.editor.Peek().Name.Peek(); got != "after" {
		t.Fatalf("typed name lost: %q", got)
	}
	click(t, view, "取消")
	view.Frame()
	a.editor.Set(newProfileEditor(core.Profile{ID: "p", Name: "return", Snippets: []string{"s"}}, core.DefaultConfig()))
	view.Frame()
	if got := a.editor.Peek().Name.Peek(); got != "return" {
		t.Fatal("editor did not rebuild")
	}
}
func TestCompactProfileForm(t *testing.T) {
	a := testApp(t)
	a.page.Set("profiles")
	a.snapshot.Config.Snippets = []core.Snippet{
		{ID: "s1", Name: "Base", Source: core.SourceLocal, Content: "{}"},
		{ID: "s2", Name: "Extra", Source: core.SourceLocal, Content: "{}"},
	}
	a.snapshot.Config.Profiles = []core.Profile{{ID: "p", Name: "Profile", Snippets: []string{"s1"}}}
	a.publish()
	a.editor.Set(newProfileEditor(a.snapshot.Config.Profiles[0], a.snapshot.Config))
	for _, language := range []string{"zh-CN", "en-US"} {
		a.setLanguage(language)
		view := ui.NewTester(a.profileEditorView, 960-232, 650)
		view.SetLocale(language)
		for _, width := range []int{960, 1180, 1920} {
			view.Resize(float32(width-232), 650)
			view.Frame()
			view.Frame()
			left, leftOK := view.Find(a.t("Update interval (hours)", "更新间隔（小时）"))
			right, rightOK := view.Find("Cron")
			if !leftOK || !rightOK || math.Abs(float64(left.Y-right.Y)) > 1 || left.X+left.W >= right.X {
				t.Fatalf("%s width=%v fields not side by side: %+v, %+v", language, width, left, right)
			}
		}
		if !view.HasText("Base") || !view.HasText(a.t("Add snippet", "添加片段")) {
			t.Fatalf("snippet list or add control missing: %v", view.Texts())
		}
	}
	e := a.editor.Peek()
	e.Snippets.Set(append(e.Snippets.Peek(), "s2"))
	p, err := e.value(a.snapshot.Config)
	if err != nil || len(p.Snippets) != 2 || p.Snippets[1] != "s2" {
		t.Fatalf("%v %v", p.Snippets, err)
	}
	e.Snippets.Set(nil)
	if _, e := e.value(a.snapshot.Config); e == nil {
		t.Fatal("empty snippet list accepted")
	}
}

func TestAllNativePagesRender(t *testing.T) {
	a := testApp(t)
	a.setLanguage("zh-CN")
	snap := desktop.Snapshot{}
	snap.Running = true
	snap.Uptime = 2*time.Hour + 36*time.Minute
	snap.UploadRate = 12400
	snap.DownloadRate = 328000
	snap.Version = "sing-box version 1.12.0"
	nodes := []any{"日本 · 东京 01", "日本 · 东京 02", "新加坡 · 狮城 01", "美国 · 洛杉矶 01", "德国 · 法兰克福 01", "香港 · 专线 01"}
	proxies := core.Object{"GLOBAL": core.Object{"type": "Fallback", "now": nodes[0], "all": nodes}, "PROXY": core.Object{"type": "Selector", "now": "主方案", "all": []any{"主方案", "备用方案"}}, "主方案": core.Object{"type": "Selector", "now": nodes[0], "all": nodes}, "备用方案": core.Object{"type": "Selector", "now": nodes[3], "all": nodes[3:]}}
	for _, n := range nodes {
		proxies[n.(string)] = core.Object{"type": "Shadowsocks"}
	}
	snap.Proxies = core.Object{"proxies": proxies}
	snap.ClashConfig = core.Object{"mode": "rule"}
	snap.Connections = core.Object{"connections": []any{core.Object{"id": "conn1", "metadata": core.Object{"host": "www.example.com", "destinationPort": "443", "network": "tcp", "process": "msedge.exe"}, "upload": 102400.0, "download": 12600000.0, "chains": []any{"日本 · 东京 01", "PROXY"}}}}
	snap.Logs = "2026-10-26  DEBUG  router: loading rules\n2026-10-26  INFO  sing-box started\n2026-10-26  WARN  outbound: connection timeout, retrying\n2026-10-26  ERROR  dns: query failed\n2026-10-26  INFO  outbound: connected to example.com:443"
	snap.Config.Snippets = []core.Snippet{
		{ID: "t", Name: "日常分流片段", Source: core.SourceLocal, Content: core.DefaultSnippet},
		{ID: "t2", Name: "轻量直连片段", Source: core.SourceLocal, Content: `{"outbounds":[]}`},
		{ID: "r1", Name: "主方案", Source: core.SourceRemote, URL: "https://example.test/a", UpdatedAt: 1793000000, LastUpdateError: hookPtr("download failed: timeout")},
		{ID: "r2", Name: "备用方案", Source: core.SourceRemote, URL: "https://example.test/b"},
	}
	snap.Config.Profiles = []core.Profile{{ID: "p", Name: "主力方案", Snippets: []string{"r1", "r2", "t"}, UpdatedAt: 1793000000}, {ID: "p2", Name: "备用方案", Snippets: []string{"t"}}}
	id := "p"
	snap.Config.CurrentProfileID = &id
	a.snapshot = snap
	a.publish()
	a.delays[nodes[0].(string)] = 42
	a.delays[nodes[2].(string)] = 68
	view := ui.NewTester(a.View, 1180, 820)
	view.SetLocale(a.language)
	for _, page := range []string{"overview", "proxies", "profiles", "snippets", "logs", "connections", "settings", "snippet-editor", "snippet-preview", "runtime", "profile-editor", "hook", "hook-log", "snippet-editor-remote", "snippet-preview-loading", "runtime-loading", "logs-empty"} {
		a.snippet.Set(nil)
		a.previewID.Set("")
		a.runtimeID.Set("")
		a.editor.Set(nil)
		a.hook.Set(nil)
		a.snippetBusy = map[string]bool{}
		a.profileBusy = map[string]bool{}
		a.previewLoading.Set(false)
		a.runtimeLoading.Set(false)
		a.page.Set("overview")
		switch page {
		case "snippet-editor":
			a.page.Set("snippets")
			a.snippet.Set(newSnippetEditor(a.snapshot.Config.Snippets[0]))
		case "snippet-preview":
			a.page.Set("snippets")
			a.previewID.Set("r1")
			a.previewRaw.Set(`{"proxies":[{"name":"a","type":"ss"}]}`)
			a.previewFragment.Set(`{"outbounds":[{"type":"shadowsocks","tag":"a"}]}`)
		case "logs-empty":
			a.page.Set("logs")
			a.snapshot.Logs = ""
			a.publish()
		case "snippets":
			a.page.Set("snippets")
			a.snippetBusy["r1"] = true
		case "profiles":
			a.page.Set("profiles")
			a.profileBusy["p"] = true
		case "snippet-preview-loading":
			a.page.Set("snippets")
			a.previewID.Set("r1")
			a.previewLoading.Set(true)
		case "runtime-loading":
			a.page.Set("profiles")
			a.runtimeID.Set("p")
			a.runtimeLoading.Set(true)
		case "snippet-editor-remote":
			a.page.Set("snippets")
			a.snippet.Set(newSnippetEditor(core.Snippet{ID: "r1", Name: "oursvip", Source: core.SourceRemote, URL: "https://example.test/sub",
				Headers: []core.Header{{Key: "User-Agent", Value: "clash"}, {Key: "Authorization", Value: "Bearer demo"}}}))
		case "hook":
			a.page.Set("profiles")
			wb := newHookWorkbench("profile", "p", "方案钩子", "onGenerate", ui.NewSignal(core.ProfileHookTemplate))
			wb.Input.Set(`{"singbox":{"outbounds":[{"type":"direct","tag":"direct"}]},"snippets":[{"name":"Base","source":"local"}]}`)
			wb.Output.Set(`{"outbounds":[{"type":"direct","tag":"direct"}]}`)
			wb.Ran, wb.Took = true, 3*time.Millisecond
			a.hook.Set(wb)
		case "hook-log":
			a.page.Set("profiles")
			wb := newHookWorkbench("profile", "p", "方案钩子", "onGenerate", ui.NewSignal(core.ProfileHookTemplate))
			wb.Input.Set(`{"singbox":{}}`)
			wb.View.Set(2)
			wb.Ran = true
			wb.Logs = []string{"snippets: Base, Nodes", "{", "  \"outbounds\": [", "    {", "      \"type\": \"direct\",", "      \"tag\": \"direct\"", "    }", "  ]", "}"}
			a.hook.Set(wb)
		case "runtime":
			a.page.Set("profiles")
			a.runtimeID.Set("p")
			a.runtimeText.Set(core.DefaultSnippet)
		case "profile-editor":
			a.page.Set("profiles")
			a.editor.Set(newProfileEditor(a.snapshot.Config.Profiles[0], a.snapshot.Config))
		default:
			a.page.Set(page)
		}
		a.bumpWork()
		view.Frame()
		view.Frame()
		for _, dark := range []bool{false, true} {
			view.Resize(1180, 820)
			view.SetDark(dark)
			view.Frame()
			if dir := os.Getenv("NSB_UI_PREVIEW_DIR"); dir != "" {
				if e := os.MkdirAll(dir, 0700); e != nil {
					t.Fatal(e)
				}
				name := page
				if dark {
					name += "-dark"
				}
				f, e := os.Create(filepath.Join(dir, name+".png"))
				if e != nil {
					t.Fatal(e)
				}
				e = png.Encode(f, view.Image())
				f.Close()
				if e != nil {
					t.Fatal(e)
				}
				view.Resize(960, 700)
				view.Frame()
				f, e = os.Create(filepath.Join(dir, name+"-narrow.png"))
				if e != nil {
					t.Fatal(e)
				}
				e = png.Encode(f, view.Image())
				f.Close()
				if e != nil {
					t.Fatal(e)
				}
				if page == "proxies" || page == "profiles" {
					view.Resize(1920, 1080)
					view.Frame()
					f, e = os.Create(filepath.Join(dir, name+"-wide.png"))
					if e != nil {
						t.Fatal(e)
					}
					e = png.Encode(f, view.Image())
					f.Close()
					if e != nil {
						t.Fatal(e)
					}
				}
			}
		}
	}
}

func TestCodeEditorSync(t *testing.T) {
	a := testApp(t)
	value := ui.NewSignal("{}")
	view := ui.NewTester(func() { a.codeEditor("code", value, "json").Style(s.Width(s.Fill), s.Height(s.Fill)) }, 600, 400)
	view.Frame()
	a.code["code"].editor.Buffer.Set(`{"test":true}`)
	view.Frame()
	view.Frame()
	if value.Peek() != `{"test":true}` {
		t.Fatalf("editor changes lost: %s", value.Peek())
	}
	value.Set(`{"external":true}`)
	view.Frame()
	view.Frame()
	if a.code["code"].editor.Buffer.String() != value.Peek() {
		t.Fatal("external update not shown")
	}
}

func TestNarrowConnectionActionVisible(t *testing.T) {
	a := testApp(t)
	a.page.Set("connections")
	a.snapshot.Running = true
	a.snapshot.Connections = core.Object{"connections": []any{core.Object{"id": "conn", "metadata": core.Object{"host": "example.com"}}}}
	a.publish()
	view := ui.NewTester(a.View, 960, 650)
	for _, language := range []string{"zh-CN", "en-US"} {
		a.setLanguage(language)
		view.SetLocale(language)
		view.Frame()
		view.Frame()
		bounds, ok := view.Find(a.t("Close", "关闭"))
		if !ok || bounds.X < 232 || bounds.X+bounds.W > 960-28 {
			t.Fatalf("%s connection action clipped: %+v, found=%v", language, bounds, ok)
		}
	}
}

func TestThemeTextContrast(t *testing.T) {
	luminance := func(color s.Color) float64 {
		linear := func(value uint8) float64 {
			v := float64(value) / 255
			if v <= .04045 {
				return v / 12.92
			}
			return math.Pow((v+.055)/1.055, 2.4)
		}
		return .2126*linear(color.R) + .7152*linear(color.G) + .0722*linear(color.B)
	}
	for _, dark := range []bool{false, true} {
		base := ui.LightTheme()
		if dark {
			base = ui.DarkTheme()
		}
		theme := appTheme(base, "zh-CN")
		for _, pair := range []struct {
			name       string
			text, base s.Color
		}{
			{"body", theme.Text, theme.Background},
			{"secondary", theme.TextMuted, theme.Surface},
			{"selected secondary", theme.TextMuted, theme.SurfacePressed},
			{"primary", theme.AccentText, theme.Accent},
			{"primary hover", theme.AccentText, theme.AccentHover},
			{"primary pressed", theme.AccentText, theme.AccentPressed},
			{"info", theme.Accent, theme.Surface},
			{"warning", theme.Warning, theme.Surface},
			{"error", theme.Danger, theme.Surface},
		} {
			lo, hi := luminance(pair.text), luminance(pair.base)
			contrast := (max(lo, hi) + .05) / (min(lo, hi) + .05)
			if contrast < 4.5 {
				t.Errorf("dark=%v %s contrast %.2f < 4.5", dark, pair.name, contrast)
			}
		}
	}
}

func TestProxyGroupsAndColumns(t *testing.T) {
	a := testApp(t)
	id := "p"
	a.snapshot.Config.CurrentProfileID = &id
	a.snapshot.Config.Snippets = []core.Snippet{{ID: "s2", Name: "second", Source: core.SourceLocal, Content: "{}"}, {ID: "s1", Name: "first", Source: core.SourceLocal, Content: "{}"}}
	a.snapshot.Config.Profiles = []core.Profile{{ID: id, Snippets: []string{"s2", "s1"}}}
	group := func() any { return core.Object{"all": []any{"node"}} }
	p := core.Object{"GLOBAL": group(), "PROXY": group(), "first": group(), "second": group()}
	got := strings.Join(a.proxyGroups(p), ",")
	if got != "PROXY,second,first,GLOBAL" {
		t.Fatal(got)
	}
	if got := a.proxyGroups(core.Object{"GLOBAL": group()}); len(got) != 1 || got[0] != "GLOBAL" {
		t.Fatal(got)
	}
	if !(proxyColumns(960) < proxyColumns(1180) && proxyColumns(1180) < proxyColumns(1920) && proxyColumns(1920) < proxyColumns(2560)) {
		t.Fatal("columns do not grow with window width")
	}
}
func TestLogFiltering(t *testing.T) {
	body := "2026-10-26 10:00:00 \x1b[32mINFO\x1b[0m connected\n2026-10-26 10:00:01 WARN timeout\n2026-10-26 10:00:02 ERROR failed\n2026-10-26 10:00:03 DEBUG routing"
	all := logSelection{true, true, true, true, true, true}
	lines := filterLogs(body, "", all)
	if len(lines) != 4 || lines[0].level != "DEBUG" || lines[3].level != "INFO" {
		t.Fatal(lines)
	}
	for _, line := range lines {
		if strings.Contains(line.text, "\x1b") {
			t.Fatal("ANSI escapes retained")
		}
	}
	selection := logSelection{}
	selection[3] = true
	selection[4] = true
	if got := filterLogs(body, "", selection); len(got) != 2 || got[0].level != "ERROR" || got[1].level != "WARN" {
		t.Fatal(got)
	}
	if got := filterLogs(body, "time", selection); len(got) != 1 || got[0].level != "WARN" {
		t.Fatal(got)
	}
	if got := filterLogs(body, "", logSelection{}); len(got) != 0 {
		t.Fatal("unchecked levels must not appear", got)
	}
}
func TestLongStatusKeepsPageUsable(t *testing.T) {
	a := testApp(t)
	a.page.Set("proxies")
	a.status.Set(strings.Repeat("kernel startup failed: long error output\n", 300))
	a.snapshot.Logs = "FATAL port already in use"
	a.publish()
	view := ui.NewTester(a.View, 960, 700)
	view.Frame()
	status, ok := view.Find("Status message")
	if !ok || status.H > 56 || status.Y < 600 || status.Y+status.H > 700 {
		t.Fatalf("status must remain bounded at the bottom: %+v", status)
	}
	search, ok := view.Find("搜索节点或代理组…")
	if !ok || search.Y+search.H > status.Y {
		t.Fatal("status obscured page controls")
	}
	click(t, view, "查看日志")
	if a.page.Peek() != "logs" || !view.HasText("FATAL port already in use") {
		t.Fatal("log details must remain accessible")
	}
}

func TestPageToolbarsShareAlignment(t *testing.T) {
	a := testApp(t)
	view := ui.NewTester(a.View, 1180, 820)
	for _, size := range [][2]int{{960, 700}, {1180, 820}, {1920, 1080}} {
		view.Resize(float32(size[0]), float32(size[1]))
		var x, y float32
		for i, page := range []struct{ name, search string }{
			{"proxies", "搜索节点或代理组…"}, {"profiles", "搜索方案"},
			{"snippets", "搜索片段…"}, {"logs", "筛选日志"},
			{"connections", "搜索域名、进程或代理链…"},
		} {
			a.page.Set(page.name)
			view.Frame()
			view.Frame()
			r, ok := view.Find(page.search)
			if !ok || r.H != 36 || (page.name != "proxies" && r.W != 360) || (page.name == "proxies" && (r.W < 120 || r.W > 360)) {
				t.Fatalf("%s search has inconsistent size at %v: %+v", page.name, size, r)
			}
			if i == 0 {
				x, y = r.X, r.Y
			} else if r.X != x || r.Y != y {
				t.Fatalf("%s toolbar is misaligned at %v: %+v", page.name, size, r)
			}
		}
	}
}

func TestLogToolbarStaysVisibleAndClears(t *testing.T) {
	a := testApp(t)
	a.page.Set("logs")
	a.snapshot.Logs = strings.Repeat("INFO log record\n", 200)
	a.publish()
	view := ui.NewTester(a.View, 1180, 820)
	view.Frame()
	before, ok := view.Find("清空")
	if !ok {
		t.Fatal("clear action missing")
	}
	viewport, ok := view.Find("Page content")
	if !ok || before.Y+before.H > viewport.Y {
		t.Fatal("toolbar must be above the scrolling log body")
	}
	border, ok := view.Find("Log panel")
	if !ok || viewport.Y <= border.Y || viewport.Y+viewport.H >= border.Y+border.H {
		t.Fatal("log viewport must stay inside panel borders")
	}
	view.Scroll(ui.Point{X: viewport.X + 100, Y: viewport.Y + 100}, 0, 500)
	view.Frame()
	after, ok := view.Find("清空")
	if !ok || before != after {
		t.Fatal("toolbar moved with log content")
	}
	if afterBorder, ok := view.Find("Log panel"); !ok || afterBorder != border {
		t.Fatal("log panel borders moved with content")
	}
	click(t, view, "清空")
	if a.snapshot.Logs != "" || view.HasText("INFO log record") {
		t.Fatal("clear action retained old records")
	}
}

func TestLogCheckboxes(t *testing.T) {
	a := testApp(t)
	a.page.Set("logs")
	a.snapshot.Logs = "INFO informational record\nERROR failure record"
	a.publish()
	view := ui.NewTester(a.View, 1180, 820)
	view.Frame()
	if !view.HasText("INFO informational record") {
		t.Fatal("initial records missing")
	}
	click(t, view, "INFO")
	if a.logLevels[2].Peek() || view.HasText("INFO informational record") || !view.HasText("ERROR failure record") {
		t.Fatal("checkbox did not filter its level")
	}
	click(t, view, "INFO")
	if !view.HasText("INFO informational record") {
		t.Fatal("checked level did not return")
	}
}
func TestProxyViewportReachesWindowEdge(t *testing.T) {
	a := testApp(t)
	a.page.Set("proxies")
	a.snapshot.Running = true
	a.snapshot.Proxies = core.Object{"proxies": core.Object{"PROXY": core.Object{"type": "Selector", "all": []any{"direct", "another node"}}, "direct": core.Object{"type": "Direct"}, "another node": core.Object{"type": "Shadowsocks"}}}
	a.publish()
	view := ui.NewTester(a.View, 1180, 820)
	view.Frame()
	view.Frame()
	r, ok := view.Find("代理分组")
	if !ok || r.X+r.W < 1179 {
		t.Fatalf("proxy scroll ends inside content padding: %+v", r)
	}
	r, ok = view.Find("路由模式")
	if !ok || r.W > 210 {
		t.Fatalf("segmented control has trailing space: %+v", r)
	}
	r, ok = view.Find("direct")
	if !ok || r.H != 76 {
		t.Fatalf("proxy card must use the shared fixed height: %+v", r)
	}
	other, ok := view.Find("another node")
	if !ok || other.H != r.H || other.W != r.W {
		t.Fatalf("proxy cards must be equal sized: %+v, %+v", r, other)
	}
}
func TestPageScrollViewportsReachWindowEdge(t *testing.T) {
	a := testApp(t)
	a.page.Set("profiles")
	a.publish()
	view := ui.NewTester(a.View, 1920, 1080)
	for _, page := range []string{"profiles", "snippets", "settings", "profile-editor"} {
		a.editor.Set(nil)
		a.page.Set(page)
		if page == "profile-editor" {
			a.page.Set("profiles")
			a.editor.Set(newProfileEditor(core.Profile{ID: "p", Name: "Test", Snippets: []string{"s"}}, core.DefaultConfig()))
		}
		view.Frame()
		view.Frame()
		r, ok := view.Find("Page content")
		if !ok || r.X+r.W < 1918 {
			t.Errorf("%s viewport ends inside the content: %+v", page, r)
		}
	}
}

func TestConnectionsContentIsBounded(t *testing.T) {
	a := testApp(t)
	a.page.Set("connections")
	a.snapshot.Connections = core.Object{"connections": []any{core.Object{"id": "connection", "metadata": core.Object{"host": "example.com"}}}}
	a.publish()
	view := ui.NewTester(a.View, 1920, 1080)
	view.Frame()
	r, ok := view.Find("Connections table")
	if !ok || r.W > 1320 || r.X <= 232 || r.X+r.W >= 1920 {
		t.Fatalf("connection content is not centered and bounded: %+v", r)
	}
}

func TestOverviewHistory(t *testing.T) {
	a := testApp(t)
	now := time.Now()
	s := desktop.Snapshot{Running: true, Connections: core.Object{"downloadTotal": float64(1 << 20), "connections": []any{core.Object{"metadata": core.Object{"network": "tcp"}}}}, Memory: 12345, DownloadRate: 1024}
	for i := 0; i <= 32; i++ {
		s.Uptime = time.Duration(i) * 2 * time.Second
		s.SampleTime = now.Add(s.Uptime)
		a.updateSnapshot(s)
	}
	view := ui.NewTester(a.View, 960, 700)
	view.Frame()
	if len(a.history) != 31 || !view.HasText("实时流量") || !view.HasText("TCP 1 · UDP 0") || !view.HasText("1.0 MB") {
		t.Fatalf("overview missing live data: history=%d texts=%v", len(a.history), view.Texts())
	}
	s.Uptime = 0
	a.updateSnapshot(s)
	if len(a.history) != 1 {
		t.Fatal("history survived restart")
	}
	a.updateSnapshot(desktop.Snapshot{})
	if len(a.history) != 0 {
		t.Fatal("history survived stop")
	}
}
