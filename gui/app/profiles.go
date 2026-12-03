package app

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"nsb/core"
)

type profileEditor struct {
	Profile              core.Profile
	Hook, Interval, Cron string
	Pick                 string
}

func newProfileEditor(p core.Profile, c core.Config) *profileEditor {
	e := &profileEditor{Profile: core.Clone(p)}
	if p.Hook != nil {
		e.Hook = *p.Hook
	}
	if p.UpdateCron != nil {
		e.Cron = *p.UpdateCron
	}
	if p.UpdateIntervalHours != nil {
		e.Interval = strconv.Itoa(int(*p.UpdateIntervalHours))
	}
	return e
}

func (e *profileEditor) value(c core.Config) (core.Profile, error) {
	p := core.Clone(e.Profile)
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return p, fmt.Errorf("name is required")
	}
	if len(p.Snippets) == 0 {
		return p, fmt.Errorf("add at least one snippet")
	}
	for _, id := range p.Snippets {
		if _, ok := c.Snippet(id); !ok {
			return p, fmt.Errorf("profile references a missing snippet")
		}
	}
	h := strings.TrimSpace(e.Hook)
	if h == "" {
		h = core.ProfileHookTemplate
	}
	p.Hook = &h
	p.UpdateCron = nil
	if strings.TrimSpace(e.Cron) != "" {
		v := e.Cron
		p.UpdateCron = &v
	}
	p.UpdateIntervalHours = nil
	if strings.TrimSpace(e.Interval) != "" {
		n, err := strconv.ParseUint(e.Interval, 10, 32)
		if err != nil || n == 0 {
			return p, fmt.Errorf("update interval must be a positive number of hours")
		}
		v := uint32(n)
		p.UpdateIntervalHours = &v
	}
	return p, core.ValidateSchedule(p)
}

func field(c *ui.Context, label string, value *string) {
	ui.Text(c, label).FontSize(13).FontWeight(500)
	ui.TextInput(c, value).FillWidth().Height(36).Label(label)
}

func (a *App) profilesView(c *ui.Context) {
	if a.hook != nil {
		a.hookView(c)
		return
	}
	if a.runtimeID != "" {
		a.runtimeView(c)
		return
	}
	if a.editor != nil {
		a.profileEditorView(c)
		return
	}
	ui.Column(c).Fill().Gap(16).Children(func() {
		pageToolbar(c).Children(func() {
			ui.SearchField(c, &a.profileFilter).Label(a.t("Search subscriptions", "搜索方案")).Width(360).MaxWidth(420).Height(36)
			ui.Spacer(c)
			ui.PrimaryButton(c, a.t("New profile", "新建方案")).Height(36).OnClick(func() {
				if len(a.snapshot.Config.Snippets) == 0 {
					a.status = a.t("Create a snippet first.", "请先新建片段。")
					a.page = "snippets"
					return
				}
				p := core.Profile{ID: core.NewID(), Name: a.t("New profile", "新方案"), Snippets: []string{a.snapshot.Config.Snippets[0].ID}, Hook: hookPtr(core.ProfileHookTemplate)}
				a.editor = newProfileEditor(p, a.snapshot.Config)
			})
			ui.Button(c, a.t("Update all", "更新全部")).Height(36).Disabled(a.updateAll).OnClick(func() {
				if a.updateAll {
					return
				}
				a.updateAll = true
				a.runTask(func() (any, error) {
					for _, p := range a.manager.Config().Profiles {
						if _, e := a.manager.Generate(a.ctx, p.ID, true); e != nil {
							return nil, e
						}
					}
					return nil, nil
				}, func(any, error) { a.updateAll = false })
			})
		})
		pageScroll(c).Children(func() {
			pageContent(c).Gap(12).Children(func() {
				if len(a.snapshot.Config.Profiles) == 0 {
					panel(c).Children(func() {
						emptyState(c, icons["profiles"], a.t("No profiles", "暂无方案"), a.t("Create a profile or import an archive in Settings.", "新建方案，或在设置中导入备份。"))
					})
				}
				for _, p := range a.snapshot.Config.Profiles {
					if a.profileFilter != "" && !strings.Contains(strings.ToLower(p.Name), strings.ToLower(a.profileFilter)) {
						continue
					}
					c.Key(p.ID)
					active := a.snapshot.Config.CurrentProfileID != nil && *a.snapshot.Config.CurrentProfileID == p.ID
					border := c.Theme().Border
					if active {
						border = c.Theme().Accent
					}
					panel(c).Padding(16, 18).Gap(8).BorderColor(border).Children(func() {
						ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
								ui.Row(c).Gap(8).Children(func() {
									ui.Text(c, p.Name).FontWeight(600).FontSize(15)
									if active {
										ui.Badge(c, a.t("Active", "当前使用")).Background(c.Theme().SurfacePressed).TextColor(c.Theme().Accent)
									}
								})
								info := fmt.Sprintf(a.t("%d snippets", "%d 个片段"), len(p.Snippets))
								if p.UpdatedAt > 0 {
									info += " · " + time.Unix(int64(p.UpdatedAt), 0).Format("01-02 15:04")
								}
								muted(c, info)
							})
							a.profileActions(c, p, active)
						})
						if p.LastUpdateError != nil {
							ui.Text(c, *p.LastUpdateError).FontSize(12).TextColor(c.Theme().Danger).Wrap()
						}
					})
				}
			})
		})
	})
}

