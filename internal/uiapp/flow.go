package uiapp

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// Pure horizontal water-ripple character ramp (zero noisy brackets/circles/vertical glyphs).
var seaRunes = []string{" ", "·", "·", "~", "~", "≈", "≈", "≋"}

var (
	seaLightColors   = []ui.Color{ui.Hex("#eaf5ff"), ui.Hex("#c9e8ff"), ui.Hex("#93d3ff"), ui.Hex("#4dabff"), ui.Hex("#1877e0"), ui.Hex("#0b4f96"), ui.Hex("#062f5c")}
	seaLightHCColors = []ui.Color{ui.Hex("#f4faff"), ui.Hex("#dcefff"), ui.Hex("#b7e0ff"), ui.Hex("#7cc0ff"), ui.Hex("#3d9dff"), ui.Hex("#1a63c4"), ui.Hex("#0b3f7e")}
	seaDarkColors    = []ui.Color{ui.Hex("#18293D"), ui.Hex("#1D3754"), ui.Hex("#234A74"), ui.Hex("#2B629D"), ui.Hex("#3780CC"), ui.Hex("#52A1F0"), ui.Hex("#84C5FF")}
	seaDarkHCColors  = []ui.Color{ui.Hex("#1D324B"), ui.Hex("#254569"), ui.Hex("#2E5E91"), ui.Hex("#3B7BC0"), ui.Hex("#549DF0"), ui.Hex("#7BC0FF"), ui.Hex("#B3DCFF")}
)

// SeaState retains smooth water-level easing and glyph cache across frames.
type SeaState struct {
	mu          sync.Mutex
	levelShown  float64
	hasLevel    bool
	levelAt     time.Time // when levelShown was last eased towards the level asked for
	wavePhase   float64
	moodClock   float64 // seconds of animated time; drives the slow drift between sea moods
	moodCur     seaMood // the mood the water is in right now, eased towards what the weather asks for
	moodInit    bool
	lastPaintAt time.Time
	cachedSize  int
	glyphs      [][]ui.Glyph
	ascents     []float32
	advances    []float32

	ribbonGlyphs   [][]ui.Glyph
	ribbonAscents  []float32
	ribbonAdvances []float32
	ribbonPhase    float64
	ribbonAt       time.Time // when ribbonPhase last moved on

	taskPulseAt time.Time // when a task was last checked off, for the ribbon
}

func NewSeaState() *SeaState {
	return &SeaState{
		levelShown:  1.0,
		wavePhase:   1.5,
		ribbonPhase: 1.4,
	}
}

func (s *SeaState) ensureGlyphs(cell int) {
	px := max(8, int(math.Round(float64(cell)*0.92)))
	if s.cachedSize == px && len(s.glyphs) == len(seaRunes) {
		return
	}
	s.cachedSize = px
	f := ui.Font{Family: FontMono, Size: float32(px)}
	ascent := f.Metrics().Ascent
	s.glyphs = make([][]ui.Glyph, len(seaRunes))
	s.ascents = make([]float32, len(seaRunes))
	s.advances = make([]float32, len(seaRunes))
	for i, sym := range seaRunes {
		gs := ui.Shape(sym, f)
		var adv float32
		for _, g := range gs {
			adv += g.Advance
		}
		s.glyphs[i] = gs
		s.ascents[i] = ascent
		s.advances[i] = adv
	}
}

// maxStep is the longest time one frame may move the water on by. Frames are further apart than that
// only after the window was hidden, and the water goes on from where it was.
const maxStep = 0.25

// step returns the seconds of animated time between the frames painted at last and now.
func step(last, now time.Time) float64 {
	if last.IsZero() {
		return 0
	}
	return math.Max(0, math.Min(maxStep, now.Sub(last).Seconds()))
}

// The body of the sea is built from three glyphs only, light to heavy. Depth is carried by the
// weight of the glyph itself and its colour — never by a fill, a stroke or random gaps.
// The values index seaRunes: ~, ≈, ≋.
var seaBodyGlyphs = [3]int{3, 5, 7}

// seaSurfaceH is the wave height at which the first glyph appears. Nothing is drawn above it,
// so the top row of ~ is the waterline.
const seaSurfaceH = 0.42

// seaMood is one character of the same continuous wave: how wide (K), how tall (Amp), how fast (Speed).
type seaMood struct{ K, Amp, Speed float64 }

