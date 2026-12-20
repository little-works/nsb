package app

import (
	"context"
	"fmt"
	"log"
	"reflect"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"nsb/core"
	assets "nsb/gui"
	"nsb/gui/desktop"
)

type App struct {
	manager           *desktop.Manager
	window            *mygo.Window
	trayProxy         *mygo.MenuItem
	ctx               context.Context
	cancel            context.CancelFunc
	workers           sync.WaitGroup
	history           []trafficPoint
	snapshot          desktop.Snapshot
	quitting          bool
	quitReady         bool
	tasks             int
	language          string
	theme             string
	delays            map[string]int
	proxyTesting      map[string]bool
	proxySingleCancel map[string]context.CancelFunc
	proxyGroupTesting map[string]bool
	proxyGroupCancel  map[string]context.CancelFunc
	proxyTestCancel   context.CancelFunc
	proxyTestID       int
	proxyTestDone     int
	proxyTestTotal    int
	proxyJumpGroup    string
	proxyJumpNode     string
	modeSource        string
	snippetBusy       map[string]bool
	profileBusy       map[string]bool
	code              map[string]*codeState
	jsonNavs          map[string]*jsonNavState

	page              *ui.Signal[string]
	busy              *ui.Signal[bool]
	status            *ui.Signal[string]
	editor            *ui.Signal[*profileEditor]
	snippet           *ui.Signal[*snippetEditor]
	hook              *ui.Signal[*hookWorkbench]
	previewID         *ui.Signal[string]
	previewRaw        *ui.Signal[string]
	previewFragment   *ui.Signal[string]
	previewLoading    *ui.Signal[bool]
	runtimeID         *ui.Signal[string]
	runtimeText       *ui.Signal[string]
	runtimeLoading    *ui.Signal[bool]
	logFilter         *ui.Signal[string]
	connectionFilter  *ui.Signal[string]
	proxyFilter       *ui.Signal[string]
	profileFilter     *ui.Signal[string]
	snippetFilter     *ui.Signal[string]
	proxyGroup        *ui.Signal[string]
	proxySort         *ui.Signal[int]
	proxyHideInvalid  *ui.Signal[bool]
	modeChoice        *ui.Signal[int]
	themeChoice       *ui.Signal[int]
	languageChoice    *ui.Signal[int]
	updateAll         *ui.Signal[bool]
	logLevels         [len(logLevelNames)]*ui.Signal[bool]
	latestKernel      *ui.Signal[string]
	latestKernelErr   *ui.Signal[string]
	kernelDownloading *ui.Signal[bool]
	progress          *ui.Signal[string]
	proxy             *ui.Signal[bool]
	startup           *ui.Signal[bool]

	snap      *ui.Signal[desktop.Snapshot]
	config    *ui.Signal[core.Config]
	proxySnap *ui.Signal[desktop.Snapshot]
	logs      *ui.Signal[string]
	connSnap  *ui.Signal[desktop.Snapshot]
	version   *ui.Signal[string]
	workRev   *ui.Signal[int]
	langSig   *ui.Signal[string]
}

func appVersion() string {
	if v := mygo.App.Version(); v != "" {
		return v
	}
	return "dev"
}

