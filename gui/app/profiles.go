package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"nsb/core"
)

type profileEditor struct {
	Profile  core.Profile
	Name     *ui.Signal[string]
	Interval *ui.Signal[string]
	Cron     *ui.Signal[string]
	Hook     *ui.Signal[string]
	Snippets *ui.Signal[[]string]
	Pick     *ui.Signal[string]
}

func newProfileEditor(p core.Profile, c core.Config) *profileEditor {
	e := &profileEditor{Profile: core.Clone(p)}
	hook, cron, interval := "", "", ""
	if p.Hook != nil {
		hook = *p.Hook
	}
	if p.UpdateCron != nil {
		cron = *p.UpdateCron
	}
	if p.UpdateIntervalHours != nil {
		interval = strconv.Itoa(int(*p.UpdateIntervalHours))
	}
	e.Name = ui.NewSignal(p.Name)
	e.Interval = ui.NewSignal(interval)
	e.Cron = ui.NewSignal(cron)
	e.Hook = ui.NewSignal(hook)
	e.Snippets = ui.NewSignalFunc(slices.Clone(p.Snippets), slices.Equal)
	e.Pick = ui.NewSignal(e.firstAvailable(c))
	return e
}

func (e *profileEditor) firstAvailable(c core.Config) string {
	used := map[string]bool{}
	for _, id := range e.Snippets.Peek() {
		used[id] = true
	}
	for _, sn := range c.Snippets {
		if !used[sn.ID] {
			return sn.Name
		}
	}
	return ""
}

func (e *profileEditor) value(c core.Config) (core.Profile, error) {
	p := core.Clone(e.Profile)
	p.Name = strings.TrimSpace(e.Name.Get())
	if p.Name == "" {
		return p, fmt.Errorf("name is required")
	}
	p.Snippets = slices.Clone(e.Snippets.Get())
	if len(p.Snippets) == 0 {
		return p, fmt.Errorf("add at least one snippet")
	}
	for _, id := range p.Snippets {
		if _, ok := c.Snippet(id); !ok {
			return p, fmt.Errorf("profile references a missing snippet")
		}
	}
	h := strings.TrimSpace(e.Hook.Get())
	if h == "" {
		h = core.ProfileHookTemplate
	}
	p.Hook = &h
	p.UpdateCron = nil
	if cron := strings.TrimSpace(e.Cron.Get()); cron != "" {
		v := cron
		p.UpdateCron = &v
	}
	p.UpdateIntervalHours = nil
	if interval := strings.TrimSpace(e.Interval.Get()); interval != "" {
		n, err := strconv.ParseUint(interval, 10, 32)
		if err != nil || n == 0 {
			return p, fmt.Errorf("update interval must be a positive number of hours")
		}
		v := uint32(n)
		p.UpdateIntervalHours = &v
	}
	return p, core.ValidateSchedule(p)
}

func field(label string, value *ui.Signal[string]) {
	ui.Text(label).Style(s.FontSize(13), s.FontWeight(500))
	ui.TextInput(value).Style(s.Width(s.Fill), s.Height(36)).Label(label)
}

func (a *App) profilesView() {
	ui.Dynamic(func() {
		if a.hook.Get() != nil {
			a.hookView()
			return
		}
		if a.runtimeID.Get() != "" {
			a.runtimeView()
			return
		}
		if a.editor.Get() != nil {
			a.profileEditorView()
			return
		}
		a.profileListView()
	})
}

