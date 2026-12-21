package app

import (
	"fmt"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func object(v any) map[string]any { o, _ := v.(map[string]any); return o }
func array(v any) []any           { o, _ := v.([]any); return o }
func text(v any) string           { s, _ := v.(string); return s }
func sortedKeys(o map[string]any) []string {
	keys := make([]string, 0, len(o))
	for k := range o {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (a *App) proxyActions() {
	snap := a.proxySnap.Get()
	a.workRev.Get()
	proxies := object(snap.Proxies["proxies"])
	ui.Segmented(a.modeChoice, a.t("Rule", "规则"), a.t("Global", "全局"), a.t("Direct", "直连")).Label(a.t("Routing mode", "路由模式")).Disabled(!snap.Running).OnChange(func() {
		mode := []string{"rule", "global", "direct"}[a.modeChoice.Get()]
		a.run(func() (string, error) { return "", a.manager.Mode(a.ctx, mode) }, nil)
	})
	label := a.t("Test all", "全部测速")
	icon := icons["speed"]
	if a.proxyTestCancel != nil {
		label = a.t("Stop testing", "停止测速")
		icon = icons["stop"]
		muted(fmt.Sprintf("%d / %d", a.proxyTestDone, a.proxyTestTotal))
	}
	textIconButton(icon, label).Disabled(!snap.Running).OnClick(func() {
		if a.proxyTestCancel != nil {
			a.stopProxyTests()
			return
		}
		nodes := []string{}
		for _, name := range sortedKeys(proxies) {
			if _, group := object(proxies[name])["all"]; !group {
				nodes = append(nodes, name)
			}
		}
		a.testProxies(nodes)
	})
}

func (a *App) proxiesView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(16)).Children(func() {
		pageToolbar().Children(func() {
			ui.SearchField(a.proxyFilter).Label(a.t("Search nodes or groups…", "搜索节点或代理组…")).Style(s.Grow(1), s.MinWidth(120), s.MaxWidth(360), s.Height(36))
			ui.Dynamic(func() {
				snap := a.proxySnap.Get()
				proxies := object(snap.Proxies["proxies"])
				groups := a.proxyGroups(proxies)
				ui.Select(a.proxyGroup, groups).Style(s.Width(140), s.Height(36)).Disabled(!snap.Running).Label(a.t("Group navigation", "组导航")).OnChange(func() {
					a.proxyFilter.Set("")
					a.proxyJumpGroup, a.proxyJumpNode = a.proxyGroup.Get(), ""
					a.bumpWork()
				})
				ui.Segmented(a.proxySort, a.t("Original", "原序"), a.t("Name", "名称"), a.t("Latency", "延迟")).Label(a.t("Node order", "节点排序"))
				ui.Checkbox(a.proxyHideInvalid, a.t("Hide failed", "隐藏无效节点"))
			})
		})
		ui.DynamicOn(func() bool { return a.proxySnap.Get().Running }, func(running bool) {
			if !running {
				pageContent().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
					panel().Style(s.Grow(1), s.Justify(s.Center)).Children(func() {
						emptyState(icons["proxies"], a.t("Ready when you are", "准备连接网络"), a.t("Select a profile, then click Restart kernel in the sidebar.", "在「方案」中选择配置，然后点击左下角的「重启内核」。"))
					})
				})
				return
			}
			pageScroll().Style(s.Grow(1), s.Width(s.Fill)).Label(a.t("Proxy groups", "代理分组")).Children(func() {
				ui.Dynamic(func() {
					snap := a.proxySnap.Get()
					a.workRev.Get()
					a.proxyFilter.Get()
					a.proxySort.Get()
					a.proxyHideInvalid.Get()
					proxies := object(snap.Proxies["proxies"])
					width := ui.Current().Size().Get().Width
					columns := proxyColumns(min(width, 1320))
					shown := 0
					pageContent().Style(s.Gap(12)).Children(func() {
						for _, name := range a.proxyGroups(proxies) {
							name := name
							group := object(proxies[name])
							all := array(group["all"])
							members := a.proxyMembers(proxies, name)
							if len(members) == 0 && (len(all) > 0 || strings.TrimSpace(a.proxyFilter.Peek()) != "") {
								continue
							}
							shown++
							panel().Children(func() {
								header := ui.Row().Style(s.Gap(10), s.Align(s.Center))
								if a.proxyJumpGroup == name && a.proxyJumpNode == "" {
									header.ScrollIntoView(ui.ScrollIntoViewOptions{})
									a.proxyJumpGroup = ""
								}
								header.Children(func() {
									ui.Icon(icons["connections"]).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.TextMuted))
									ui.Text(name).Style(s.FontSize(16), s.FontWeight(600))
									count := fmt.Sprint(len(all))
									if len(members) != len(all) {
										count = fmt.Sprintf("%d / %d", len(members), len(all))
									}
									ui.Badge(count)
									ui.Spacer()
									textIconButton(icons["locate"], a.t("Locate current in ", "定位当前：")+name).Disabled(text(group["now"]) == "").OnClick(func() {
										a.proxyFilter.Set("")
										a.proxyJumpGroup, a.proxyJumpNode = name, text(group["now"])
										a.bumpWork()
									})
									textIconButton(icons["speed"], a.t("Test group ", "组测速：")+name).Disabled(a.proxyGroupTesting[name] || len(all) == 0).OnClick(func() {
										nodes := []string{}
										for _, node := range all {
											nodes = append(nodes, text(node))
										}
										a.testGroup(name, nodes)
									})
									if a.proxyGroupTesting[name] {
										muted(a.t("Testing…", "测速中…"))
									}
								})
								if len(all) == 0 {
									muted(a.t("No available nodes in this group.", "此分组暂无可用节点。"))
								}
								ui.Box().Style(s.Columns(s.Repeat(columns, s.Fr(1))), s.Gap(10)).Children(func() {
									for _, node := range members {
										node := node
										selected := text(group["now"]) == node
										bg, border := s.Palette.Surface, s.Palette.Border
										if selected {
											bg = s.Palette.SurfacePressed
											border = s.Palette.Accent
										}
										card := ui.ButtonBase().Style(s.Height(76), s.Padding(12, 14), s.Radius(6), s.BorderWidth(1), s.BorderColor(border), s.Background(bg)).Label(node).OnClick(func() {
											if text(group["type"]) == "Selector" {
												a.run(func() (string, error) { return "", a.manager.SelectProxy(a.ctx, name, node) }, nil)
											}
										})
										if a.proxyJumpGroup == name && a.proxyJumpNode == node {
											card.ScrollIntoView(ui.ScrollIntoViewOptions{})
											a.proxyJumpGroup, a.proxyJumpNode = "", ""
										}
										card.Children(func() {
											ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
												ui.Row().Style(s.Gap(8)).Children(func() {
													ui.Text(node).Style(s.FontWeight(600), s.Grow(1), s.SingleLine(true))
													if selected {
														ui.Icon(icons["check"]).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
													}
												})
												ui.Row().Style(s.Gap(8)).Children(func() {
													kind := text(object(proxies[node])["type"])
													if kind == "" {
														kind = a.t("Proxy", "代理节点")
													}
													muted(kind).Style(s.Grow(1))
													delay, tested := a.delays[node]
													if a.proxyTesting[node] {
														muted(a.t("Testing…", "测速中…"))
													} else if tested {
														if delay > 0 {
															ui.Textf("%d ms", delay).Style(s.FontSize(12), s.TextColor(s.Palette.Success))
														} else {
															ui.Text(a.t("Failed", "失败")).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
														}
													}
													textIconButton(icons["speed"], a.t("Test ", "测速：")+node).Style(s.Width(24), s.Height(24)).Disabled(a.proxyTesting[node]).OnClick(func() { a.testProxy(node) })
												})
											})
										})
									}
								})
							})
						}
						if shown == 0 {
							emptyState(icons["proxies"], a.t("No matching nodes", "没有匹配的节点"), a.t("Try another search or update your subscription.", "试试其他关键词，或更新你的方案。"))
						}
					})
				})
			})
		})
	})
}

