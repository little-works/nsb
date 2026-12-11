package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"nsb/core"
)

type headerRow struct {
	Key, Value string
}

type snippetEditor struct {
	Snippet core.Snippet
	Headers []*headerRow
	Hook    string
	Source  int
}

func newSnippetEditor(s core.Snippet) *snippetEditor {
	e := &snippetEditor{Snippet: core.Clone(s)}
	for _, h := range s.Headers {
		e.Headers = append(e.Headers, &headerRow{Key: h.Key, Value: h.Value})
	}
	if s.Source == core.SourceRemote {
		e.Source = 1
	}
	if s.Hook != nil {
		e.Hook = *s.Hook
	}
	return e
}

func (e *snippetEditor) setSource(source int) {
	e.Source = source
	if source == 0 {
		e.Snippet.Source = core.SourceLocal
		if strings.TrimSpace(e.Snippet.Content) == "" {
			e.Snippet.Content = core.DefaultSnippet
		}
	} else {
		e.Snippet.Source = core.SourceRemote
	}
}

func (e *snippetEditor) value() (core.Snippet, error) {
	s := core.Clone(e.Snippet)
	s.Name = strings.TrimSpace(s.Name)
	s.Key = strings.TrimSpace(s.Key)
	if s.Key == "" {
		s.Key = core.SnippetKey(s.Name)
	}
	h := strings.TrimSpace(e.Hook)
	if h == "" {
		h = core.SnippetHookTemplate
	}
	s.Hook = &h
	if e.Source == 1 {
		s.Source = core.SourceRemote
		s.Content = ""
		s.URL = strings.TrimSpace(s.URL)
		s.Headers = []core.Header{}
		for _, h := range e.Headers {
			key, value := strings.TrimSpace(h.Key), strings.TrimSpace(h.Value)
			if key == "" && value == "" {
				continue
			}
			if key == "" || value == "" {
				return s, fmt.Errorf("%s", "a header needs both a key and a value")
			}
			s.Headers = append(s.Headers, core.Header{Key: key, Value: value})
		}
	} else {
		s.Source = core.SourceLocal
		s.URL, s.Headers = "", nil
	}
	if err := s.Validate(); err != nil {
		return s, err
	}
	return s, nil
}