func (a *App) profileListView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(16)).Children(func() {
		pageToolbar().Children(func() {
			ui.SearchField(a.profileFilter).Label(a.t("Search subscriptions", "搜索方案")).Style(s.Width(360), s.MaxWidth(420), s.Height(36))
			ui.Spacer()
			ui.PrimaryButton(a.t("New profile", "新建方案")).Style(s.Height(36)).OnClick(func() {
				if len(a.snapshot.Config.Snippets) == 0 {
					a.status.Set(a.t("Create a snippet first.", "请先新建片段。"))
					a.page.Set("snippets")
					return
				}
				p := core.Profile{ID: core.NewID(), Name: a.t("New profile", "新方案"), Snippets: []string{a.snapshot.Config.Snippets[0].ID}, Hook: hookPtr(core.ProfileHookTemplate)}
				a.editor.Set(newProfileEditor(p, a.snapshot.Config))
			})
			ui.Button(a.t("Update all", "更新全部")).Style(s.Height(36)).Disabled(a.updateAll).OnClick(func() {
				if a.updateAll.Peek() {
					return
				}
				a.updateAll.Set(true)
				a.runTask(func() (any, error) {
					for _, p := range a.manager.Config().Profiles {
						if _, e := a.manager.Generate(a.ctx, p.ID, true); e != nil {
							return nil, e
						}
					}
					return nil, nil
				}, func(any, error) { a.updateAll.Set(false) })
			})
		})
		ui.Dynamic(func() {
			cfg := a.config.Get()
			filter := a.profileFilter.Get()
			a.workRev.Get()
			pageScroll().Children(func() {
				pageContent().Style(s.Gap(12)).Children(func() {
					if len(cfg.Profiles) == 0 {
						panel().Children(func() {
							emptyState(icons["profiles"], a.t("No profiles", "暂无方案"), a.t("Create a profile or import an archive in Settings.", "新建方案，或在设置中导入备份。"))
						})
					}
					for _, p := range cfg.Profiles {
						if filter != "" && !strings.Contains(strings.ToLower(p.Name), strings.ToLower(filter)) {
							continue
						}
						active := cfg.CurrentProfileID != nil && *cfg.CurrentProfileID == p.ID
						border := s.Palette.Border
						if active {
							border = s.Palette.Accent
						}
						p := p
						panel().Style(s.Padding(16, 18), s.Gap(8), s.BorderColor(border)).Children(func() {
							ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
									ui.Row().Style(s.Gap(8)).Children(func() {
										ui.Text(p.Name).Style(s.FontWeight(600), s.FontSize(15))
										if active {
											ui.Badge(a.t("Active", "当前使用")).Style(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Accent))
										}
									})
									info := fmt.Sprintf(a.t("%d snippets", "%d 个片段"), len(p.Snippets))
									if p.UpdatedAt > 0 {
										info += " · " + time.Unix(int64(p.UpdatedAt), 0).Format("01-02 15:04")
									}
									muted(info)
								})
								a.profileActions(p, active)
							})
							if p.LastUpdateError != nil {
								ui.Text(*p.LastUpdateError).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
							}
						})
					}
				})
			})
		})
	})
}

func (a *App) profileActions(p core.Profile, active bool) {
	ui.Row().Style(s.Gap(6)).Children(func() {
		textIconButton(icons["check"], a.t("Use", "使用")).Disabled(active).OnClick(func() { a.run(func() (string, error) { return "", a.manager.Activate(a.ctx, p.ID) }, nil) })
		if a.profileBusy[p.ID] {
			busyIcon()
		} else {
			textIconButton(icons["refresh"], a.t("Update", "更新")).OnClick(func() {
				id := p.ID
				a.profileBusy[id] = true
				a.bumpWork()
				a.runTask(func() (any, error) {
					_, e := a.manager.Generate(a.ctx, id, true)
					return nil, e
				}, func(any, error) { delete(a.profileBusy, id); a.bumpWork() })
			})
		}
		textIconButton(icons["edit"], a.t("Edit", "编辑")).OnClick(func() { a.editor.Set(newProfileEditor(p, a.snapshot.Config)) })
		textIconButton(icons["code"], a.t("View config", "查看配置")).OnClick(func() {
			id := p.ID
			a.runtimeID.Set(id)
			a.runtimeText.Set("")
			a.runtimeLoading.Set(true)
			a.runTask(func() (any, error) {
				body, e := a.manager.GeneratedConfig(a.ctx, id)
				return body, e
			}, func(v any, err error) {
				if a.runtimeID.Peek() != id {
					return
				}
				a.runtimeLoading.Set(false)
				if err == nil {
					a.runtimeText.Set(v.(string))
				}
			})
		})
		deleteButton(a.t("Delete", "删除")).OnClick(func() {
			a.confirm(a.t("Delete profile ", "删除方案 ")+p.Name+"?", func() {
				if a.snapshot.Running && active {
					a.status.Set(a.t("Switch to another profile before deleting the active profile.", "请先切换到其他方案，再删除当前使用的方案。"))
					return
				}
				a.saveConfig(func(cfg *core.Config) {
					for i, v := range cfg.Profiles {
						if v.ID == p.ID {
							cfg.Profiles = append(cfg.Profiles[:i], cfg.Profiles[i+1:]...)
							break
						}
					}
					if cfg.CurrentProfileID != nil && *cfg.CurrentProfileID == p.ID {
						cfg.CurrentProfileID = nil
					}
				})
			})
		})
	})
}

