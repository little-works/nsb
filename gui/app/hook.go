package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"nsb/core"
)

// hookWorkbench is the full-page hook editor: source on top, run results below.
type hookWorkbench struct {
	Kind    string
	ID      string
	Title   string
	Name    string
	Target  *ui.Signal[int]
	Source  *ui.Signal[string]
	Input   *ui.Signal[string]
	Output  *ui.Signal[string]
	Err     string
	LoadErr string
	Logs    []string
	View    *ui.Signal[int]
	Running bool
	Loading bool
	Ran     bool
	Took    time.Duration
	rev     *ui.Signal[int]
}

func newHookWorkbench(kind, id, title, name string, source *ui.Signal[string]) *hookWorkbench {
	return &hookWorkbench{
		Kind: kind, ID: id, Title: title, Name: name, Source: source,
		Target: ui.NewSignal(0), View: ui.NewSignal(0),
		Input: ui.NewSignal(""), Output: ui.NewSignal(""), rev: ui.NewSignal(0),
	}
}

func (wb *hookWorkbench) bump() {
	if wb.rev != nil {
		wb.rev.Set(wb.rev.Peek() + 1)
	}
}

func hookPtr(s string) *string { return &s }

func (a *App) openSnippetHook(e *snippetEditor) {
	a.hook.Set(newHookWorkbench("snippet", e.Snippet.ID, a.t("Snippet hook", "片段钩子"), "onSnippet", e.Hook))
	a.loadHookInput()
}

func (a *App) openProfileHook(e *profileEditor) {
	a.hook.Set(newHookWorkbench("profile", e.Profile.ID, a.t("Profile hook", "方案钩子"), profileHooks[0], e.Hook))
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
	wb := a.hook.Peek()
	if wb == nil {
		return
	}
	wb.Input.Set("")
	wb.Output.Set("")
	wb.Err, wb.LoadErr = "", ""
	wb.Logs, wb.Ran, wb.Running = nil, false, false
	wb.Loading = true
	wb.bump()
	if !a.hookTargetExists(wb.Kind, wb.ID) {
		wb.Loading = false
		wb.LoadErr = a.t("Save the snippet or profile first.", "先保存片段或方案，再运行钩子。")
		wb.bump()
		return
	}
	kind, id := wb.Kind, wb.ID
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		text, err := a.manager.HookInput(a.ctx, kind, id, wb.Name)
		a.window.Update(func() {
			if a.hook.Peek() != wb || a.quitting {
				return
			}
			wb.Loading = false
			if err != nil {
				wb.LoadErr = err.Error()
				wb.bump()
				return
			}
			wb.Input.Set(text)
			wb.bump()
			a.runHook()
		})
	}()
}

// runHook evaluates the current source against the loaded input.
func (a *App) runHook() {
	wb := a.hook.Peek()
	if wb == nil || wb.Input.Peek() == "" || wb.Running {
		return
	}
	source, name, input := "", wb.Name, wb.Input.Peek()
	if wb.Source != nil {
		source = wb.Source.Peek()
	}
	wb.Running = true
	wb.Err = ""
	wb.bump()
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
			if a.hook.Peek() != wb || a.quitting {
				return
			}
			wb.Running = false
			wb.Ran = true
			wb.Took = took
			wb.Output.Set(out)
			wb.Err = runErr
			wb.Logs = logs
			wb.bump()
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

func (a *App) hookView() {
	wb := a.hook.Peek()
	ui.Dynamic(func() {
		wb.rev.Get()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(10)).Children(func() {
			pageToolbar().Children(func() {
				ui.Button(a.t("Back", "返回")).OnClick(func() { a.hook.Set(nil) })
				ui.PrimaryButton(a.t("Run", "运行")).Disabled(wb.Loading || wb.Running || wb.Input.Peek() == "").OnClick(func() { a.runHook() })
				ui.Spacer()
				muted(a.hookStatus(wb))
			})
			pageContent().Style(s.Height(s.Fill), s.Gap(12)).Children(func() {
				if wb.LoadErr != "" {
					panel().Children(func() {
						ui.Text(wb.LoadErr).Style(s.FontSize(13), s.TextColor(s.Palette.Danger))
					})
				}
				panel().Children(func() {
					ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Text(wb.Title).Style(s.FontSize(15), s.FontWeight(600))
						muted(wb.Name)
					})
					if wb.Source == nil {
						muted(a.t("Hook source unavailable.", "钩子内容不可用。"))
						return
					}
					a.codeEditor("hook-source", wb.Source, "js").Style(s.Height(240), s.Width(s.Fill))
				})
				panel().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
					logs := fmt.Sprintf(a.t("Logs %d", "日志 %d"), len(wb.Logs))
					ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
						if wb.Kind == "profile" {
							ui.Segmented(wb.Target, profileHooks...).OnChange(func() {
								wb.Name = profileHooks[wb.Target.Get()]
								wb.bump()
								a.loadHookInput()
							})
						}
						ui.Segmented(wb.View, a.t("Output", "输出"), a.t("Input", "输入"), logs)
					})
					ui.Dynamic(func() {
						wb.rev.Get()
						switch wb.View.Get() {
						case 0:
							switch {
							case wb.Err != "":
								ui.Text(wb.Err).Style(s.FontSize(13), s.TextColor(s.Palette.Danger))
							case !wb.Ran:
								muted(a.t("Press Run to evaluate the hook.", "点击运行执行钩子。"))
							default:
								a.jsonTree("hook-output", wb.Output, false, 0)
							}
						case 1:
							if wb.Input.Peek() == "" {
								muted(a.t("Input is not loaded.", "输入尚未加载。"))
							} else {
								a.jsonTree("hook-input", wb.Input, false, 0)
							}
						default:
							ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Label("Hook logs").Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Padding(10), s.Gap(6)).Children(func() {
									if len(wb.Logs) == 0 {
										muted(a.t("log() printed nothing.", "log() 没有输出。"))
									}
									for _, line := range wb.Logs {
										ui.Text(line).Style(s.FontSize(12))
									}
								})
							})
						}
					})
				})
			})
		})
	})
}