func (a *App) profileActions(c *ui.Context, p core.Profile, active bool) {
	ui.Row(c).Gap(6).Children(func() {
		textIconButton(c, icons["check"], a.t("Use", "使用")).Disabled(active).OnClick(func() { a.run(func() (string, error) { return "", a.manager.Activate(a.ctx, p.ID) }, nil) })
		if a.profileBusy[p.ID] {
			busyIcon(c)
		} else {
			textIconButton(c, icons["refresh"], a.t("Update", "更新")).OnClick(func() {
				id := p.ID
				a.profileBusy[id] = true
				a.runTask(func() (any, error) {
					_, e := a.manager.Generate(a.ctx, id, true)
					return nil, e
				}, func(any, error) { delete(a.profileBusy, id) })
			})
		}
		textIconButton(c, icons["edit"], a.t("Edit", "编辑")).OnClick(func() { a.editor = newProfileEditor(p, a.snapshot.Config) })
		textIconButton(c, icons["code"], a.t("View config", "查看配置")).OnClick(func() {
			id := p.ID
			a.runtimeID, a.runtimeText, a.runtimeLoading = id, "", true
			a.runTask(func() (any, error) {
				body, e := a.manager.GeneratedConfig(a.ctx, id)
				return body, e
			}, func(v any, err error) {
				if a.runtimeID != id {
					return
				}
				a.runtimeLoading = false
				if err == nil {
					a.runtimeText = v.(string)
				}
			})
		})
		deleteButton(c, a.t("Delete", "删除")).OnClick(func() {
			a.confirm(a.t("Delete profile ", "删除方案 ")+p.Name+"?", func() {
				if a.snapshot.Running && active {
					a.status = a.t("Switch to another profile before deleting the active profile.", "请先切换到其他方案，再删除当前使用的方案。")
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

func (a *App) profileEditorView(c *ui.Context) {
	e := a.editor
	ui.Column(c).Fill().Gap(10).Children(func() {
		pageToolbar(c).Gap(8).Children(func() {
			ui.PrimaryButton(c, a.t("Save", "保存")).OnClick(func() {
				p, err := e.value(a.snapshot.Config)
				if err != nil {
					a.status = err.Error()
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
				}, func(string) { a.editor = nil })
			})
			ui.Button(c, a.t("Cancel", "取消")).OnClick(func() { a.editor = nil })
		})
		pageScroll(c).Children(func() {
			pageContent(c).Children(func() {
				panel(c).Gap(12).Children(func() {
					section(c, icons["profiles"], a.t("Profile configuration", "方案配置"))
					ui.Divider(c)
					ui.Row(c).FillWidth().Gap(16).AlignItems(ui.End).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).MaxWidth(320).Gap(6).Children(func() {
							field(c, a.t("Name", "名称"), &e.Profile.Name)
						})
					})
					ui.Row(c).FillWidth().Gap(16).Children(func() {
						ui.Column(c).Width(180).Gap(6).Children(func() {
							field(c, a.t("Update interval (hours)", "更新间隔（小时）"), &e.Interval)
						})
						ui.Column(c).Grow(1).MinWidth(0).MaxWidth(420).Gap(6).Children(func() {
							field(c, "Cron", &e.Cron)
						})
					})
					muted(c, a.t("Blank disables updates. Cron: second minute hour day month weekday; overrides interval.", "留空禁用自动更新。Cron：秒 分 时 日 月 星期，优先于间隔。")).Wrap()
					ui.Divider(c)
					section(c, icons["snippets"], a.t("Snippets", "片段"))
					muted(c, a.t("Rules match in the order shown; earlier snippets win.", "规则按顺序优先匹配，靠前的片段优先。"))
					for i, id := range e.Profile.Snippets {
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
						c.Key(id)
						ui.Row(c).FillWidth().Padding(10, 12).Gap(10).AlignItems(ui.Center).Background(c.Theme().Background).Radius(6).Children(func() {
							ui.Text(c, name).FontSize(14).Grow(1).MinWidth(0).SingleLine()
							muted(c, kind)
							ui.Button(c, a.t("Up", "上移")).Disabled(i == 0).OnClick(func() {
								e.Profile.Snippets[i], e.Profile.Snippets[i-1] = e.Profile.Snippets[i-1], e.Profile.Snippets[i]
							})
							ui.Button(c, a.t("Down", "下移")).Disabled(i == len(e.Profile.Snippets)-1).OnClick(func() {
								e.Profile.Snippets[i], e.Profile.Snippets[i+1] = e.Profile.Snippets[i+1], e.Profile.Snippets[i]
							})
							ui.Button(c, a.t("Remove", "移除")).OnClick(func() {
								if len(e.Profile.Snippets) == 1 {
									a.status = a.t("A profile needs at least one snippet.", "方案至少需要一个片段。")
									return
								}
								e.Profile.Snippets = append(e.Profile.Snippets[:i], e.Profile.Snippets[i+1:]...)
							})
						})
					}
					options := []string{}
					byName := map[string]string{}
					used := map[string]bool{}
					for _, id := range e.Profile.Snippets {
						used[id] = true
					}
					for _, sn := range a.snapshot.Config.Snippets {
						if !used[sn.ID] {
							options = append(options, sn.Name)
							byName[sn.Name] = sn.ID
						}
					}
					if len(options) > 0 {
						if _, ok := byName[e.Pick]; !ok {
							e.Pick = options[0]
						}
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Select(c, &e.Pick, options).Grow(1).MinWidth(0).Height(36).Label(a.t("Snippet", "片段"))
							ui.Button(c, a.t("Add snippet", "添加片段")).Height(36).OnClick(func() {
								if id, ok := byName[e.Pick]; ok {
									e.Profile.Snippets = append(e.Profile.Snippets, id)
								}
							})
						})
					} else if len(a.snapshot.Config.Snippets) == 0 {
						muted(c, a.t("Create snippets in the Snippets page first.", "请先在片段页新建片段。"))
					}
					ui.Divider(c)
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, a.t("JavaScript hook", "JavaScript 钩子")).FontSize(14).FontWeight(500)
						muted(c, "onGenerate · onFinalize")
						ui.Spacer(c)
						ui.Button(c, a.t("Edit hook", "编辑钩子")).OnClick(func() { a.openProfileHook(e) })
					})
				})
			})
		})
	})
}