func (a *App) profileEditorView() {
	e := a.editor.Get()
	if e == nil {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(10)).Children(func() {
		pageToolbar().Style(s.Gap(8)).Children(func() {
			ui.PrimaryButton(a.t("Save", "保存")).OnClick(func() {
				p, err := e.value(a.snapshot.Config)
				if err != nil {
					a.status.Set(err.Error())
					return
				}
				a.run(func() (string, error) {
					return "", a.manager.Edit(func(cfg *core.Config) error {
						found := false
						for i, v := range cfg.Profiles {
							if v.ID == p.ID {
								p.Revision = v.Revision + 1
								p.UpdatedAt = v.UpdatedAt
								p.NextUpdateAt = v.NextUpdateAt
								p.LastAttemptAt = v.LastAttemptAt
								p.LastUpdateError = v.LastUpdateError
								cfg.Profiles[i] = p
								found = true
								break
							}
						}
						if !found {
							cfg.Profiles = append(cfg.Profiles, p)
						}
						return nil
					})
				}, func(string) { a.editor.Set(nil) })
			})
			ui.Button(a.t("Cancel", "取消")).OnClick(func() { a.editor.Set(nil) })
		})
		pageScroll().Children(func() {
			pageContent().Children(func() {
				panel().Style(s.Gap(12)).Children(func() {
					section(icons["profiles"], a.t("Profile configuration", "方案配置"))
					ui.Divider()
					ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.End)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MaxWidth(320), s.Gap(6)).Children(func() {
							field(a.t("Name", "名称"), e.Name)
						})
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
						ui.Column().Style(s.Width(180), s.Gap(6)).Children(func() {
							field(a.t("Update interval (hours)", "更新间隔（小时）"), e.Interval)
						})
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MaxWidth(420), s.Gap(6)).Children(func() {
							field("Cron", e.Cron)
						})
					})
					muted(a.t("Blank disables updates. Cron: second minute hour day month weekday; overrides interval.", "留空禁用自动更新。Cron：秒 分 时 日 月 星期，优先于间隔。")).Style(s.Wrap(true))
					ui.Divider()
					section(icons["snippets"], a.t("Snippets", "片段"))
					muted(a.t("Rules match in the order shown; earlier snippets win.", "规则按顺序优先匹配，靠前的片段优先。"))
					ui.Dynamic(func() {
						ids := e.Snippets.Get()
						for i, id := range ids {
							i, id := i, id
							sn, ok := a.snapshot.Config.Snippet(id)
							name := id
							kind := ""
							if ok {
								name = sn.Name
								kind = a.t("Local", "本地")
								if sn.Source == core.SourceRemote {
									kind = a.t("Remote", "远程")
								}
							}
							ui.Row().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(10), s.Align(s.Center), s.Background(s.Palette.Background), s.Radius(6)).Children(func() {
								ui.Text(name).Style(s.FontSize(14), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
								muted(kind)
								ui.Button(a.t("Up", "上移")).Disabled(i == 0).OnClick(func() {
									cur := slices.Clone(e.Snippets.Peek())
									cur[i], cur[i-1] = cur[i-1], cur[i]
									e.Snippets.Set(cur)
								})
								ui.Button(a.t("Down", "下移")).Disabled(i == len(ids)-1).OnClick(func() {
									cur := slices.Clone(e.Snippets.Peek())
									cur[i], cur[i+1] = cur[i+1], cur[i]
									e.Snippets.Set(cur)
								})
								ui.Button(a.t("Remove", "移除")).OnClick(func() {
									cur := slices.Clone(e.Snippets.Peek())
									if len(cur) == 1 {
										a.status.Set(a.t("A profile needs at least one snippet.", "方案至少需要一个片段。"))
										return
									}
									e.Snippets.Set(append(cur[:i], cur[i+1:]...))
								})
							})
						}
						options := []string{}
						byName := map[string]string{}
						used := map[string]bool{}
						for _, id := range ids {
							used[id] = true
						}
						for _, sn := range a.snapshot.Config.Snippets {
							if !used[sn.ID] {
								options = append(options, sn.Name)
								byName[sn.Name] = sn.ID
							}
						}
						if len(options) > 0 {
							ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.Select(e.Pick, options).Style(s.Grow(1), s.MinWidth(0), s.Height(36)).Label(a.t("Snippet", "片段"))
								ui.Button(a.t("Add snippet", "添加片段")).Style(s.Height(36)).OnClick(func() {
									pick := e.Pick.Get()
									id, ok := byName[pick]
									if !ok {
										id, ok = byName[options[0]]
									}
									if ok {
										next := slices.Clone(e.Snippets.Peek())
										next = append(next, id)
										e.Snippets.Set(next)
										for _, opt := range options {
											if byName[opt] != id {
												e.Pick.Set(opt)
												break
											}
										}
									}
								})
							})
						} else if len(a.snapshot.Config.Snippets) == 0 {
							muted(a.t("Create snippets in the Snippets page first.", "请先在片段页新建片段。"))
						}
					})
					ui.Divider()
					ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Text(a.t("JavaScript hook", "JavaScript 钩子")).Style(s.FontSize(14), s.FontWeight(500))
						muted("onGenerate · onFinalize")
						ui.Spacer()
						ui.Button(a.t("Edit hook", "编辑钩子")).OnClick(func() { a.openProfileHook(e) })
					})
				})
			})
		})
	})
}