// The weather decides how the sea moves. Each weather has a small set of moods the water drifts
// between, so rain, storm, fog and snow are states of the sea itself and not effects laid over it.
var (
	moodFamiliar = seaMood{K: 4.2, Amp: 0.14, Speed: 1.0}   // the everyday swell
	moodCalm     = seaMood{K: 3.2, Amp: 0.09, Speed: 0.6}   // calm
	moodRollers  = seaMood{K: 2.6, Amp: 0.17, Speed: 0.85}  // long rollers
	moodFine     = seaMood{K: 5.6, Amp: 0.11, Speed: 1.15}  // fine, quicker waves
	moodChop     = seaMood{K: 6.4, Amp: 0.13, Speed: 1.3}   // rain-beaten chop
	moodStorm    = seaMood{K: 2.4, Amp: 0.22, Speed: 1.4}   // storm rollers
	moodSurge    = seaMood{K: 3.6, Amp: 0.19, Speed: 1.55}  // storm surge
	moodStill    = seaMood{K: 3.0, Amp: 0.06, Speed: 0.45}  // near-still water under fog
	moodHush     = seaMood{K: 3.0, Amp: 0.08, Speed: 0.5}   // slow, quiet snow sea
	seaMoodSets  = map[string][]seaMood{
		"clear": {moodFamiliar, moodCalm, moodRollers},
		"rain":  {moodFine, moodChop},
		"storm": {moodStorm, moodSurge},
		"fog":   {moodStill, moodCalm},
		"snow":  {moodHush, moodCalm},
	}
	// How often a broad swell crosses the surface, in seconds (0 = never).
	seaSwellEvery = map[string]float64{"clear": 240, "rain": 150, "storm": 70}
)

const (
	seaMoodHold  = 90.0 // seconds per mood (roughly half held, half gliding to the next)
	seaSwellPass = 26.0 // a swell takes this long to cross
	seaMoodEase  = 7.0  // seconds for the water to settle into a new mood, e.g. when the weather turns
)

func smoothstep01(x float64) float64 {
	x = math.Max(0, math.Min(1, x))
	return x * x * (3 - 2*x)
}

func seaWeatherKey(weather string) string {
	if _, ok := seaMoodSets[weather]; ok {
		return weather
	}
	return "clear"
}

// seaMoodFor blends the two moods the given weather is between at clock (seconds of animated time).
func seaMoodFor(weather string, clock float64) seaMood {
	set := seaMoodSets[seaWeatherKey(weather)]
	ph := clock / seaMoodHold
	i := int(math.Floor(ph))
	a, b := set[i%len(set)], set[(i+1)%len(set)]
	f := smoothstep01((ph - math.Floor(ph) - 0.45) / 0.55)
	return seaMood{a.K + (b.K-a.K)*f, a.Amp + (b.Amp-a.Amp)*f, a.Speed + (b.Speed-a.Speed)*f}
}

// seaSwellAt returns the centre (0..1 across the width, may be off-screen) and strength (0..1)
// of the occasional broad swell at clock.
func seaSwellAt(weather string, clock float64) (centre, strength float64) {
	every := seaSwellEvery[seaWeatherKey(weather)]
	if every <= 0 {
		return 0, 0
	}
	tIn := math.Mod(clock, every) - (every - seaSwellPass - 10)
	if tIn < 0 || tIn > seaSwellPass {
		return 0, 0
	}
	f := tIn / seaSwellPass
	return -0.3 + f*1.6, smoothstep01(f/0.25) * smoothstep01((1-f)/0.25)
}

// seaLift is how much the passing swell raises the wave height at xNorm.
func seaLift(xNorm, swellU, swellAmt float64) float64 {
	if swellAmt <= 0 {
		return 0
	}
	du := (xNorm - swellU) / 0.24
	return 0.086 * swellAmt * math.Exp(-du*du)
}

type SeaView struct {
	RemainRatio  float64
	RemainSec    int
	Running      bool
	Paused       bool
	Idle         bool
	Motion       string
	HighContrast bool
	Dark         bool
	ReduceMotion bool
	Weather      string // clear | rain | snow | storm | fog: how the water moves; empty is clear
	// For the tide ribbon alone, the sea answers to nothing:
	PointerX  float32 // in the box, from its left edge
	PointerIn bool
	Now       time.Time // for the swell that runs through it as a task is checked off

	MaxFPS float32 // the most frames a second to paint, 0 = as many as the motion needs
	Shore  float32 // how much of a tide ribbon's left end stays dry, for a text there
	Sky    float32 // how much of the sea's top stays free of water, for the title bar there
	Dry    *dryPlace
}