func New(m *desktop.Manager) *App {
	ctx, cancel := context.WithCancel(context.Background())
	c := m.Config()
	snap := desktop.Snapshot{Config: c}
	a := &App{
		manager: m, ctx: ctx, cancel: cancel, snapshot: snap,
		delays: map[string]int{}, snippetBusy: map[string]bool{}, profileBusy: map[string]bool{},
		proxyTesting: map[string]bool{}, proxySingleCancel: map[string]context.CancelFunc{},
		proxyGroupTesting: map[string]bool{}, proxyGroupCancel: map[string]context.CancelFunc{},
		language: c.AppLanguage, theme: c.AppTheme,
	}
	a.page = ui.NewSignal("overview")
	a.busy = ui.NewSignal(false)
	a.status = ui.NewSignal("")
	a.editor = ui.NewSignal[*profileEditor](nil)
	a.snippet = ui.NewSignal[*snippetEditor](nil)
	a.hook = ui.NewSignal[*hookWorkbench](nil)
	a.previewID = ui.NewSignal("")
	a.previewRaw = ui.NewSignal("")
	a.previewFragment = ui.NewSignal("")
	a.previewLoading = ui.NewSignal(false)
	a.runtimeID = ui.NewSignal("")
	a.runtimeText = ui.NewSignal("")
	a.runtimeLoading = ui.NewSignal(false)
	a.logFilter = ui.NewSignal("")
	a.connectionFilter = ui.NewSignal("")
	a.proxyFilter = ui.NewSignal("")
	a.profileFilter = ui.NewSignal("")
	a.snippetFilter = ui.NewSignal("")
	a.proxyGroup = ui.NewSignal("")
	a.proxySort = ui.NewSignal(0)
	a.proxyHideInvalid = ui.NewSignal(false)
	a.modeChoice = ui.NewSignal(0)
	a.themeChoice = ui.NewSignal(0)
	a.languageChoice = ui.NewSignal(0)
	a.updateAll = ui.NewSignal(false)
	for i := range a.logLevels {
		a.logLevels[i] = ui.NewSignal(true)
	}
	a.latestKernel = ui.NewSignal("")
	a.latestKernelErr = ui.NewSignal("")
	a.kernelDownloading = ui.NewSignal(false)
	a.progress = ui.NewSignal("")
	a.proxy = ui.NewSignal(c.SystemProxyEnabled)
	a.startup = ui.NewSignal(false)
	a.snap = ui.NewSignalFunc(snap, nil)
	a.config = ui.NewSignalFunc(core.Clone(c), nil)
	a.proxySnap = ui.NewSignalFunc(snap, nil)
	a.logs = ui.NewSignal("")
	a.connSnap = ui.NewSignalFunc(snap, nil)
	a.version = ui.NewSignal(snap.Version)
	a.workRev = ui.NewSignal(0)
	a.langSig = ui.NewSignal(c.AppLanguage)
	a.syncPreferences(c.AppLanguage, c.AppTheme)
	a.syncMode()
	return a
}

func languageIndex(lang string) int {
	if lang == "en-US" {
		return 1
	}
	return 0
}

func (a *App) setLanguage(lang string) {
	a.language = lang
	if a.langSig.Peek() != lang {
		a.langSig.Set(lang)
	}
	if index := languageIndex(lang); a.languageChoice.Peek() != index {
		a.languageChoice.Set(index)
	}
}

func (a *App) setThemeSource(theme string) {
	a.theme = theme
	index := 0
	switch theme {
	case "light":
		index = 1
	case "dark":
		index = 2
	}
	if a.themeChoice.Peek() != index {
		a.themeChoice.Set(index)
	}
}

func (a *App) syncPreferences(lang, theme string) {
	a.setLanguage(lang)
	a.setThemeSource(theme)
}

func (a *App) syncMode() {
	actual := text(a.snapshot.ClashConfig["mode"])
	if actual != a.modeSource {
		a.modeSource = actual
		choice := 0
		switch actual {
		case "global":
			choice = 1
		case "direct":
			choice = 2
		}
		if a.modeChoice.Peek() != choice {
			a.modeChoice.Set(choice)
		}
	}
}

func (a *App) bumpWork() {
	a.workRev.Set(a.workRev.Peek() + 1)
}

// publish copies the plain snapshot into the page signals, waking only the
// parts whose data changed.
func (a *App) publish() {
	s := a.snapshot
	a.snap.Set(s)
	if prev := a.config.Peek(); !reflect.DeepEqual(prev, s.Config) {
		a.config.Set(s.Config)
	}
	if prev := a.proxySnap.Peek(); prev.Running != s.Running || !reflect.DeepEqual(prev.Proxies, s.Proxies) || !reflect.DeepEqual(prev.ClashConfig, s.ClashConfig) || !reflect.DeepEqual(prev.Config, s.Config) {
		a.proxySnap.Set(s)
	}
	if a.logs.Peek() != s.Logs {
		a.logs.Set(s.Logs)
	}
	if prev := a.connSnap.Peek(); prev.Running != s.Running || !reflect.DeepEqual(prev.Connections, s.Connections) {
		a.connSnap.Set(s)
	}
	if a.version.Peek() != s.Version {
		a.version.Set(s.Version)
	}
	a.syncMode()
	a.ensureProxyGroup()
}

