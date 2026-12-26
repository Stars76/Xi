package uiapp

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// What moves by itself in the app is drawn in Draw callbacks that say how often they need painting.
// Animations of the view itself (Element.Loop and the like) build the whole page again at the
// display's rate, 144 times a second on many, so nothing that goes on and on may use them.
const (
	dotFPS      = 20 // the breathing status dot
	waterFPS    = 30 // slow water: the eye sees no difference to 60
	livelyFPS   = 60 // rain, encounters and whatever answers the user
	restFPS     = 10 // the main window while the user works in another one
	restPipFPS  = 20 // the floating window then: it is there to be glanced at
	dotBreath   = 1600 * time.Millisecond
	rollingText = "full" // the motion setting that has digits roll
)

// frameCap returns the most frames a second the animations of c's window paint: rest while the user
// works in another window, 0 for no limit in the one in use.
func frameCap(c *ui.Context, rest float32) float32 {
	if c.WindowActive() {
		return 0
	}
	return rest
}

// capped is fps, or limit when that is lower and not 0.
func capped(fps, limit float32) float32 {
	if limit > 0 {
		return min(fps, limit)
	}
	return fps
}

// statusDot is the small dot by the timer's state, which breathes while a round runs.
func statusDot(c *ui.Context, size float32, col ui.Color, running bool, motion string) {
	breathing := running && motion != "off" && !c.Preferences().ReduceMotion
	limit := frameCap(c, restFPS)
	ui.Box(c).Size(size, size).Draw(func(p *ui.Painter, r ui.Rect) {
		alpha := float32(1)
		if breathing {
			t := float32(p.Now().UnixMilli()%dotBreath.Milliseconds()) / float32(dotBreath.Milliseconds())
			alpha = 0.35 + 0.65*ui.Bounce(ui.EaseInOut)(t)
			p.AnimationFrameRate(capped(dotFPS, limit))
		}
		p.Fill(r, col.Alpha(alpha), r.W/2)
	})
}

// rollDigits has the digits of a countdown roll as they change. That repaints them at the display's
// rate for a good part of every second, so only the window in use does it, and only at the liveliest
// motion setting; elsewhere they just change.
func rollDigits(c *ui.Context, digits ui.Element, motion string) ui.Element {
	if motion == rollingText && c.WindowActive() {
		digits.ContentTransition(countdownRoll)
	}
	return digits
}