func (a *App) logsView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(16)).Children(func() {
		pageContent().Style(s.Padding(0, 28), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
				ui.SearchField(a.logFilter).Label(a.t("Filter logs", "筛选日志")).Style(s.Width(360), s.MaxWidth(420), s.Height(36))
				ui.Spacer()
				ui.Button(a.t("Clear", "清空")).Style(s.Height(36)).Disabled(func() bool { return a.logs.Get() == "" }).OnClick(func() {
					if err := a.manager.ClearLogs(); err != nil {
						a.status.Set(err.Error())
						return
					}
					a.snapshot.Logs = ""
					a.publish()
				})
			})
			ui.Row().Style(s.Gap(14), s.Wrap(true)).Children(func() {
				muted(a.t("Level", "级别"))
				for i, name := range logLevelNames {
					ui.Checkbox(a.logLevels[i], name)
				}
			})
		})
		pageContent().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			panel().Style(s.Grow(1), s.MinHeight(0), s.Padding(1), s.Gap(0)).Label("Log panel").Children(func() {
				ui.Dynamic(func() {
					selected := logSelection{}
					for i := range a.logLevels {
						selected[i] = a.logLevels[i].Get()
					}
					lines := filterLogs(a.logs.Get(), a.logFilter.Get(), selected)
					if len(lines) == 0 {
						ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.Center)).Children(func() {
							emptyState(icons["logs"], a.t("No matching logs", "暂无匹配的日志"), a.t("Change your filter or wait for kernel output.", "调整筛选条件，或等待内核输出日志。"))
						})
						return
					}
					pageScroll().Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Padding(16, 18), s.Gap(5)).Selectable().Children(func() {
							for _, line := range lines {
								color := s.Palette.TextMuted
								switch line.level {
								case "INFO":
									color = s.Palette.Accent
								case "WARN":
									color = s.Palette.Warning
								case "ERROR", "FATAL":
									color = s.Palette.Danger
								}
								ui.Text(line.text).Style(s.Font("Consolas"), s.FontSize(14), s.TextColor(color))
							}
						})
					})
				})
			})
		})
	})
}