// seaLevel is how high the water stands with so much of the time left, 1 being all of it. It falls to
// nothing with the time, and stays below the top, where the title and the buttons are.
func seaLevel(remain float64) float64 {
	const even, full = 0.6, 0.8 // up to even the water stands as high as the time left
	remain = math.Max(0, math.Min(1, remain))
	return math.Min(remain, even+(remain-even)*(full-even)/(1-even))
}

// dryPlace is the text that stands in the sea: the water leaves dryGap free around it, and comes back over
// dryReach.
type dryPlace struct {
	boxes []func() []ui.Rect // asked when the sea is painted, as it is built before what lies over it
}

const dryGap, dryReach = 2, 3

// hold has the water stay away from the line of text el.
func (d *dryPlace) hold(el ui.Element) {
	d.boxes = append(d.boxes, func() []ui.Rect { return []ui.Rect{el.LayoutBounds()} })
}

// holdDigits has the water follow the shape of the digits el, which say text and are large enough for that.
func (d *dryPlace) holdDigits(el ui.Element, text string, size countdown) {
	d.boxes = append(d.boxes, func() []ui.Rect { return size.shape(el.LayoutBounds(), text) })
}

// water returns how much there is, from 0 to 1, of a glyph of the water in the middle of x, y that reaches
// halfW to the sides and halfH up and down, in a sea at r.
func (d *dryPlace) water(r ui.Rect, halfW, halfH float64) func(x, y float64) float64 {
	type place struct{ x0, y0, x1, y1 float64 }
	var boxes []place
	all := place{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)} // the rest of the sea need not ask each
	if d != nil {
		for _, some := range d.boxes {
			for _, b := range some() {
				if b.W <= 0 {
					continue
				}
				x, y := float64(b.X-r.X), float64(b.Y-r.Y)
				q := place{x - halfW, y - halfH, x + float64(b.W) + halfW, y + float64(b.H) + halfH}
				boxes = append(boxes, q)
				all = place{min(all.x0, q.x0), min(all.y0, q.y0), max(all.x1, q.x1), max(all.y1, q.y1)}
			}
		}
	}
	const far = dryGap + dryReach
	return func(x, y float64) float64 {
		if x < all.x0-far || x > all.x1+far || y < all.y0-far || y > all.y1+far {
			return 1
		}
		near := float64(far * far)
		for _, b := range boxes {
			dx, dy := max(0, b.x0-x, x-b.x1), max(0, b.y0-y, y-b.y1)
			near = min(near, dx*dx+dy*dy)
		}
		return smoothstep01((math.Sqrt(near) - dryGap) / dryReach)
	}
}

