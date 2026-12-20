package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"nsb/gui/desktop"
)

type trafficPoint struct {
	at               time.Time
	down, up, memory float64
	valid            bool
}

func (a *App) recordTraffic(s desktop.Snapshot) {
	if !s.Running || s.Uptime < a.snapshot.Uptime {
		a.history = nil
	}
	if !s.Running || s.SampleTime.IsZero() {
		return
	}
	for len(a.history) > 0 && s.SampleTime.Sub(a.history[0].at) > time.Minute {
		a.history = a.history[1:]
	}
	a.history = append(a.history, trafficPoint{s.SampleTime, s.DownloadRate, s.UploadRate, s.Memory, s.Connections != nil})
}

var downColor, upColor = s.Hex("#319DDD"), s.Hex("#E24970")

func (a *App) chart(memory bool, height float32) {
	grid := s.Palette.Border
	points := a.history
	xs := make([]float32, len(points))
	primary := make([]float32, len(points))
	var upload []float32
	if !memory {
		upload = make([]float32, len(points))
	}
	peak := 1.0
	for _, v := range points {
		if memory {
			peak = max(peak, v.memory)
		} else if v.valid {
			peak = max(peak, v.down, v.up)
		}
	}
	// NaN breaks the path across missing samples.
	gap := float32(math.NaN())
	for i, v := range points {
		xs[i] = 1 - float32(points[len(points)-1].at.Sub(v.at).Seconds()/60)
		switch {
		case memory:
			primary[i] = gap
			if v.memory > 0 {
				primary[i] = float32(v.memory / peak)
			}
		case v.valid:
			primary[i], upload[i] = float32(v.down/peak), float32(v.up/peak)
		default:
			primary[i], upload[i] = gap, gap
		}
	}
	ui.Box().Style(s.Width(s.Fill), s.Height(height)).Draw(func(p *ui.Painter, r ui.Rect) {
		for i := 0; i <= 4; i++ {
			y := r.Y + float32(i)*r.H/4
			p.Line(r.X, y, r.X+r.W, y, 1, grid)
		}
		if len(xs) < 2 {
			return
		}
		r.Y += 3
		r.H -= 4
		if !memory {
			p.StrokePath(chart.Line(r, xs, upload, chart.CurveMonotone), 2, upColor)
		}
		p.StrokePath(chart.Line(r, xs, primary, chart.CurveMonotone), 2, downColor)
	})
}

func (a *App) overviewView() {
	ui.Dynamic(func() {
		snap := a.snap.Get()
		all := array(snap.Connections["connections"])
		tcp, udp := 0, 0
		for _, v := range all {
			network, _ := object(object(v)["metadata"])["network"].(string)
			switch strings.ToLower(network) {
			case "tcp":
				tcp++
			case "udp":
				udp++
			}
		}
		available := snap.Running && snap.Connections != nil
		value := func(ok bool, str string) string {
			if !ok {
				return "—"
			}
			return str
		}
		card := func(title, total, hint string, color s.Color) {
			panel().Style(s.Basis(0), s.Grow(1), s.Padding(16), s.Gap(10)).Children(func() {
				muted(title)
				ui.Text(value(available, total)).Style(s.FontSize(26), s.FontWeight(700))
				ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(color))
					muted(hint)
				})
			})
		}
		pageScroll().Children(func() {
			pageContent().Style(s.Gap(16)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
					hint := a.t("Since core started", "内核启动后累计")
					card(a.t("Total download", "下载总量"), bytesLabel(snap.Connections["downloadTotal"]), hint, downColor)
					card(a.t("Total upload", "上传总量"), bytesLabel(snap.Connections["uploadTotal"]), hint, upColor)
					card(a.t("Active connections", "活动连接"), fmt.Sprint(len(all)), value(available, fmt.Sprintf("TCP %d · UDP %d", tcp, udp)), s.Hex("#22B878"))
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
					panel().Style(s.Basis(0), s.Grow(2)).Children(func() {
						ui.Text(a.t("Live traffic", "实时流量")).Style(s.FontSize(17), s.FontWeight(600))
						muted(a.t("Last 60 seconds", "过去 60 秒"))
						ui.Row().Style(s.Gap(16)).Children(func() {
							ui.Text("↓ " + value(available, bytesLabel(snap.DownloadRate)+"/s")).Style(s.TextColor(downColor))
							ui.Text("↑ " + value(available, bytesLabel(snap.UploadRate)+"/s")).Style(s.TextColor(upColor))
						})
						a.chart(false, 178)
					})
					panel().Style(s.Basis(0), s.Grow(1)).Children(func() {
						ui.Text(a.t("Core memory", "内核内存占用")).Style(s.FontSize(17), s.FontWeight(600))
						ui.Text(value(snap.Memory > 0, bytesLabel(snap.Memory))).Style(s.FontSize(24), s.FontWeight(700))
						a.chart(true, 127)
						row := func(title, v string) {
							ui.Row().Style(s.Width(s.Fill)).Children(func() { muted(title).Style(s.Grow(1)); ui.Text(v) })
						}
						row(a.t("Peak", "内存峰值"), value(snap.PeakMemory > 0, bytesLabel(snap.PeakMemory)))
						row(a.t("Route rules", "路由规则数"), value(snap.Running, fmt.Sprint(snap.RuleCount)))
					})
				})
			})
		})
	})
}