func (a *App) t(en, zh string) string {
	if a.language == "zh-CN" {
		return zh
	}
	return en
}

func (a *App) Run() error {
	mygo.App.SetName("NSB")
	if !mygo.App.RequestSingleInstanceLock() {
		a.cancel()
		return nil
	}
	mygo.App.OnSecondInstance(func([]string, string) {
		if a.window != nil {
			a.window.Show()
			a.window.Focus()
		}
	})
	mygo.App.WhenReady(func() {
		log.Print("NSB native UI ready")
		applyTheme(a.theme)
		mygo.App.SetLocale(a.language)
		a.startup.Set(mygo.App.OpenAtLogin())
		a.window = mygo.NewWindow(mygo.WindowOptions{Title: "Not Sing-Box", Width: 1180, Height: 820, MinWidth: 960, MinHeight: 650, Content: ui.View(a.View)})
		a.trayProxy = &mygo.MenuItem{Type: mygo.MenuItemCheckbox, Label: "System proxy / 系统代理", Checked: a.proxy.Peek()}
		a.trayProxy.Click = func(item *mygo.MenuItem, _ *mygo.Window) { a.setSystemProxy(item.IsChecked()) }
		tray, e := mygo.NewTray(mygo.TrayOptions{Icon: assets.Icon, ToolTip: "Not Sing-Box", Menu: mygo.NewMenu([]*mygo.MenuItem{
			{Label: "Show NSB / 显示窗口", Click: func(*mygo.MenuItem, *mygo.Window) { a.window.Show(); a.window.Focus() }},
			{Label: "Start / 启动", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.run(func() (string, error) { return "", a.manager.Start(a.ctx) }, nil)
			}},
			{Label: "Stop / 停止", Click: func(*mygo.MenuItem, *mygo.Window) { a.run(func() (string, error) { return "", a.manager.Stop() }, nil) }},
			a.trayProxy,
			mygo.Separator(), {Role: mygo.RoleQuit},
		})})
		a.window.Show()
		if e == nil {
			tray.OnClick(func() { a.window.Show(); a.window.Focus() })
			a.window.OnClose(func(e *mygo.CloseEvent) {
				if !a.quitting {
					e.PreventDefault()
					a.window.Hide()
				}
			})
		} else {
			a.status.Set(e.Error())
		}
		mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
			if a.quitReady {
				return
			}
			e.PreventDefault()
			if a.quitting {
				return
			}
			a.quitting = true
			a.busy.Set(true)
			a.status.Set(a.t("Shutting down…", "正在退出…"))
			a.cancel()
			go func() {
				a.workers.Wait()
				err := a.manager.Shutdown()
				a.window.Update(func() {
					if err != nil {
						log.Print(err)
						_, _ = mygo.Dialog.Message(mygo.MessageOptions{Parent: a.window, Type: mygo.MessageError, Message: a.t("NSB exit cleanup failed", "NSB 退出清理失败"), Detail: err.Error(), Buttons: []string{"OK"}})
					}
					a.quitReady = true
					mygo.App.Quit()
				})
			}()
		})
		a.startWorkers()
		a.loadLatestKernel(false)
		a.run(func() (string, error) {
			a.manager.ReadVersion(a.ctx)
			c := a.manager.Config()
			if c.CurrentProfileID != nil {
				return "", a.manager.Start(a.ctx)
			}
			return "", nil
		}, nil)
	})
	mygo.App.OnWindowAllClosed(func() { mygo.App.Quit() })
	return mygo.App.Run()
}