func (s *SeaState) Draw(c *ui.Context, box ui.Element, v SeaView) {
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		w := float64(r.W)
		h := float64(r.H)
		if w <= 1 || h <= 1 {
			return
		}
		remain := seaLevel(v.RemainRatio)

		// Keep a gentle living breath when idle (so the waves never feel frozen);
		// only pause motion when explicitly paused, reduced-motion, or motion == "off".
		still := v.Motion == "off" || v.ReduceMotion || v.Paused

		paintNow := p.Now()
		s.mu.Lock()
		if !s.hasLevel {
			s.levelShown = remain
			s.hasLevel = true
		} else {
			rate := 0.07 // of the way, in a 60th of a second
			if v.Running {
				rate = 0.12
			}
			dt := paintNow.Sub(s.levelAt).Seconds()
			if dt <= 0 || dt > maxStep {
				dt = 1.0 / 60 // the first frame in a while: the level begins to move now
			}
			s.levelShown += (remain - s.levelShown) * (1 - math.Pow(1-rate, dt*60))
			if math.Abs(remain-s.levelShown) < 0.0015 {
				s.levelShown = remain
			}
		}
		s.levelAt = paintNow
		if !still {
			speed := 0.36 // calm living breath when idle
			if v.Running {
				speed = 1.0 // to the end: the last minute is no reason to hurry
			}
			if v.Motion == "calm" {
				speed *= 0.52
			}
			if dt := step(s.lastPaintAt, paintNow); dt > 0 {
				// The phase is integrated, so a mood's change of speed never makes the water jump.
				s.wavePhase += dt * speed * s.moodCur.Speed
				s.moodClock += dt
				// Ease into whatever the weather now asks of the sea.
				want := seaMoodFor(v.Weather, s.moodClock)
				k := 1 - math.Exp(-dt/seaMoodEase)
				s.moodCur.K += (want.K - s.moodCur.K) * k
				s.moodCur.Amp += (want.Amp - s.moodCur.Amp) * k
				s.moodCur.Speed += (want.Speed - s.moodCur.Speed) * k
			}
			s.lastPaintAt = paintNow
		} else {
			s.lastPaintAt = time.Time{}
		}
		if !s.moodInit {
			s.moodCur = seaMoodFor(v.Weather, s.moodClock)
			s.moodInit = true
		}
		tt := s.wavePhase
		mood := s.moodCur
		swellU, swellAmt := seaSwellAt(v.Weather, s.moodClock)
		levelShown := s.levelShown

		compact := w < 460 || h < 480
		maxCells := 2300.0
		maxCell := 18.0
		if compact {
			maxCells = 820.0
			maxCell = 14.0
		}
		ideal := math.Sqrt((w * h) / maxCells)
		cell := int(math.Max(9, math.Min(maxCell, math.Round(ideal))))
		cols := max(1, int(math.Ceil(w/float64(cell))))
		rows := max(1, int(math.Ceil(h/float64(cell))))
		s.ensureGlyphs(cell)
		glyphs := s.glyphs
		ascents := s.ascents
		advances := s.advances
		s.mu.Unlock()

		colors := seaLightColors
		if v.Dark {
			if v.HighContrast {
				colors = seaDarkHCColors
			} else {
				colors = seaDarkColors
			}
		} else if v.HighContrast {
			colors = seaLightHCColors
		}

		wl := 1.0 - levelShown

		cellF := float64(cell)
		half := cellF / 2.0
		fog := v.Weather == "fog"
		water := v.Dry.water(r, cellF*0.3, cellF*0.2)
		for row := 0; row < rows; row++ {
			y := float64(row)*cellF + half
			vv := y / h
			// Fast-skip empty rows well above the wave crest
			if vv < wl-0.58 {
				continue
			}
			rowBase := (vv-wl)*1.15 + 0.42 + 0.10*math.Sin(vv*3.4+tt*0.9)
			if rowBase+mood.Amp+0.30 < seaSurfaceH {
				continue // whole row is above the waterline
			}
			rowPhase := vv*1.5 - tt*1.3
			rowShift := math.Mod(float64(row)*0.37, 1.0) * cellF
			for col := -1; col <= cols; col++ {
				x := float64(col)*cellF + half + rowShift
				if x < -cellF*0.5 || x > w+cellF*0.5 {
					continue
				}
				uu := x / w
				waveSin := math.Sin(uu*mood.K + rowPhase)
				H := rowBase + mood.Amp*waveSin + seaLift(uu, swellU, swellAmt) // the passing swell lifts the surface locally
				// Nothing above the waterline, and no gaps below it: every cell under the surface
				// carries a glyph, so the water is one continuous field of characters.
				if H < seaSurfaceH {
					continue
				}
				if H > 1 {
					H = 1
				}
				yOff := waveSin * cellF * 0.16
				left := water(x, y+yOff+cellF*0.13) // the glyphs show a little below the middle of their cells
				if v.Sky > 0 {
					left *= smoothstep01((y - float64(v.Sky)) / 48)
				}
				if left < 0.03 {
					continue
				}
				depth := (H - seaSurfaceH) / (1 - seaSurfaceH) // 0 at the waterline .. 1 in deep water
				idx := seaBodyGlyphs[min(2, int(depth*3))]
				ci := min(len(colors)-1, 2+int(math.Round(depth*float64(len(colors)-3))))
				alpha := 0.50 + 0.48*depth
				col := colors[ci]
				if fog {
					// Fog is told by the water itself: the surface thins out into the mist.
					alpha *= 0.30 + 0.70*smoothstep01(depth/0.45)
				}
				if v.HighContrast {
					alpha = math.Min(1, alpha+0.22)
				}
				if alpha > 1 {
					alpha = 1
				}
				alpha = math.Round(alpha*left*16) / 16
				gx := r.X + float32(x) - advances[idx]/2
				gy := r.Y + float32(y-half+yOff) + ascents[idx] + float32(cellF-float64(ascents[idx]))*0.18
				p.Glyphs(glyphs[idx], gx, gy, col.Alpha(float32(alpha)))
			}
		}

		// Nothing else is painted: no weather, no light, no effects.
		if !still || math.Abs(remain-levelShown) >= 0.0015 {
			p.AnimationFrameRate(capped(waterFPS, v.MaxFPS))
		}
	})
}

// The Today tide ribbon uses the same three glyphs as the sea, at a smaller size.
var ribbonRunes = []string{"~", "≈", "≋"}

