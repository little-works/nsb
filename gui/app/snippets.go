package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"nsb/core"
)

type headerRow struct {
	Key, Value *ui.Signal[string]
}

type snippetEditor struct {
	Snippet core.Snippet
	Name    *ui.Signal[string]
	Key     *ui.Signal[string]
	URL     *ui.Signal[string]
	Content *ui.Signal[string]
	Hook    *ui.Signal[string]
	Source  *ui.Signal[int]
	Headers *ui.Signal[[]*headerRow]
}

func newSnippetEditor(sn core.Snippet) *snippetEditor {
	e := &snippetEditor{Snippet: core.Clone(sn)}
	e.Name = ui.NewSignal(sn.Name)
	e.Key = ui.NewSignal(sn.Key)
	e.URL = ui.NewSignal(sn.URL)
	e.Content = ui.NewSignal(sn.Content)
	hook := ""
	if sn.Hook != nil {
		hook = *sn.Hook
	}
	e.Hook = ui.NewSignal(hook)
	source := 0
	if sn.Source == core.SourceRemote {
		source = 1
	}
	e.Source = ui.NewSignal(source)
	headers := []*headerRow{}
	for _, h := range sn.Headers {
		headers = append(headers, &headerRow{Key: ui.NewSignal(h.Key), Value: ui.NewSignal(h.Value)})
	}
	e.Headers = ui.NewSignalFunc(headers, func(a, b []*headerRow) bool { return slices.Equal(a, b) })
	return e
}

func (e *snippetEditor) setSource(source int) {
	e.Source.Set(source)
	if source == 0 {
		e.Snippet.Source = core.SourceLocal
		if strings.TrimSpace(e.Content.Peek()) == "" {
			e.Content.Set(core.DefaultSnippet)
		}
	} else {
		e.Snippet.Source = core.SourceRemote
	}
}

func (e *snippetEditor) value() (core.Snippet, error) {
	sn := core.Clone(e.Snippet)
	sn.Name = strings.TrimSpace(e.Name.Get())
	sn.Key = strings.TrimSpace(e.Key.Get())
	if sn.Key == "" {
		sn.Key = core.SnippetKey(sn.Name)
	}
	h := strings.TrimSpace(e.Hook.Get())
	if h == "" {
		h = core.SnippetHookTemplate
	}
	sn.Hook = &h
	if e.Source.Get() == 1 {
		sn.Source = core.SourceRemote
		sn.Content = ""
		sn.URL = strings.TrimSpace(e.URL.Get())
		sn.Headers = []core.Header{}
		for _, h := range e.Headers.Get() {
			key, value := strings.TrimSpace(h.Key.Get()), strings.TrimSpace(h.Value.Get())
			if key == "" && value == "" {
				continue
			}
			if key == "" || value == "" {
				return sn, fmt.Errorf("%s", "a header needs both a key and a value")
			}
			sn.Headers = append(sn.Headers, core.Header{Key: key, Value: value})
		}
	} else {
		sn.Source = core.SourceLocal
		sn.Content = e.Content.Get()
		sn.URL, sn.Headers = "", nil
	}
	if err := sn.Validate(); err != nil {
		return sn, err
	}
	return sn, nil
}

func (a *App) snippetsView() {
	ui.Dynamic(func() {
		if a.hook.Get() != nil {
			a.hookView()
			return
		}
		if a.previewID.Get() != "" {
			a.snippetPreviewView()
			return
		}
		if a.snippet.Get() != nil {
			a.snippetEditorView()
			return
		}
		a.snippetListView()
	})
}