func (a *App) connectionsView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(16)).Children(func() {
		pageToolbar().Children(func() {
			ui.SearchField(a.connectionFilter).Label(a.t("Search host, process or proxy…", "搜索域名、进程或代理链…")).Style(s.Width(360), s.MaxWidth(420), s.Height(36))
			ui.Spacer()
			ui.Badge(func() string {
				all := array(a.connSnap.Get().Connections["connections"])
				return fmt.Sprintf(a.t("%d active", "%d 个连接"), len(all))
			})
			ui.Button(a.t("Close all", "关闭全部")).Style(s.Height(36)).Disabled(func() bool {
				snap := a.connSnap.Get()
				all := array(snap.Connections["connections"])
				return !snap.Running || len(all) == 0
			}).OnClick(func() { a.run(func() (string, error) { return "", a.manager.CloseConnection(a.ctx, "") }, nil) })
		})
		ui.Dynamic(func() {
			snap := a.connSnap.Get()
			filter := a.connectionFilter.Get()
			all := array(snap.Connections["connections"])
			connections := []map[string]any{}
			for _, v := range all {
				conn := object(v)
				if filter == "" || strings.Contains(strings.ToLower(fmt.Sprint(conn)), strings.ToLower(filter)) {
					connections = append(connections, conn)
				}
			}
			pageContent().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
				panel().Style(s.Grow(1), s.MinHeight(0), s.Padding(1), s.Gap(0)).Children(func() {
					if len(connections) == 0 {
						ui.Column().Style(s.Grow(1), s.Justify(s.Center)).Children(func() {
							emptyState(icons["connections"], a.t("No active connections", "暂无活动连接"), a.t("Connections will appear here as traffic passes through sing-box.", "网络流量经过 sing-box 时，连接信息将在这里显示。"))
						})
						return
					}
					cols := []ui.TableColumn{{Title: a.t("Destination", "目标地址"), MinWidth: 170}, {Title: a.t("Process", "进程"), Width: 110}, {Title: a.t("Proxy chain", "代理链"), Width: 130}, {Title: a.t("Upload", "上传"), Width: 80}, {Title: a.t("Download", "下载"), Width: 80}, {Title: "", Width: 64}}
					ui.Table(connections, func(conn map[string]any) string { return text(conn["id"]) }, cols, func(conn map[string]any, col int) {
						meta := object(conn["metadata"])
						id := text(conn["id"])
						switch col {
						case 0:
							host := text(meta["host"])
							if host == "" {
								host = text(meta["destinationIP"])
							}
							ui.Column().Style(s.Gap(2)).Children(func() {
								ui.Text(host).Style(s.FontSize(13), s.SingleLine(true))
								muted(text(meta["network"]) + " · " + text(meta["destinationPort"]))
							})
						case 1:
							ui.Text(text(meta["process"])).Style(s.FontSize(12), s.SingleLine(true))
						case 2:
							chains := []string{}
							for _, v := range array(conn["chains"]) {
								chains = append(chains, text(v))
							}
							ui.Text(strings.Join(chains, " → ")).Style(s.FontSize(12), s.SingleLine(true))
						case 3:
							muted(bytesLabel(conn["upload"]))
						case 4:
							muted(bytesLabel(conn["download"]))
						case 5:
							ui.Button(a.t("Close", "关闭")).Style(s.FontSize(11), s.Padding(4, 8)).OnClick(func() { a.run(func() (string, error) { return "", a.manager.CloseConnection(a.ctx, id) }, nil) })
						}
					}).Style(s.Width(s.Fill), s.Height(s.Fill)).Label("Connections table")
				})
			})
		})
	})
}