func (s *SeaState) ensureRibbonGlyphs() {
	if len(s.ribbonGlyphs) == len(ribbonRunes) {
		return
	}
	f := ui.Font{Family: FontMono, Size: 12}
	ascent := f.Metrics().Ascent
	s.ribbonGlyphs = make([][]ui.Glyph, len(ribbonRunes))
	s.ribbonAscents = make([]float32, len(ribbonRunes))
	s.ribbonAdvances = make([]float32, len(ribbonRunes))
	for i, sym := range ribbonRunes {
		gs := ui.Shape(sym, f)
		var adv float32
		for _, g := range gs {
			adv += g.Advance
		}
		s.ribbonGlyphs[i] = gs
		s.ribbonAscents[i] = ascent
		s.ribbonAdvances[i] = adv
	}
}

// DrawTideRibbon draws the Today header's tide ribbon as a miniature of the Focus Clock sea:
// the same three glyphs (~ ≈ ≋), filled continuously in three rows, the same wave and the same
// slow drift between moods. Like the sea it is glyphs only — no tint, no glow, no strokes.
// The water stands full while idle and drains with the round's remaining time.
func (s *SeaState) DrawTideRibbon(c *ui.Context, box ui.Element, v SeaView) {
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		w := float64(r.W)
		h := float64(r.H)
		if w <= 16 || h <= 8 {
			return
		}
		now := v.Now
		if now.IsZero() {
			now = time.Now()
		}

		s.mu.Lock()
		s.ensureRibbonGlyphs()
		glyphs := s.ribbonGlyphs
		ascents := s.ribbonAscents
		advances := s.ribbonAdvances
		pulseAt := s.taskPulseAt
		tt, phaseAt := s.ribbonPhase, s.ribbonAt
		s.mu.Unlock()

		// Task-completion sweep: a swell that runs left to right once
		pulseActive := false
		pulseU := -1.0
		pulseStrength := 0.0
		if !pulseAt.IsZero() && !v.ReduceMotion && v.Motion != "off" {
			elapsed := now.Sub(pulseAt).Seconds()
			const pulseDur = 1.05
			if elapsed >= 0 && elapsed < pulseDur {
				frac := elapsed / pulseDur
				ease := 1 - (1-frac)*(1-frac)
				pulseActive = true
				pulseU = ease*1.16 - 0.08
				pulseStrength = math.Sin(frac * math.Pi)
			}
		}

		// Motion pacing: slow breathing when idle, steady flow while a round runs, still when paused
		staticMode := v.ReduceMotion || v.Motion == "off"
		animate := !staticMode && (v.Running || pulseActive || v.PointerIn || !v.Paused)
		mood := moodFamiliar
		if animate {
			mood = seaMoodFor("clear", float64(p.Now().UnixNano())/1e9)
			speed := 0.24
			if v.Running {
				speed = 0.85
				if v.RemainSec > 0 && v.RemainSec <= 60 {
					speed = 1.35
				}
			} else if v.Paused {
				speed = 0.0
			}
			if v.Motion == "calm" {
				speed *= 0.5
			}
			// The phase is integrated, as the sea's is: the water neither jumps when a round starts or
			// ends nor loses its place while it is paused.
			tt += step(phaseAt, p.Now()) * speed
			s.mu.Lock()
			s.ribbonPhase, s.ribbonAt = tt, p.Now()
			s.mu.Unlock()
		}

		colors := seaLightColors
		if v.Dark {
			colors = seaDarkColors
			if v.HighContrast {
				colors = seaDarkHCColors
			}
		} else if v.HighContrast {
			colors = seaLightHCColors
		}

		// Water level: full while idle, draining with the remaining time of a round.
		wl := 0.0
		if v.Running || v.Paused {
			wl = 1.0 - math.Max(0, math.Min(1, v.RemainRatio))
		}

		const rows = 3
		const cellX = 11.0
		rowH := h / rows
		cols := int(math.Ceil(w/cellX)) + 1
		pxLocal := float64(v.PointerX)

		for row := 0; row < rows; row++ {
			vv := (float64(row) + 0.5) / rows
			baseY := (float64(row) + 0.5) * rowH
			rowShift := math.Mod(float64(row)*0.37, 1.0) * cellX
			for col := -1; col <= cols; col++ {
				x := float64(col)*cellX + rowShift
				if x < 4 || x > w-4 {
					continue
				}
				u := x / w

				// Soft fade into the card's rounded corners
				edgeFade := 1.0
				if u < 0.05 {
					edgeFade = u / 0.05
				} else if u > 0.95 {
					edgeFade = (1.0 - u) / 0.05
				}
				if v.Shore > 0 {
					edgeFade *= smoothstep01((x - float64(v.Shore)) / 40)
				}

				// The ribbon is far wider than it is tall, so the wave repeats a few times across it.
				waveSin := math.Sin(u*mood.K*2.4 + vv*1.5 - tt*1.3)
				H := (vv-wl)*0.62 + 0.40 + 0.10*(mood.Amp/0.14)*waveSin

				// Pointer lift and completion sweep raise the water locally
				if v.PointerIn {
					if dx := math.Abs(x - pxLocal); dx < 68 {
						f := 1.0 - dx/68.0
						H += 0.16 * f * f
					}
				}
				sweep := 0.0
				if pulseActive {
					du := u - pulseU
					sweep = math.Exp(-(du*du)/(2*0.085*0.085)) * pulseStrength
					H += 0.22 * sweep
				}

				if H < seaSurfaceH {
					continue
				}
				if H > 1 {
					H = 1
				}
				depth := (H - seaSurfaceH) / (1 - seaSurfaceH)
				idx := min(2, int(depth*3))
				// One step lighter than the full sea: this is a quiet strip under a header, not a stage.
				ci := min(len(colors)-2, 2+int(math.Round(depth*float64(len(colors)-4))))
				alpha := (0.46 + 0.40*depth + 0.25*sweep) * edgeFade
				if v.HighContrast {
					alpha *= 1.2
				}
				if alpha > 1 {
					alpha = 1
				}
				if alpha < 0.04 {
					continue
				}
				gx := r.X + float32(x) - advances[idx]/2
				gy := r.Y + float32(baseY+waveSin*1.4-sweep*1.8) + ascents[idx]*0.36
				p.Glyphs(glyphs[idx], gx, gy, colors[ci].Alpha(float32(alpha)))
			}
		}

		if animate {
			fps := float32(20)
			switch {
			case pulseActive || v.PointerIn:
				fps = livelyFPS
			case v.Running && v.Motion == "calm":
				fps = 24
			case v.Running:
				fps = waterFPS
			}
			p.AnimationFrameRate(capped(fps, v.MaxFPS))
		}
	})
}

