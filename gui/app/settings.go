package app

import (
	"fmt"
	"os"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"nsb/core"
)

func preference(title, description string, control func()) {
	preferenceContent(title, func() {
		if description != "" {
			muted(description).Style(s.Wrap(true))
		}
	}, control)
}
func preferenceContent(title string, description, control func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(24), s.Align(s.Center), s.Padding(2, 0)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(500))
			description()
		})
		control()
	})
}
func (a *App) settingsView() {
	pageScroll().Children(func() {
		pageContent().Style(s.Gap(16)).Children(func() {
			panel().Children(func() {
				section(icons["settings"], a.t("General", "常规偏好"))
				ui.Divider()
				preference(a.t("System proxy", "系统代理"), a.t("Use the active profile's HTTP / SOCKS port.", "使用当前方案的 HTTP / SOCKS 端口。"), func() {
					ui.Switch(a.proxy, a.t("System proxy", "系统代理")).OnChange(func() {
						on := a.proxy.Get()
						a.saveConfig(func(cfg *core.Config) { cfg.SystemProxyEnabled = on })
					})
				})
				ui.Divider()
				preference(a.t("Start at login", "开机自启动"), "", func() {
					ui.Switch(a.startup, a.t("Start at login", "开机自启动")).OnChange(func() {
						if e := mygo.App.SetOpenAtLogin(a.startup.Get()); e != nil {
							a.status.Set(e.Error())
							a.startup.Set(mygo.App.OpenAtLogin())
						}
					})
				})
				ui.Divider()
				preference(a.t("Language", "显示语言"), "", func() {
					ui.Segmented(a.languageChoice, "中文", "English").OnChange(func() {
						lang := []string{"zh-CN", "en-US"}[a.languageChoice.Get()]
						a.setLanguage(lang)
						a.saveConfig(func(cfg *core.Config) { cfg.AppLanguage = lang })
					})
				})
			})
			panel().Children(func() {
				section(icons["appearance"], a.t("Appearance", "外观"))
				ui.Divider()
				preference(a.t("Theme", "主题模式"), "", func() {
					ui.Segmented(a.themeChoice, a.t("System", "跟随系统"), a.t("Light", "浅色"), a.t("Dark", "深色")).OnChange(func() {
						theme := []string{"system", "light", "dark"}[a.themeChoice.Get()]
						a.setThemeSource(theme)
						applyTheme(theme)
						a.saveConfig(func(c *core.Config) { c.AppTheme = theme })
					})
				})
			})
			panel().Children(func() {
				section(icons["kernel"], a.t("sing-box kernel", "sing-box 内核"))
				ui.Divider()
				preferenceContent(a.t("Kernel version", "内核版本"), func() {
					ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
						ui.Dynamic(func() {
							_ = a.version.Get()
							installed := a.installedKernelVersion()
							if installed == "" {
								muted(a.t("Not installed yet", "尚未安装内核"))
							} else {
								muted(a.t("Current ", "当前 ") + installed)
							}
							latest := strings.TrimPrefix(a.latestKernel.Get(), "v")
							errText := a.latestKernelErr.Get()
							switch {
							case latest != "" && installed != "" && latest != installed:
								ui.Text(a.t("Latest ", "最新 ")+latest).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
							case latest != "":
								muted(a.t("Latest ", "最新 ") + latest)
							case errText != "":
								muted(a.t("Latest version unavailable", "最新版本获取失败"))
							}
							ui.Show(func() bool { return a.kernelDownloading.Get() && a.progress.Get() != "" }, func() {
								muted(a.progress)
							})
						})
					})
				}, func() {
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.Button(a.t("Check updates", "检查更新")).Disabled(a.busy).OnClick(func() { a.loadLatestKernel(true) })
						ui.Button(a.t("Import kernel", "导入内核")).Disabled(a.busy).OnClick(a.importKernel)
						ui.Dynamic(func() {
							busy := a.busy.Get() || a.kernelDownloading.Get()
							_ = a.progress.Get()
							iconButton(icons["refresh"], a.kernelDownloadLabel()).Disabled(busy).OnClick(a.downloadKernel)
						})
					})
				})
			})
			panel().Children(func() {
				section(icons["archive"], a.t("Data management", "数据管理"))
				ui.Divider()
				preference(a.t("Profiles & snippets", "方案与片段"), a.t("NSB portable data v2 archives.", "NSB portable data v2 备份文件。"), func() {
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.Button(a.t("Import archive", "导入备份")).OnClick(a.importArchive)
						ui.Button(a.t("Export archive", "导出备份")).OnClick(a.exportArchive)
					})
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Padding(0, 4)).Children(func() {
				muted("Not Sing-Box  ·  " + appVersion()).Style(s.Grow(1))
				ui.Button(a.t("Quit NSB", "退出 NSB")).Style(s.FontSize(12)).OnClick(mygo.App.Quit)
			})
		})
	})
}
func (a *App) kernelDownloadLabel() string {
	if !a.kernelDownloading.Peek() {
		return a.t("Download / update", "下载 / 更新")
	}
	n, total := a.manager.Progress.Downloaded.Load(), a.manager.Progress.Total.Load()
	if total > 0 {
		return fmt.Sprintf("%d%%", n*100/total)
	}
	return a.t("Downloading…", "下载中…")
}
func (a *App) installedKernelVersion() string {
	version := strings.Split(a.snapshot.Version, "\n")[0]
	if !strings.HasPrefix(version, "sing-box") {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(version, "sing-box version"))
}
func applyTheme(theme string) {
	switch theme {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}
func (a *App) exportArchive() {
	path, e := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.window, Title: a.t("Export NSB data", "导出 NSB 数据"), DefaultPath: "nsb-backup.json"})
	if e != nil {
		a.status.Set(e.Error())
		return
	}
	if path == "" {
		return
	}
	a.run(func() (string, error) {
		return "", core.AtomicWrite(path, []byte(core.Pretty(core.Export(a.manager.Config()))))
	}, nil)
}
func (a *App) importArchive() {
	paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.window, Title: a.t("Import NSB data", "导入 NSB 数据")})
	if e != nil {
		a.status.Set(e.Error())
		return
	}
	if len(paths) == 0 {
		return
	}
	path := paths[0]
	a.run(func() (string, error) {
		info, e := os.Stat(path)
		if e != nil {
			return "", e
		}
		if info.Size() > 32<<20 {
			return "", fmt.Errorf("archive exceeds 32 MiB")
		}
		b, e := os.ReadFile(path)
		if e != nil {
			return "", e
		}
		var report core.ImportReport
		e = a.manager.Edit(func(current *core.Config) error {
			cfg, r, err := core.Import(b, *current)
			if err != nil {
				return err
			}
			*current = cfg
			report = r
			return nil
		})
		if e != nil {
			return "", e
		}
		return fmt.Sprintf("Added: %d · Updated: %d · Skipped: %d\n%v", report.Added, report.Overwritten, report.Skipped, report.Issues), nil
	}, func(message string) { a.status.Set(message) })
}

func (a *App) importKernel() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.window, Title: a.t("Select sing-box executable or archive", "选择 sing-box 可执行文件或压缩包")})
	if err != nil {
		a.status.Set(err.Error())
		return
	}
	if len(paths) == 0 {
		return
	}
	path := paths[0]
	a.run(func() (string, error) { return "", a.manager.ImportKernel(a.ctx, path) }, nil)
}