func (a *App) run(work func() (string, error), done func(string)) {
	if a.quitting {
		return
	}
	a.tasks++
	a.busy.Set(true)
	a.status.Set(a.t("Working…", "处理中…"))
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		value, err := work()
		s := a.manager.Poll(a.ctx)
		a.window.Update(func() {
			if a.quitting {
				return
			}
			a.tasks--
			a.busy.Set(a.tasks > 0)
			a.updateSnapshot(s)
			a.modeSource = ""
			a.proxy.Set(s.Config.SystemProxyEnabled)
			a.syncTrayProxy()
			a.setLanguage(s.Config.AppLanguage)
			mygo.App.SetLocale(s.Config.AppLanguage)
			a.setThemeSource(s.Config.AppTheme)
			applyTheme(a.theme)
			if err != nil {
				a.status.Set(err.Error())
			} else {
				a.status.Set(a.t("Done", "已完成"))
				if done != nil {
					done(value)
				}
			}
		})
	}()
}

// runTask runs work without disabling the page. The control that started the
// task shows its own progress instead.
func (a *App) runTask(work func() (any, error), done func(any, error)) {
	if a.quitting {
		return
	}
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		value, err := work()
		s := a.manager.Poll(a.ctx)
		a.window.Update(func() {
			if a.quitting {
				return
			}
			a.updateSnapshot(s)
			a.modeSource = ""
			a.proxy.Set(s.Config.SystemProxyEnabled)
			a.syncTrayProxy()
			a.setLanguage(s.Config.AppLanguage)
			mygo.App.SetLocale(s.Config.AppLanguage)
			a.setThemeSource(s.Config.AppTheme)
			applyTheme(a.theme)
			if err != nil {
				a.status.Set(err.Error())
			} else {
				a.status.Set(a.t("Done", "已完成"))
			}
			if done != nil {
				done(value, err)
			}
		})
	}()
}

// loadLatestKernel refreshes the release tag shown in the kernel settings.
func (a *App) loadLatestKernel(refresh bool) {
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		var tag string
		var e error
		if refresh {
			tag, e = a.manager.RefreshLatestKernelVersion(a.ctx)
		} else {
			tag, e = a.manager.LatestKernelVersion(a.ctx)
		}
		a.window.Update(func() {
			if e != nil {
				a.latestKernelErr.Set(e.Error())
				return
			}
			a.latestKernel.Set(tag)
			a.latestKernelErr.Set("")
		})
	}()
}

// downloadKernel installs the latest release in the background so the window stays usable.
func (a *App) downloadKernel() {
	if a.busy.Get() || a.kernelDownloading.Get() || a.quitting {
		return
	}
	r, e := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:        a.window,
		Type:          mygo.MessageQuestion,
		Message:       a.t("Download and replace the sing-box kernel?", "下载并替换 sing-box 内核？"),
		Buttons:       []string{a.t("Cancel", "取消"), a.t("Download", "下载")},
		DefaultButton: 0,
		CancelButton:  0,
	})
	if e != nil {
		a.status.Set(e.Error())
		return
	}
	if r.Button != 1 {
		return
	}
	a.kernelDownloading.Set(true)
	a.progress.Set("")
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		err := a.manager.Download(a.ctx)
		a.window.Update(func() {
			a.kernelDownloading.Set(false)
			a.progress.Set("")
			if err != nil {
				a.status.Set(err.Error())
				return
			}
			a.status.Set(a.t("Kernel updated", "内核已更新"))
			a.loadLatestKernel(true)
		})
	}()
}

func (a *App) startWorkers() {
	a.workers.Add(2)
	go func() {
		defer a.workers.Done()
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-a.ctx.Done():
				return
			case <-tick.C:
				s := a.manager.Poll(a.ctx)
				a.window.Update(func() {
					if !a.busy.Get() && !a.quitting {
						a.updateSnapshot(s)
					}
				})
			}
		}
	}()
	go func() {
		defer a.workers.Done()
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		count := 0
		for {
			select {
			case <-a.ctx.Done():
				return
			case <-tick.C:
				n, total := a.manager.Progress.Downloaded.Load(), a.manager.Progress.Total.Load()
				a.window.Update(func() {
					if total > 0 {
						a.progress.Set(fmt.Sprintf("%.1f / %.1f MiB", float64(n)/(1<<20), float64(total)/(1<<20)))
					}
				})
				count++
				if count%10 == 0 {
					if e := a.manager.Tick(a.ctx); e != nil {
						a.window.Update(func() {
							if !a.busy.Get() {
								a.status.Set(e.Error())
							}
						})
					}
				}
			}
		}
	}()
}