func (a *App) snippetListView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(16)).Children(func() {
		pageToolbar().Children(func() {
			ui.SearchField(a.snippetFilter).Label(a.t("Search snippets…", "搜索片段…")).Style(s.Width(360), s.MaxWidth(420), s.Height(36))
			ui.Spacer()
			ui.PrimaryButton(a.t("New snippet", "新建片段")).Style(s.Height(36)).OnClick(func() {
				a.snippet.Set(newSnippetEditor(core.Snippet{ID: core.NewID(), Name: a.t("New snippet", "新片段"), Source: core.SourceLocal, Content: core.DefaultSnippet, Hook: hookPtr(core.SnippetHookTemplate)}))
			})
		})
		ui.Dynamic(func() {
			cfg := a.config.Get()
			filter := a.snippetFilter.Get()
			a.workRev.Get()
			pageScroll().Children(func() {
				pageContent().Style(s.Gap(12)).Children(func() {
					if len(cfg.Snippets) == 0 {
						panel().Children(func() {
							emptyState(icons["snippets"], a.t("No snippets", "暂无片段"), a.t("Create a snippet, then combine snippets in a profile.", "新建片段，再在方案中组合。"))
						})
					}
					for _, sn := range cfg.Snippets {
						if filter != "" && !strings.Contains(strings.ToLower(sn.Name), strings.ToLower(filter)) {
							continue
						}
						sn := sn
						references := 0
						for _, p := range cfg.Profiles {
							for _, id := range p.Snippets {
								if id == sn.ID {
									references++
									break
								}
							}
						}
						panel().Style(s.Padding(16, 18)).Children(func() {
							ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
								ui.Icon(icons["snippets"]).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.TextMuted))
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
									ui.Text(sn.Name).Style(s.FontSize(15), s.FontWeight(600), s.SingleLine(true))
									kind := a.t("Local", "本地")
									if sn.Source == core.SourceRemote {
										kind = a.t("Remote", "远程")
									}
									info := fmt.Sprintf(a.t("%s · %d profiles", "%s · %d 个方案引用"), kind, references)
									if sn.UpdatedAt > 0 {
										info += " · " + time.Unix(int64(sn.UpdatedAt), 0).Format("01-02 15:04")
									}
									muted(info)
									if sn.LastUpdateError != nil {
										ui.Text(*sn.LastUpdateError).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
									}
								})
								ui.Row().Style(s.Gap(6)).Children(func() {
									if sn.Source == core.SourceRemote {
										if a.snippetBusy[sn.ID] {
											busyIcon()
										} else {
											textIconButton(icons["refresh"], a.t("Refresh", "刷新")).OnClick(func() {
												id := sn.ID
												a.snippetBusy[id] = true
												a.bumpWork()
												a.runTask(func() (any, error) { return nil, a.manager.RefreshSnippet(a.ctx, id) }, func(any, error) { delete(a.snippetBusy, id); a.bumpWork() })
											})
										}
										textIconButton(icons["code"], a.t("Preview", "查看解析")).OnClick(func() { a.openSnippetPreview(sn.ID, false) })
									}
									textIconButton(icons["edit"], a.t("Edit", "编辑")).OnClick(func() { a.snippet.Set(newSnippetEditor(sn)) })
									deleteButton(a.t("Delete", "删除")).OnClick(func() {
										message := a.t("Delete snippet ", "删除片段 ") + sn.Name + "?"
										if references > 0 {
											message = fmt.Sprintf(a.t("Snippet %s is used by %d profiles. Delete it and remove it from them?", "片段 %s 被 %d 个方案引用，删除后会从这些方案中移除。"), sn.Name, references)
										}
										a.confirm(message, func() {
											a.saveConfig(func(cfg *core.Config) { cfg.RemoveSnippet(sn.ID) })
										})
									})
								})
							})
						})
					}
				})
			})
		})
	})
}

