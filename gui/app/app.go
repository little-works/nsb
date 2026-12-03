package app

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"nsb/core"
	assets "nsb/gui"
	"nsb/gui/desktop"
)

type App struct {
	manager                       *desktop.Manager
	window                        *mygo.Window
	trayProxy                     *mygo.MenuItem
	ctx                           context.Context
	cancel                        context.CancelFunc
	workers                       sync.WaitGroup
	snapshot                      desktop.Snapshot
	page                          string
	busy, quitting, quitReady     bool
	tasks                         int
	status                        string
	editor                        *profileEditor
	snippet                       *snippetEditor
	hook                          *hookWorkbench
	previewID, previewRaw         string
	previewFragment               string
	runtimeID, runtimeText        string
	logFilter                     string
	connectionFilter              string
	proxy                         bool
	language                      string
	startup                       bool
	theme                         string
	progress                      string
	delays                        map[string]int
	proxyTesting                  map[string]bool
	proxySingleCancel             map[string]context.CancelFunc
	proxyGroupTesting             map[string]bool
	proxyGroupCancel              map[string]context.CancelFunc
	proxyTestCancel               context.CancelFunc
	proxyTestID                   int
	proxyTestDone, proxyTestTotal int
	proxyGroup                    string
	proxySort                     int
	proxyHideInvalid              bool
	proxyJumpGroup, proxyJumpNode string
	proxyFilter                   string
	modeChoice                    int
	modeSource                    string
	connectionsTable              ui.ListState
	code                          map[string]*codeState
	jsonNavs                      map[string]*jsonNavState
	themeSource, languageSource   string
	themeChoice, languageChoice   int
	profileFilter, snippetFilter  string
	snippetBusy                   map[string]bool
	profileBusy                   map[string]bool
	updateAll, previewLoading     bool
	runtimeLoading                bool
	logLevels                     logSelection
	latestKernel, latestKernelErr string
	kernelDownloading             bool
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
	return &App{manager: m, ctx: ctx, cancel: cancel, snapshot: desktop.Snapshot{Config: c}, page: "proxies", proxy: c.SystemProxyEnabled, language: c.AppLanguage, theme: c.AppTheme, logLevels: logSelection{true, true, true, true, true, true}, delays: map[string]int{}, snippetBusy: map[string]bool{}, profileBusy: map[string]bool{}, proxyTesting: map[string]bool{}, proxySingleCancel: map[string]context.CancelFunc{}, proxyGroupTesting: map[string]bool{}, proxyGroupCancel: map[string]context.CancelFunc{}}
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
		a.startup = mygo.App.OpenAtLogin()
		a.window = mygo.NewWindow(mygo.WindowOptions{Title: "Not Sing-Box", Width: 1180, Height: 820, MinWidth: 960, MinHeight: 650, Content: ui.View(a.View)})
		a.trayProxy = &mygo.MenuItem{Type: mygo.MenuItemCheckbox, Label: "System proxy / 系统代理", Checked: a.proxy}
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
			a.status = e.Error()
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
			a.busy = true
			a.status = a.t("Shutting down…", "正在退出…")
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
	a.busy = true
	a.status = a.t("Working…", "处理中…")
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
			a.busy = a.tasks > 0
			a.updateSnapshot(s)
			a.modeSource = ""
			a.proxy = s.Config.SystemProxyEnabled
			a.syncTrayProxy()
			a.language = s.Config.AppLanguage
			mygo.App.SetLocale(a.language)
			a.theme = s.Config.AppTheme
			applyTheme(a.theme)
			if err != nil {
				a.status = err.Error()
			} else {
				a.status = a.t("Done", "已完成")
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
			a.proxy = s.Config.SystemProxyEnabled
			a.syncTrayProxy()
			a.language = s.Config.AppLanguage
			mygo.App.SetLocale(a.language)
			a.theme = s.Config.AppTheme
			applyTheme(a.theme)
			if err != nil {
				a.status = err.Error()
			} else {
				a.status = a.t("Done", "已完成")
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
				a.latestKernelErr = e.Error()
				return
			}
			a.latestKernel, a.latestKernelErr = tag, ""
		})
	}()
}