func (a *App) resetViews() {
	a.runtimeID.Set("")
	a.editor.Set(nil)
	a.snippet.Set(nil)
	a.previewID.Set("")
	a.code = nil
	a.jsonNavs = nil
	a.hook.Set(nil)
}

func activeProfileName(s desktop.Snapshot) string {
	if s.Config.CurrentProfileID == nil {
		return ""
	}
	for _, p := range s.Config.Profiles {
		if p.ID == *s.Config.CurrentProfileID {
			return p.Name
		}
	}
	return ""
}

func (a *App) View() {
	setAppTheme()
	ui.DynamicOn(a.langSig.Get, func(string) {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
			ui.Column().Style(s.Width(232), s.Height(s.Fill), s.Padding(16), s.Gap(24), s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 1, 0, 0)).Children(func() {
				ui.Row().Style(s.Padding(8, 4), s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Show(func() bool { return logo != nil }, func() {
						ui.Image(logo).Style(s.Width(36), s.Height(36), s.Radius(8))
					})
					ui.Column().Style(s.Gap(4)).Children(func() { ui.Text("Not Sing-Box").Style(s.FontSize(16), s.FontWeight(600)); muted(appVersion()) })
				})
				ui.Sidebar(a.page, func() {
					for _, p := range []struct{ id, en, zh string }{{"overview", "Overview", "概览"}, {"proxies", "Proxies", "代理"}, {"profiles", "Profiles", "方案"}, {"snippets", "Snippets", "片段"}, {"logs", "Logs", "日志"}, {"connections", "Connections", "连接"}, {"settings", "Settings", "设置"}} {
						ui.SidebarItem(p.id, icons[p.id], a.t(p.en, p.zh)).Style(s.Height(42), s.Radius(6), s.Padding(10, 12), s.Gap(12))
					}
				}).Style(s.Width(s.Fill), s.Grow(1), s.Padding(0), s.Gap(5), s.Background(s.Transparent)).OnChange(a.resetViews)
				panel().Style(s.Padding(14), s.Gap(12), s.Background(s.Palette.Background)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(func() s.Color {
							if a.snap.Get().Running {
								return s.Palette.Success
							}
							return s.Palette.TextMuted
						}))
						ui.Text(func() string {
							if a.snap.Get().Running {
								return a.t("Running", "运行中")
							}
							return a.t("Stopped", "未运行")
						}).Style(s.FontSize(13), s.FontWeight(600), s.Grow(1))
						ui.Show(func() bool { return a.snap.Get().Running }, func() {
							muted(func() string { return a.snap.Get().Uptime.String() })
						})
					})
					ui.Divider()
					ui.Row().Style(s.Width(s.Fill)).Children(func() {
						ui.Column().Style(s.Grow(1), s.Gap(5)).Children(func() {
							muted(a.t("Upload", "上传速率"))
							ui.Text(func() string { return fmt.Sprintf("↑ %.1f KB/s", a.snap.Get().UploadRate/1024) }).Style(s.FontSize(13))
						})
						ui.Column().Style(s.Grow(1), s.Gap(5)).Children(func() {
							muted(a.t("Download", "下载速率"))
							ui.Text(func() string { return fmt.Sprintf("↓ %.1f KB/s", a.snap.Get().DownloadRate/1024) }).Style(s.FontSize(13))
						})
					})
					iconButton(icons["refresh"], a.t("Restart kernel", "重启内核")).Style(s.Width(s.Fill), s.Height(34)).Disabled(a.busy).OnClick(func() { a.run(func() (string, error) { return "", a.manager.Restart(a.ctx) }, nil) })
				})
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(20)).Children(func() {
				header := ui.Row().Style(s.MinHeight(64), s.Width(s.Fill), s.MaxWidth(1320), s.AlignSelf(s.Center), s.Padding(28, 28, 0, 28), s.Align(s.Center), s.Gap(12))
				header.Children(func() {
					ui.Text(func() string { return a.pageTitle() }).Style(s.FontSize(22), s.FontWeight(600), s.Grow(1))
					ui.Show(a.busy, func() {
						ui.Spinner().Style(s.Width(16), s.Height(16))
					})
					ui.Dynamic(func() {
						if a.page.Get() == "proxies" {
							a.proxyActions()
						}
					})
					ui.Show(func() bool { return activeProfileName(a.snap.Get()) != "" }, func() {
						ui.Badge(func() string { return activeProfileName(a.snap.Get()) }).Style(s.Padding(6, 10), s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Accent))
					})
				})
				body := ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
				body.Children(func() {
					ui.DynamicOn(a.page.Get, func(page string) {
						switch page {
						case "overview":
							a.overviewView()
						case "profiles":
							a.profilesView()
						case "snippets":
							a.snippetsView()
						case "logs":
							a.logsView()
						case "connections":
							a.connectionsView()
						case "settings":
							a.settingsView()
						default:
							a.proxiesView()
						}
					})
				})
				ui.Show(func() bool {
					st := a.status.Get()
					return st != "" && st != a.t("Done", "已完成")
				}, func() {
					ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1320), s.AlignSelf(s.Center), s.Padding(0, 28, 16, 28)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Background(s.Palette.Surface), s.Radius(8), s.Gap(10), s.Align(s.Center)).Label("Status message").Children(func() {
							muted(a.status).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
							ui.Show(func() bool { return a.page.Get() != "logs" && a.snap.Get().Logs != "" }, func() {
								ui.Button(a.t("View logs", "查看日志")).OnClick(func() { a.page.Set("logs") })
							})
						})
					})
				})
			})
		})
	})
}

