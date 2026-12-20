package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestOverviewChartSlopes(t *testing.T) {
	for _, memory := range []bool{false, true} {
		a := &App{}
		for i, v := range []float64{1, 100, 1, 0, 100} {
			a.history = append(a.history, trafficPoint{at: time.Unix(int64(i*10), 0), down: v, memory: v, valid: v > 0})
		}
		view := ui.NewTester(func() { a.chart(memory, 120) }, 360, 120)
		view.Frame()
		img := view.Image()
		hasBlue := func(x int) bool {
			for y := 8; y < 112; y++ {
				c := img.RGBAAt(x, y)
				if int(c.B)-int(c.R) > 75 {
					return true
				}
			}
			return false
		}
		for _, x := range []int{150, 210, 270, 330} {
			if hasBlue(x) != (x < 240) {
				t.Errorf("memory=%t unexpected curve at x=%d", memory, x)
			}
		}
	}
}