// downloadKernel installs the latest release in the background so the window stays usable.
func (a *App) downloadKernel() {
	if a.busy || a.kernelDownloading || a.quitting {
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
		a.status = e.Error()
		return
	}
	if r.Button != 1 {
		return
	}
	a.kernelDownloading = true
	a.progress = ""
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		err := a.manager.Download(a.ctx)
		a.window.Update(func() {
			a.kernelDownloading = false
			a.progress = ""
			if err != nil {
				a.status = err.Error()
				return
			}
			a.status = a.t("Kernel updated", "内核已更新")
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
					if !a.busy && !a.quitting {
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
						a.progress = fmt.Sprintf("%.1f / %.1f MiB", float64(n)/(1<<20), float64(total)/(1<<20))
					}
				})
				count++
				if count%10 == 0 {
					if e := a.manager.Tick(a.ctx); e != nil {
						a.window.Update(func() {
							if !a.busy {
								a.status = e.Error()
							}
						})
					}
				}
			}
		}
	}()
}
func (a *App) View(c *ui.Context) {
	setAppTheme(c)
	ui.Row(c).Fill().Background(c.Theme().Background).Children(func() {
		ui.Column(c).Width(232).FillHeight().Padding(16).Gap(24).Background(c.Theme().Surface).BorderWidth(0, 1, 0, 0).BorderColor(c.Theme().Border).Children(func() {
			ui.Row(c).Padding(8, 4).Gap(12).AlignItems(ui.Center).Children(func() {
				if logo != nil {
					ui.Image(c, logo).Size(36, 36).Radius(8)
				}
				ui.Column(c).Gap(4).Children(func() { ui.Text(c, "Not Sing-Box").FontSize(16).FontWeight(600); muted(c, appVersion()) })
			})
			ui.Sidebar(c, &a.page, func() {
				for _, p := range []struct{ id, en, zh string }{{"proxies", "Proxies", "代理"}, {"profiles", "Profiles", "方案"}, {"snippets", "Snippets", "片段"}, {"logs", "Logs", "日志"}, {"connections", "Connections", "连接"}, {"settings", "Settings", "设置"}} {
					ui.SidebarItem(c, p.id, icons[p.id], a.t(p.en, p.zh)).Height(42).Radius(6).Padding(10, 12).Gap(12)
				}
			}).FillWidth().Grow(1).Padding(0).Gap(5).Background(ui.Transparent).OnChange(func() {
				a.runtimeID = ""
				a.editor = nil
				a.snippet = nil
				a.previewID = ""
				a.code = nil
				a.jsonNavs = nil
				a.hook = nil
			})
			panel(c).Padding(14).Gap(12).Background(c.Theme().Background).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					color := c.Theme().TextMuted
					state := a.t("Stopped", "未运行")
					if a.snapshot.Running {
						color = c.Theme().Success
						state = a.t("Running", "运行中")
					}
					ui.Box(c).Size(7, 7).Radius(4).Background(color)
					ui.Text(c, state).FontSize(13).FontWeight(600).Grow(1)
					if a.snapshot.Running {
						muted(c, a.snapshot.Uptime.String())
					}
				})
				ui.Divider(c)
				ui.Row(c).FillWidth().Children(func() {
					ui.Column(c).Grow(1).Gap(5).Children(func() {
						muted(c, a.t("Upload", "上传速率"))
						ui.Text(c, fmt.Sprintf("↑ %.1f KB/s", a.snapshot.UploadRate/1024)).FontSize(13)
					})
					ui.Column(c).Grow(1).Gap(5).Children(func() {
						muted(c, a.t("Download", "下载速率"))
						ui.Text(c, fmt.Sprintf("↓ %.1f KB/s", a.snapshot.DownloadRate/1024)).FontSize(13)
					})
				})
				iconButton(c, icons["refresh"], a.t("Restart kernel", "重启内核")).FillWidth().Height(34).Disabled(a.busy).OnClick(func() { a.run(func() (string, error) { return "", a.manager.Restart(a.ctx) }, nil) })
			})
		})
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Gap(20).Children(func() {
			header := ui.Row(c).MinHeight(64).FillWidth().MaxWidth(1320).AlignSelf(ui.Center).Padding(28, 28, 0, 28).AlignItems(ui.Center).Gap(12)
			header.Children(func() {
				ui.Text(c, a.pageTitle()).FontSize(22).FontWeight(600).Grow(1)
				if a.busy {
					ui.Spinner(c).Size(16, 16)
				}
				if a.page == "proxies" {
					a.proxyActions(c)
				}
				if id := a.snapshot.Config.CurrentProfileID; id != nil {
					for _, p := range a.snapshot.Config.Profiles {
						if p.ID == *id {
							ui.Badge(c, p.Name).Padding(6, 10).Background(c.Theme().SurfacePressed).TextColor(c.Theme().Accent)
							break
						}
					}
				}
			})
			body := ui.Column(c).Grow(1).MinHeight(0).FillWidth()
			body.Children(func() {
				c.Key(a.page)
				switch a.page {
				case "profiles":
					a.profilesView(c)
				case "snippets":
					a.snippetsView(c)
				case "logs":
					a.logsView(c)
				case "connections":
					a.connectionsView(c)
				case "settings":
					a.settingsView(c)
				default:
					a.proxiesView(c)
				}
			})
			if a.status != "" && a.status != a.t("Done", "已完成") {
				ui.Column(c).FillWidth().MaxWidth(1320).AlignSelf(ui.Center).Padding(0, 28, 16, 28).Children(func() {
					ui.Row(c).FillWidth().Padding(10, 14).Background(c.Theme().Surface).Radius(8).Gap(10).AlignItems(ui.Center).Label("Status message").Children(func() {
						muted(c, a.status).Grow(1).MinWidth(0).SingleLine()
						if a.page != "logs" && a.snapshot.Logs != "" {
							ui.Button(c, a.t("View logs", "查看日志")).OnClick(func() { a.page = "logs" })
						}
					})
				})
			}
		})
	})
}
func (a *App) pageTitle() string {
	switch a.page {
	case "profiles":
		if a.hook != nil {
			return a.t("Hook workbench", "钩子调试")
		}
		return a.t("Profiles", "方案管理")
	case "snippets":
		if a.hook != nil {
			return a.t("Hook workbench", "钩子调试")
		}
		if a.previewID != "" {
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
		a.status = e.Error()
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
	if a.busy || a.quitting {
		a.syncTrayProxy()
		return
	}
	a.proxy = on
	a.saveConfig(func(cfg *core.Config) { cfg.SystemProxyEnabled = on })
}

func (a *App) syncTrayProxy() {
	if a.trayProxy != nil {
		a.trayProxy.SetChecked(a.proxy)
	}
}