// PulseTaskWave has a swell run through the tide ribbon, as a task is checked off.
func (s *SeaState) PulseTaskWave(now time.Time) {
	s.mu.Lock()
	s.taskPulseAt = now
	s.mu.Unlock()
}

// DrawCalmWave draws serene static ASCII wave ripples for empty states (zero animation cost).
func (s *SeaState) DrawCalmWave(p *ui.Painter, r ui.Rect, dark bool) {
	w := float64(r.W)
	h := float64(r.H)
	if w <= 20 || h <= 10 {
		return
	}
	cell := 13
	s.mu.Lock()
	s.ensureGlyphs(cell)
	glyphs := s.glyphs
	ascents := s.ascents
	advances := s.advances
	s.mu.Unlock()

	colors := seaLightColors
	if dark {
		colors = seaDarkColors
	}
	cols := max(1, int(math.Ceil(w/float64(cell))))
	rows := min(4, max(1, int(math.Ceil(h/float64(cell)))))
	cellF := float64(cell)
	half := cellF / 2.0
	n := len(seaRunes) - 1

	for row := 0; row < rows; row++ {
		y := float64(row)*cellF + half
		vv := float64(row+1) / float64(rows+1)
		for col := 0; col < cols; col++ {
			x := float64(col)*cellF + half
			uu := x / w
			// Soft bell-curve horizontal fade so ripples taper cleanly on both ends
			edge := math.Sin(uu * math.Pi)
			H := edge * (0.28 + 0.52*vv + 0.18*math.Sin(uu*6.5+float64(row)*1.1))
			if H <= 0.14 {
				continue
			}
			if H > 1 {
				H = 1
			}
			idx := max(1, min(n-1, int(math.Floor(H*float64(n-1)))))
			ci := min(len(colors)-2, max(2, int(math.Round(H*float64(len(colors)-2)))))
			alpha := float32(0.22 + 0.42*H*edge)
			gx := r.X + float32(x) - advances[idx]/2
			gy := r.Y + float32(y-half) + ascents[idx] + float32(cellF-float64(ascents[idx]))*0.18
			p.Glyphs(glyphs[idx], gx, gy, colors[ci].Alpha(alpha))
		}
	}
}