func (a *App) pageTitle() string {
	switch a.page.Get() {
	case "overview":
		return a.t("Overview", "概览")
	case "profiles":
		if a.hook.Get() != nil {
			return a.t("Hook workbench", "钩子调试")
		}
		return a.t("Profiles", "方案管理")
	case "snippets":
		if a.hook.Get() != nil {
			return a.t("Hook workbench", "钩子调试")
		}
		if a.previewID.Get() != "" {
			return a.t("Snippet preview", "解析预览")
		}
		return a.t("Snippets", "片段管理")
	case "logs":
		return a.t("Kernel logs", "内核日志")
	case "connections":
		return a.t("Connections", "连接管理")
	case "settings":
		return a.t("Settings", "设置")
	default:
		return a.t("Proxy manager", "代理管理")
	}
}

func (a *App) confirm(message string, action func()) {
	r, e := mygo.Dialog.Message(mygo.MessageOptions{Parent: a.window, Type: mygo.MessageQuestion, Message: message, Buttons: []string{a.t("Cancel", "取消"), a.t("Delete", "删除")}, DefaultButton: 0, CancelButton: 0})
	if e != nil {
		a.status.Set(e.Error())
		return
	}
	if r.Button == 1 {
		action()
	}
}

func (a *App) saveConfig(change func(*core.Config)) {
	a.run(func() (string, error) {
		return "", a.manager.Edit(func(c *core.Config) error { change(c); return nil })
	}, nil)
}

// setSystemProxy applies the tray switch, or puts the check back when the app is busy.
func (a *App) setSystemProxy(on bool) {
	if a.busy.Get() || a.quitting {
		a.syncTrayProxy()
		return
	}
	a.proxy.Set(on)
	a.saveConfig(func(cfg *core.Config) { cfg.SystemProxyEnabled = on })
}

func (a *App) syncTrayProxy() {
	if a.trayProxy != nil {
		a.trayProxy.SetChecked(a.proxy.Peek())
	}
}
