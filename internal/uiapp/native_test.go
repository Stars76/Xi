package uiapp

import (
	"image/color"
	"math"
	"testing"

	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestHairlinesAreEquallyThick(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2} {
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Fill().Background(ui.Hex("#FFFFFF")).Children(func() {
				for i := range 12 {
					ui.Box(c).Height(9 + float32(i%4)*0.3)
					hairline(c, ui.Hex("#000000")).FillWidth()
				}
			})
		}, 40, 200)
		tt.SetScale(scale)
		tt.Frame()
		img := tt.Image()
		x := img.Bounds().Dx() / 2
		var lines []int
		for y := range img.Bounds().Dy() {
			if img.RGBAAt(x, y) == (color.RGBA{255, 255, 255, 255}) {
				continue
			}
			if y > 0 && img.RGBAAt(x, y-1) != (color.RGBA{255, 255, 255, 255}) {
				lines[len(lines)-1]++
			} else {
				lines = append(lines, 1)
			}
		}
		if len(lines) != 12 {
			t.Fatalf("at %g there are %d lines, want 12", scale, len(lines))
		}
		for _, n := range lines {
			if n != int(math.Round(float64(scale))) {
				t.Errorf("at %g the lines are %v pixels thick", scale, lines)
				break
			}
		}
	}
}

func TestTaskbarProgress(t *testing.T) {
	const min25 = 25 * 60
	for _, tc := range []struct {
		name string
		t    timer.TimerView
		want mygo.ProgressBar
	}{
		{"idle", timer.TimerView{TotalSec: min25, LeftSec: min25, Idle: true}, mygo.ProgressBar{}},
		{"started", timer.TimerView{TotalSec: min25, LeftSec: min25, Running: true}, mygo.ProgressBar{State: mygo.ProgressNormal}},
		{"half", timer.TimerView{TotalSec: min25, LeftSec: min25 / 2, Running: true}, mygo.ProgressBar{State: mygo.ProgressNormal, Value: 0.5}},
		{"a second later", timer.TimerView{TotalSec: min25, LeftSec: min25/2 - 1, Running: true}, mygo.ProgressBar{State: mygo.ProgressNormal, Value: 0.5}},
		{"paused", timer.TimerView{TotalSec: min25, LeftSec: min25 / 5, Paused: true}, mygo.ProgressBar{State: mygo.ProgressPaused, Value: 0.8}},
	} {
		if got := taskbarProgress(tc.t); got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