func (a *App) runtimeView(c *ui.Context) {
	pageContent(c).FillHeight().Gap(10).Children(func() {
		ui.Row(c).Gap(8).Children(func() {
			ui.Button(c, a.t("Back", "返回")).OnClick(func() { a.runtimeID, a.runtimeLoading = "", false })
			ui.Button(c, a.t("Regenerate", "重新生成")).Disabled(a.runtimeLoading).OnClick(func() {
				id := a.runtimeID
				a.runtimeLoading = true
				a.runTask(func() (any, error) {
					body, e := a.manager.Generate(a.ctx, id, false)
					return body, e
				}, func(v any, err error) {
					a.runtimeLoading = false
					if err == nil {
						a.runtimeText = v.(string)
					}
				})
			})
			ui.PrimaryButton(c, a.t("Save config", "保存配置")).Disabled(a.runtimeLoading).OnClick(func() {
				id, body := a.runtimeID, a.runtimeText
				a.run(func() (string, error) { return "", a.manager.SaveRuntime(a.ctx, id, body) }, nil)
			})
		})
		if a.runtimeLoading {
			panel(c).Grow(1).MinHeight(0).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Spinner(c).Size(16, 16)
					muted(c, a.t("Loading…", "加载中…"))
				})
			})
			return
		}
		a.jsonTree(c, "runtime", &a.runtimeText, true, 0)
	})
}