func (a *App) snippetsView(c *ui.Context) {
	if a.hook != nil {
		a.hookView(c)
		return
	}
	if a.previewID != "" {
		a.snippetPreviewView(c)
		return
	}
	if a.snippet != nil {
		a.snippetEditorView(c)
		return
	}
	ui.Column(c).Fill().Gap(16).Children(func() {
		pageToolbar(c).Children(func() {
			ui.SearchField(c, &a.snippetFilter).Label(a.t("Search snippets…", "搜索片段…")).Width(360).MaxWidth(420).Height(36)
			ui.Spacer(c)
			ui.PrimaryButton(c, a.t("New snippet", "新建片段")).Height(36).OnClick(func() {
				a.snippet = newSnippetEditor(core.Snippet{ID: core.NewID(), Name: a.t("New snippet", "新片段"), Source: core.SourceLocal, Content: core.DefaultSnippet, Hook: hookPtr(core.SnippetHookTemplate)})
			})
		})
		pageScroll(c).Children(func() {
			pageContent(c).Gap(12).Children(func() {
				if len(a.snapshot.Config.Snippets) == 0 {
					panel(c).Children(func() {
						emptyState(c, icons["snippets"], a.t("No snippets", "暂无片段"), a.t("Create a snippet, then combine snippets in a profile.", "新建片段，再在方案中组合。"))
					})
				}
				for _, s := range a.snapshot.Config.Snippets {
					if a.snippetFilter != "" && !strings.Contains(strings.ToLower(s.Name), strings.ToLower(a.snippetFilter)) {
						continue
					}
					c.Key(s.ID)
					references := 0
					for _, p := range a.snapshot.Config.Profiles {
						for _, id := range p.Snippets {
							if id == s.ID {
								references++
								break
							}
						}
					}
					panel(c).Padding(16, 18).Children(func() {
						ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, icons["snippets"]).Size(20, 20).TextColor(c.Theme().TextMuted)
							ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
								ui.Text(c, s.Name).FontSize(15).FontWeight(600).SingleLine()
								kind := a.t("Local", "本地")
								if s.Source == core.SourceRemote {
									kind = a.t("Remote", "远程")
								}
								info := fmt.Sprintf(a.t("%s · %d profiles", "%s · %d 个方案引用"), kind, references)
								if s.UpdatedAt > 0 {
									info += " · " + time.Unix(int64(s.UpdatedAt), 0).Format("01-02 15:04")
								}
								muted(c, info)
								if s.LastUpdateError != nil {
									ui.Text(c, *s.LastUpdateError).FontSize(12).TextColor(c.Theme().Danger).Wrap()
								}
							})
							ui.Row(c).Gap(6).Children(func() {
								if s.Source == core.SourceRemote {
									if a.snippetBusy[s.ID] {
										busyIcon(c)
									} else {
										textIconButton(c, icons["refresh"], a.t("Refresh", "刷新")).OnClick(func() {
											id := s.ID
											a.snippetBusy[id] = true
											a.runTask(func() (any, error) { return nil, a.manager.RefreshSnippet(a.ctx, id) }, func(any, error) { delete(a.snippetBusy, id) })
										})
									}
									textIconButton(c, icons["code"], a.t("Preview", "查看解析")).OnClick(func() { a.openSnippetPreview(s.ID, false) })
								}
								textIconButton(c, icons["edit"], a.t("Edit", "编辑")).OnClick(func() { a.snippet = newSnippetEditor(s) })
								deleteButton(c, a.t("Delete", "删除")).OnClick(func() {
									message := a.t("Delete snippet ", "删除片段 ") + s.Name + "?"
									if references > 0 {
										message = fmt.Sprintf(a.t("Snippet %s is used by %d profiles. Delete it and remove it from them?", "片段 %s 被 %d 个方案引用，删除后会从这些方案中移除。"), s.Name, references)
									}
									a.confirm(message, func() {
										a.saveConfig(func(cfg *core.Config) { cfg.RemoveSnippet(s.ID) })
									})
								})
							})
						})
					})
				}
			})
		})
	})
}