func (a *App) runtimeView() {
	pageContent().Style(s.Height(s.Fill), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button(a.t("Back", "返回")).OnClick(func() { a.runtimeID.Set(""); a.runtimeLoading.Set(false) })
			ui.Button(a.t("Regenerate", "重新生成")).Disabled(a.runtimeLoading).OnClick(func() {
				id := a.runtimeID.Get()
				a.runtimeLoading.Set(true)
				a.runTask(func() (any, error) {
					body, e := a.manager.Generate(a.ctx, id, false)
					return body, e
				}, func(v any, err error) {
					a.runtimeLoading.Set(false)
					if err == nil {
						a.runtimeText.Set(v.(string))
					}
				})
			})
			ui.PrimaryButton(a.t("Save config", "保存配置")).Disabled(a.runtimeLoading).OnClick(func() {
				id, body := a.runtimeID.Get(), a.runtimeText.Peek()
				a.run(func() (string, error) { return "", a.manager.SaveRuntime(a.ctx, id, body) }, nil)
			})
		})
		ui.Dynamic(func() {
			if a.runtimeLoading.Get() {
				panel().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Spinner().Style(s.Width(16), s.Height(16))
						muted(a.t("Loading…", "加载中…"))
					})
				})
				return
			}
			a.jsonTree("runtime", a.runtimeText, true, 0)
		})
	})
}