func (a *App) snippetEditorView() {
	ui.Dynamic(func() {
		e := a.snippet.Get()
		if e == nil {
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(10)).Children(func() {
			pageToolbar().Style(s.Gap(8)).Children(func() {
				ui.PrimaryButton(a.t("Save", "保存")).OnClick(func() {
					sn, err := e.value()
					if err != nil {
						a.status.Set(err.Error())
						return
					}
					sn.UpdatedAt = uint64(time.Now().Unix())
					a.run(func() (string, error) {
						return "", a.manager.Edit(func(cfg *core.Config) error {
							found := false
							for i, v := range cfg.Snippets {
								if v.ID == sn.ID {
									cfg.Snippets[i] = sn
									found = true
									break
								}
							}
							if !found {
								cfg.Snippets = append(cfg.Snippets, sn)
							}
							return nil
						})
					}, func(string) { a.snippet.Set(nil) })
				})
				ui.Button(a.t("Cancel", "取消")).OnClick(func() { a.snippet.Set(nil) })
			})
			pageScroll().Children(func() {
				pageContent().Children(func() {
					panel().Style(s.Gap(12)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.End)).Children(func() {
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MaxWidth(320), s.Gap(6)).Children(func() {
								field(a.t("Name", "名称"), e.Name)
							})
							ui.Column().Style(s.Width(220), s.Gap(6)).Children(func() {
								field("Key", e.Key)
							})
							ui.Column().Style(s.Width(220), s.Gap(6)).Children(func() {
								ui.Text(a.t("Source", "来源")).Style(s.FontSize(13), s.FontWeight(500))
								ui.Row().Children(func() {
									ui.Segmented(e.Source, a.t("Local", "本地"), a.t("Remote", "远程")).OnChange(func() { e.setSource(e.Source.Get()) })
								})
							})
						})
						ui.Divider()
						ui.Dynamic(func() {
							if e.Source.Get() == 0 {
								ui.Text(a.t("sing-box fragment (JSON)", "sing-box 片段（JSON）"))
								a.jsonTree("snippet-content", e.Content, true, 420)
							} else {
								ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
									ui.Text("URL").Style(s.FontSize(13), s.FontWeight(500)).Tooltip(a.t("The format is detected automatically. Clash subscriptions convert proxies only; other fields go to the snippet hook.", "自动识别格式。Clash 订阅只提取并转换 proxies，其余字段由片段钩子处理。"))
									ui.TextInput(e.URL).Style(s.Grow(1), s.MinWidth(0), s.Height(36)).Label("URL")
								})
							}
						})
						ui.Dynamic(func() {
							if e.Source.Get() != 1 {
								return
							}
							ui.Divider()
							ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
								ui.Text(a.t("Headers", "请求头")).Style(s.FontSize(13), s.FontWeight(500))
								ui.Spacer()
								ui.Button(a.t("Add header", "添加请求头")).OnClick(func() {
									cur := slices.Clone(e.Headers.Peek())
									cur = append(cur, &headerRow{Key: ui.NewSignal(""), Value: ui.NewSignal("")})
									e.Headers.Set(cur)
								})
							})
							for i, h := range e.Headers.Get() {
								i, h := i, h
								ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
									ui.TextInput(h.Key).Style(s.Width(240), s.Height(36)).Label(a.t("Header", "请求头"))
									ui.TextInput(h.Value).Style(s.Grow(1), s.MinWidth(0), s.Height(36)).Label(a.t("Value", "值"))
									deleteButton(a.t("Remove", "移除")).OnClick(func() {
										cur := slices.Clone(e.Headers.Peek())
										e.Headers.Set(append(cur[:i], cur[i+1:]...))
									})
								})
							}
						})
						ui.Divider()
						ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
							ui.Text(a.t("JavaScript hook", "JavaScript 钩子")).Style(s.FontSize(13), s.FontWeight(500))
							muted("onSnippet")
							ui.Spacer()
							ui.Button(a.t("Edit hook", "编辑钩子")).OnClick(func() { a.openSnippetHook(e) })
						})
					})
				})
			})
		})
	})
}

func (a *App) snippetPreviewView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(10)).Children(func() {
		pageToolbar().Children(func() {
			ui.Button(a.t("Back", "返回")).OnClick(func() { a.previewID.Set(""); a.previewLoading.Set(false) })
			ui.Button(a.t("Refresh", "刷新")).Disabled(a.previewLoading).OnClick(func() { a.openSnippetPreview(a.previewID.Get(), true) })
			ui.Spacer()
			ui.Text(a.t("Parsed before the snippet hook runs.", "解析结果在执行片段钩子之前。")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
		pageScroll().Children(func() {
			pageContent().Style(s.Gap(12)).Children(func() {
				ui.Dynamic(func() {
					if a.previewLoading.Get() {
						panel().Children(func() {
							ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
								ui.Spinner().Style(s.Width(16), s.Height(16))
								muted(a.t("Loading…", "加载中…"))
							})
						})
						return
					}
					if a.previewRaw.Get() != "" {
						panel().Children(func() {
							ui.Text(a.t("Subscription document", "订阅原文")).Style(s.FontSize(15), s.FontWeight(600))
							a.jsonTree("preview-raw", a.previewRaw, false, 280)
						})
					}
					panel().Children(func() {
						ui.Text(a.t("Converted fragment", "解析结果")).Style(s.FontSize(15), s.FontWeight(600))
						a.jsonTree("preview-fragment", a.previewFragment, false, 320)
					})
				})
			})
		})
	})
}

type snippetPreviewTexts struct {
	raw, fragment string
}

// openSnippetPreview opens the preview page first and fills it when loaded.
func (a *App) openSnippetPreview(id string, refresh bool) {
	a.previewID.Set(id)
	a.previewRaw.Set("")
	a.previewFragment.Set("")
	a.previewLoading.Set(true)
	a.runTask(func() (any, error) {
		raw, fragment, e := a.manager.SnippetPreview(a.ctx, id, refresh)
		return snippetPreviewTexts{raw, fragment}, e
	}, func(v any, err error) {
		if a.previewID.Peek() != id {
			return
		}
		a.previewLoading.Set(false)
		if err == nil {
			t := v.(snippetPreviewTexts)
			a.previewRaw.Set(t.raw)
			a.previewFragment.Set(t.fragment)
		}
	})
}