func (a *App) snippetEditorView(c *ui.Context) {
	e := a.snippet
	ui.Column(c).Fill().Gap(10).Children(func() {
		pageToolbar(c).Gap(8).Children(func() {
			ui.PrimaryButton(c, a.t("Save", "保存")).OnClick(func() {
				s, err := e.value()
				if err != nil {
					a.status = err.Error()
					return
				}
				s.UpdatedAt = uint64(time.Now().Unix())
				a.run(func() (string, error) {
					return "", a.manager.Edit(func(cfg *core.Config) error {
						found := false
						for i, v := range cfg.Snippets {
							if v.ID == s.ID {
								cfg.Snippets[i] = s
								found = true
								break
							}
						}
						if !found {
							cfg.Snippets = append(cfg.Snippets, s)
						}
						return nil
					})
				}, func(string) { a.snippet = nil })
			})
			ui.Button(c, a.t("Cancel", "取消")).OnClick(func() { a.snippet = nil })
		})
		pageScroll(c).Children(func() {
			pageContent(c).Children(func() {
				panel(c).Gap(12).Children(func() {
					ui.Row(c).FillWidth().Gap(16).AlignItems(ui.End).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).MaxWidth(320).Gap(6).Children(func() {
							field(c, a.t("Name", "名称"), &e.Snippet.Name)
						})
						ui.Column(c).Width(220).Gap(6).Children(func() {
							field(c, "Key", &e.Snippet.Key)
						})
						ui.Column(c).Width(220).Gap(6).Children(func() {
							ui.Text(c, a.t("Source", "来源")).FontSize(13).FontWeight(500)
							ui.Row(c).Children(func() {
								ui.Segmented(c, &e.Source, a.t("Local", "本地"), a.t("Remote", "远程")).OnChange(func() { e.setSource(e.Source) })
							})
						})
					})
					ui.Divider(c)
					if e.Source == 0 {
						ui.Text(c, a.t("sing-box fragment (JSON)", "sing-box 片段（JSON）"))
						a.jsonTree(c, "snippet-content", &e.Snippet.Content, true, 420)
					} else {
						ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "URL").FontSize(13).FontWeight(500).Tooltip(a.t("The format is detected automatically. Clash subscriptions convert proxies only; other fields go to the snippet hook.", "自动识别格式。Clash 订阅只提取并转换 proxies，其余字段由片段钩子处理。"))
							ui.TextInput(c, &e.Snippet.URL).Grow(1).MinWidth(0).Height(36).Label("URL")
						})
					}
					if e.Source == 1 {
						ui.Divider(c)
						ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
							ui.Text(c, a.t("Headers", "请求头")).FontSize(13).FontWeight(500)
							ui.Spacer(c)
							ui.Button(c, a.t("Add header", "添加请求头")).OnClick(func() { e.Headers = append(e.Headers, &headerRow{}) })
						})
						for _, h := range e.Headers {
							h := h
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								ui.TextInput(c, &h.Key).Width(240).Height(36).Label(a.t("Header", "请求头"))
								ui.TextInput(c, &h.Value).Grow(1).MinWidth(0).Height(36).Label(a.t("Value", "值"))
								deleteButton(c, a.t("Remove", "移除")).OnClick(func() {
									for i, v := range e.Headers {
										if v == h {
											e.Headers = append(e.Headers[:i], e.Headers[i+1:]...)
											break
										}
									}
								})
							})
						}
					}
					ui.Divider(c)
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, a.t("JavaScript hook", "JavaScript 钩子")).FontSize(13).FontWeight(500)
						muted(c, "onSnippet")
						ui.Spacer(c)
						ui.Button(c, a.t("Edit hook", "编辑钩子")).OnClick(func() { a.openSnippetHook(e) })
					})
				})
			})
		})
	})
}

func (a *App) snippetPreviewView(c *ui.Context) {
	ui.Column(c).Fill().Gap(10).Children(func() {
		pageToolbar(c).Children(func() {
			ui.Button(c, a.t("Back", "返回")).OnClick(func() { a.previewID, a.previewLoading = "", false })
			ui.Button(c, a.t("Refresh", "刷新")).Disabled(a.previewLoading).OnClick(func() { a.openSnippetPreview(a.previewID, true) })
			ui.Spacer(c)
			ui.Text(c, a.t("Parsed before the snippet hook runs.", "解析结果在执行片段钩子之前。")).FontSize(12).TextColor(c.Theme().TextMuted)
		})
		pageScroll(c).Children(func() {
			pageContent(c).Gap(12).Children(func() {
				if a.previewLoading {
					panel(c).Children(func() {
						ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
							ui.Spinner(c).Size(16, 16)
							muted(c, a.t("Loading…", "加载中…"))
						})
					})
					return
				}
				if a.previewRaw != "" {
					panel(c).Children(func() {
						ui.Text(c, a.t("Subscription document", "订阅原文")).FontSize(15).FontWeight(600)
						a.jsonTree(c, "preview-raw", &a.previewRaw, false, 280)
					})
				}
				panel(c).Children(func() {
					ui.Text(c, a.t("Converted fragment", "解析结果")).FontSize(15).FontWeight(600)
					a.jsonTree(c, "preview-fragment", &a.previewFragment, false, 320)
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
	a.previewID, a.previewRaw, a.previewFragment, a.previewLoading = id, "", "", true
	a.runTask(func() (any, error) {
		raw, fragment, e := a.manager.SnippetPreview(a.ctx, id, refresh)
		return snippetPreviewTexts{raw, fragment}, e
	}, func(v any, err error) {
		if a.previewID != id {
			return
		}
		a.previewLoading = false
		if err == nil {
			t := v.(snippetPreviewTexts)
			a.previewRaw, a.previewFragment = t.raw, t.fragment
		}
	})
}
