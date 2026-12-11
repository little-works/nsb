package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"nsb/core"
)

// hookWorkbench is the full-page hook editor: source on top, run results below.
type hookWorkbench struct {
	Kind    string
	ID      string
	Title   string
	Name    string
	Target  int
	Source  *string
	Input   string
	Output  string
	Err     string
	LoadErr string
	Logs    []string
	View    int
	Running bool
	Loading bool
	Ran     bool
	Took    time.Duration
}

func hookPtr(s string) *string { return &s }

func (a *App) openSnippetHook(e *snippetEditor) {
	a.hook = &hookWorkbench{Kind: "snippet", ID: e.Snippet.ID, Title: a.t("Snippet hook", "片段钩子"), Name: "onSnippet", Source: &e.Hook}
	a.loadHookInput()
}

func (a *App) openProfileHook(e *profileEditor) {
	a.hook = &hookWorkbench{Kind: "profile", ID: e.Profile.ID, Title: a.t("Profile hook", "方案钩子"), Name: profileHooks[0], Source: &e.Hook}
	a.loadHookInput()
}

// profileHooks are the profile hook functions the debugger can run.
var profileHooks = []string{"onGenerate", "onFinalize"}

func (a *App) hookTargetExists(kind, id string) bool {
	if kind == "snippet" {
		_, ok := a.snapshot.Config.Snippet(id)
		return ok
	}
	for _, p := range a.snapshot.Config.Profiles {
		if p.ID == id {
			return true
		}
	}
	return false
}

// loadHookInput resolves the hook input once, then runs the current source.
func (a *App) loadHookInput() {
	wb := a.hook
	if wb == nil {
		return
	}
	wb.Input, wb.Output, wb.Err, wb.LoadErr = "", "", "", ""
	wb.Logs, wb.Ran, wb.Running = nil, false, false
	wb.Loading = true
	if !a.hookTargetExists(wb.Kind, wb.ID) {
		wb.Loading = false
		wb.LoadErr = a.t("Save the snippet or profile first.", "先保存片段或方案，再运行钩子。")
		return
	}
	kind, id := wb.Kind, wb.ID
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		text, err := a.manager.HookInput(a.ctx, kind, id, wb.Name)
		a.window.Update(func() {
			if a.hook != wb || a.quitting {
				return
			}
			wb.Loading = false
			if err != nil {
				wb.LoadErr = err.Error()
				return
			}
			wb.Input = text
			a.runHook()
		})
	}()
}

// runHook evaluates the current source against the loaded input.
func (a *App) runHook() {
	wb := a.hook
	if wb == nil || wb.Input == "" || wb.Running {
		return
	}
	source, name, input := "", wb.Name, wb.Input
	if wb.Source != nil {
		source = *wb.Source
	}
	wb.Running = true
	wb.Err = ""
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		logs := []string{}
		ctx := core.WithHookLog(a.ctx, func(line string) { logs = append(logs, strings.Split(line, "\n")...) })
		var obj core.Object
		err := json.Unmarshal([]byte(input), &obj)
		out, runErr := "", ""
		start := time.Now()
		if err != nil {
			runErr = err.Error()
		} else if result, e := core.RunHook(ctx, source, name, obj); e != nil {
			runErr = e.Error()
		} else {
			out = core.Pretty(result)
		}
		took := time.Since(start)
		a.window.Update(func() {
			if a.hook != wb || a.quitting {
				return
			}
			wb.Running = false
			wb.Ran = true
			wb.Took = took
			wb.Output = out
			wb.Err = runErr
			wb.Logs = logs
		})
	}()
}

func (a *App) hookStatus(wb *hookWorkbench) string {
	switch {
	case wb.LoadErr != "":
		return a.t("Input unavailable", "输入不可用")
	case wb.Loading:
		return a.t("Loading input…", "加载输入…")
	case wb.Running:
		return a.t("Running…", "运行中…")
	case !wb.Ran:
		return a.t("Not run yet", "尚未运行")
	case wb.Err != "":
		return fmt.Sprintf(a.t("Failed · %d ms", "失败 · %d ms"), wb.Took.Milliseconds())
	default:
		return fmt.Sprintf(a.t("Done · %d ms", "已完成 · %d ms"), wb.Took.Milliseconds())
	}
}

func (a *App) hookView(c *ui.Context) {
	wb := a.hook
	ui.Column(c).Fill().Gap(10).Children(func() {
		pageToolbar(c).Children(func() {
			ui.Button(c, a.t("Back", "返回")).OnClick(func() { a.hook = nil })
			ui.PrimaryButton(c, a.t("Run", "运行")).Disabled(wb.Loading || wb.Running || wb.Input == "").OnClick(func() { a.runHook() })
			ui.Spacer(c)
			muted(c, a.hookStatus(wb))
		})
		pageContent(c).FillHeight().Gap(12).Children(func() {
			if wb.LoadErr != "" {
				panel(c).Children(func() {
					ui.Text(c, wb.LoadErr).FontSize(13).TextColor(c.Theme().Danger).Wrap()
				})
			}
			panel(c).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, wb.Title).FontSize(15).FontWeight(600)
					muted(c, wb.Name)
				})
				if wb.Source == nil {
					muted(c, a.t("Hook source unavailable.", "钩子内容不可用。"))
					return
				}
				a.codeEditor(c, "hook-source", wb.Source, "js").Height(240).FillWidth()
			})
			panel(c).Grow(1).MinHeight(0).Children(func() {
				logs := fmt.Sprintf(a.t("Logs %d", "日志 %d"), len(wb.Logs))
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					if wb.Kind == "profile" {
						ui.Segmented(c, &wb.Target, profileHooks...).OnChange(func() {
							wb.Name = profileHooks[wb.Target]
							a.loadHookInput()
						})
					}
					ui.Segmented(c, &wb.View, a.t("Output", "输出"), a.t("Input", "输入"), logs)
				})
				switch wb.View {
				case 0:
					switch {
					case wb.Err != "":
						ui.Text(c, wb.Err).FontSize(13).TextColor(c.Theme().Danger).Wrap()
					case !wb.Ran:
						muted(c, a.t("Press Run to evaluate the hook.", "点击运行执行钩子。"))
					default:
						a.jsonTree(c, "hook-output", &wb.Output, false, 0)
					}
				case 1:
					if wb.Input == "" {
						muted(c, a.t("Input is not loaded.", "输入尚未加载。"))
					} else {
						a.jsonTree(c, "hook-input", &wb.Input, false, 0)
					}
				default:
					ui.Scroll(c).Fill().Label("Hook logs").Children(func() {
						ui.Column(c).FillWidth().Padding(10).Gap(6).Children(func() {
							if len(wb.Logs) == 0 {
								muted(c, a.t("log() printed nothing.", "log() 没有输出。"))
							}
							for _, line := range wb.Logs {
								ui.Text(c, line).FontSize(12).Wrap()
							}
						})
					})
				}
			})
		})
	})
}
