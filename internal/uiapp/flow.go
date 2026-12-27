package uiapp

import (
	"math"
	"slices"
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
	frame       seaFrame // the surface as drawn this frame (read by weather, lighting and encounters)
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

	lit litRamp

	scene sceneRuntime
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

// lightSteps is how finely the light lying on the water is graded.
const lightSteps = 16

// litRamp is the colours of the sea on their way to that of the light on it. Mixing colours costs
// more than anything else in the sea's painting, so the mixes are kept.
type litRamp struct {
	base, light ui.Color
	mix         [7][lightSteps + 1]ui.Color
}

// of has the ramp lead from colors to light.
func (l *litRamp) of(colors []ui.Color, light ui.Color) {
	if l.base == colors[0] && l.light == light {
		return
	}
	l.base, l.light = colors[0], light
	for i := range l.mix {
		for k := range l.mix[i] {
			l.mix[i][k] = colors[i].MixOklab(light, float32(k)/lightSteps)
		}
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

func cellHash(a, b int) float64 {
	x := uint32((a+1)*374761393 + (b+1)*668265263)
	x = (x ^ (x >> 13)) * 1274126177
	x = x ^ (x >> 16)
	return float64(x) / 4294967296.0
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

// seaFrame is the water as drawn this frame. Weather, lighting and encounters read the waterline
// from it, so everything floats on, falls onto or rises out of the very same surface.
type seaFrame struct {
	wl       float64 // waterline as a fraction of the height (0 top .. 1 bottom), before waves
	tt       float64 // wave phase
	mood     seaMood
	swellU   float64
	swellAmt float64
	bumpU    float64 // an encounter standing in the water lifts it here, and
	bumpAmt  float64 // this strongly
	rowH     float64 // height of one row of sea glyphs, as a fraction of the height
}

// lift is how much the passing swell raises the wave height at xNorm.
func (f seaFrame) lift(xNorm float64) float64 {
	lift := 0.0
	if f.swellAmt > 0 {
		du := (xNorm - f.swellU) / 0.24
		lift += 0.086 * f.swellAmt * math.Exp(-du*du)
	}
	if f.bumpAmt > 0 {
		du := (xNorm - f.bumpU) / 0.10
		lift += 0.050 * f.bumpAmt * math.Exp(-du*du)
	}
	return lift
}

// height is the sea's wave-height field: glyphs are drawn wherever it reaches seaSurfaceH.
func (f seaFrame) height(xNorm, vv float64) float64 {
	return (vv-f.wl)*1.15 + 0.42 + 0.10*math.Sin(vv*3.4+f.tt*0.9) +
		f.mood.Amp*math.Sin(xNorm*f.mood.K+vv*1.5-f.tt*1.3) + f.lift(xNorm)
}

// surfaceVV solves height(xNorm, vv) == seaSurfaceH for vv: where the waterline is at xNorm.
func (f seaFrame) surfaceVV(xNorm float64) float64 {
	vv := f.wl
	for i := 0; i < 3; i++ {
		rest := 0.10*math.Sin(vv*3.4+f.tt*0.9) + f.mood.Amp*math.Sin(xNorm*f.mood.K+vv*1.5-f.tt*1.3) + f.lift(xNorm)
		vv = f.wl + (seaSurfaceH-0.42-rest)/1.15
	}
	return vv
}

// surfaceY is the waterline in pixels at xNorm inside r: the middle of the topmost row of glyphs.
// (The height field crosses seaSurfaceH a little above that row, which is drawn on a grid.)
func (f seaFrame) surfaceY(r ui.Rect, xNorm float64) float32 {
	return r.Y + float32(f.surfaceVV(xNorm)+f.rowH*0.5)*r.H
}

// surfaceSlope is the waterline's slope (dy/dx in pixels) at xNorm, for tilting things that float.
func (f seaFrame) surfaceSlope(r ui.Rect, xNorm float64) float64 {
	const d = 0.01
	dy := float64(f.surfaceVV(xNorm+d)-f.surfaceVV(xNorm-d)) * float64(r.H)
	return dy / (2 * d * math.Max(1, float64(r.W)))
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
	PointerX     float32 // in the box, from its top left corner
	PointerY     float32
	PointerIn    bool

	// Atmospheric scene & random encounters (all optional; zero-value = classic clear ocean)
	Weather      string            // clear | rain | snow | storm | fog
	TimeLighting bool              // follow local time-of-day lighting
	EncountersOn bool              // allow random ocean easter eggs
	TodayMinutes int               // informs high-focus encounter weighting
	TodayRounds  int               // informs high-focus encounter weighting
	Now          time.Time         // wall-clock time for time-of-day & encounter timing
	OnEncounter  func(kind string) // called when a natural random encounter spawns

	MaxFPS float32 // the most frames a second to paint, 0 = as many as the motion needs
	Shore  float32 // how much of a tide ribbon's left end stays dry, for a text there
	Sky    float32 // how much of the sea's top stays free of water, for the title bar there
	Dry    *dryPlace
	Pip    bool // this is the sea of the floating window
}

// seaLevel is how high the water stands with so much of the time left, 1 being all of it. It falls to
// nothing with the time, and stays below the top, where the title and the buttons are.
func seaLevel(remain float64) float64 {
	const even, full = 0.6, 0.8 // up to even the water stands as high as the time left
	remain = math.Max(0, math.Min(1, remain))
	return math.Min(remain, even+(remain-even)*(full-even)/(1-even))
}

// dryPlace is the text that stands in the sea: the water leaves dryGap free around it, and comes back over
// dryReach. What swims in the sea does not stay away, and shows dryGap from the letters.
type dryPlace struct {
	boxes []func() []ui.Rect // asked when the sea is painted, as it is built before what lies over it
}

const dryGap, dryReach = 2, 3

// hold has the water stay away from the line of text el.
func (d *dryPlace) hold(el ui.Element, p Palette) {
	d.boxes = append(d.boxes, func() []ui.Rect { return []ui.Rect{el.LayoutBounds()} })
	el.TextStroke(2*dryGap, p.Paper)
}

// holdDigits has the water follow the shape of the digits el, which say text and are large enough for that. What
// swims or falls behind them shows only faintly within it.
func (d *dryPlace) holdDigits(el ui.Element, text string, size countdown, p Palette) {
	d.boxes = append(d.boxes, func() []ui.Rect { return size.shape(el.LayoutBounds(), text) })
	el.TextStroke(2*dryGap, p.Paper)
	el.Draw(func(pt *ui.Painter, r ui.Rect) {
		shape := size.shape(r, text)
		if len(shape) == 0 {
			return
		}
		var veil ui.Path
		veil.MoveTo(shape[0].X, shape[0].Y)
		for _, s := range shape {
			veil.LineTo(s.X+s.W, s.Y)
			veil.LineTo(s.X+s.W, s.Y+s.H)
		}
		for _, s := range slices.Backward(shape) {
			veil.LineTo(s.X, s.Y+s.H)
			veil.LineTo(s.X, s.Y)
		}
		veil.Close()
		pt.FillPath(&veil, p.Paper.Alpha(0.72))
	})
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

		now := v.Now
		if now.IsZero() {
			now = time.Now()
		}
		hasWeatherAnim := v.Weather != "" && v.Weather != "clear" && v.Motion != "off" && !v.ReduceMotion
		hasActiveEnc := s.ActiveEncounterKind(now) != "" && v.Motion != "off" && !v.ReduceMotion
		// Keep a gentle living breath when idle (so waves, clouds, stars & birds never feel frozen);
		// only pause motion when explicitly paused, reduced-motion, or motion == "off".
		still := v.Motion == "off" || v.ReduceMotion || (v.Paused && !hasWeatherAnim && !hasActiveEnc)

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
			if hasActiveEnc || hasWeatherAnim {
				speed = 0.62
			}
			if v.Running {
				if v.RemainSec > 0 && v.RemainSec <= 60 {
					speed = 2.1
				} else {
					speed = 1.0
				}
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
		s.frame = seaFrame{wl: 1.0 - levelShown, tt: tt, mood: mood, swellU: swellU, swellAmt: swellAmt,
			bumpU: s.scene.bumpU, bumpAmt: s.scene.bumpAmt}
		frame := s.frame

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
		s.frame.rowH = float64(cell) / h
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
		// Atmospheric sky lighting + stars/moon/clouds/birds behind the waves
		s.drawSceneBackdrop(p, r, v, wl, tt, now)

		cellF := float64(cell)
		half := cellF / 2.0
		hurryBoost := 0.0
		if v.Running && v.RemainSec > 0 && v.RemainSec <= 60 {
			hurryBoost = 0.08
		}
		pxLocal := float64(v.PointerX)
		pyLocal := float64(v.PointerY)
		fog := v.Weather == "fog"
		// The hour is told by light on the water: a path of lit glyphs under the sun or moon,
		// and a slightly deeper sea at night.
		light := sceneLight(v, now)
		nightStep := 0
		if light.period == "night" && v.TimeLighting && !v.HighContrast {
			nightStep = 1
			if v.Dark {
				nightStep = -1
			}
		}
		if light.strength > 0 {
			s.lit.of(colors, light.col)
		}
		water := v.Dry.water(r, cellF*0.3, cellF*0.2)
		flash := stormFlash(v, tt)
		flashStep := -2 // on paper, light is less ink
		if v.Dark {
			flashStep = 2
		}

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
			rowShimmer := 0.012 * math.Sin(tt*2.0+float64(row)*1.3)
			rowShift := math.Mod(float64(row)*0.37, 1.0) * cellF
			dy := y - pyLocal
			for col := -1; col <= cols; col++ {
				x := float64(col)*cellF + half + rowShift
				if x < -cellF*0.5 || x > w+cellF*0.5 {
					continue
				}
				uu := x / w
				waveSin := math.Sin(uu*mood.K + rowPhase)
				H := rowBase + mood.Amp*waveSin + frame.lift(uu) // the passing swell lifts the surface locally
				if v.PointerIn {
					dx := x - pxLocal
					distSq := dx*dx + dy*dy
					if distSq < 76*76 {
						dist := math.Sqrt(distSq)
						falloff := 1.0 - dist/76.0
						H += 0.22 * falloff * falloff * math.Sin(dist*0.18-tt*5.5)
					}
				}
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
				alpha := 0.50 + 0.48*depth + hurryBoost
				col := colors[ci]
				shade := ci
				if nightStep != 0 && depth > 0.18 {
					shade = max(0, min(len(colors)-1, ci+nightStep))
					col = colors[shade]
				}
				if light.strength > 0 {
					// The light path narrows towards the horizon and shimmers with the rows.
					spread := 0.030 + 0.085*depth
					du := (uu - light.u + rowShimmer) / spread
					// Further out than this g is below 0.05.
					if du*du < 3.3 {
						if g := math.Exp(-du*du-depth*1.5) * light.strength * 1.25; g > 0.05 {
							col = s.lit.mix[shade][int(math.Round(math.Min(1, g)*lightSteps))]
							alpha = math.Min(1, alpha+0.30*g)
						}
					}
				}
				if fog {
					// Fog is told by the water itself: the surface thins out into the mist.
					alpha *= 0.30 + 0.70*smoothstep01(depth/0.45)
				}
				if flash > 0 {
					// Lightning lights the water for an instant: the glyphs flare towards the light end of the ramp.
					col = colors[max(0, min(len(colors)-1, ci+flashStep))]
					alpha = math.Min(1, alpha+0.22*flash)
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

		// Task-completion ascending wave pulse
		pulseAnim := s.drawTaskPulse(p, r, v, now)
		// Surface & breaching random ASCII easter eggs (all 6 + click reaction quotes)
		encActive := s.drawSceneEncounters(p, r, v, wl, tt, now)
		// Weather particle layer (rain + splashes, snow, storm lightning, fog)
		weatherAnim := s.drawSceneWeather(p, r, v, wl, tt)

		settling := math.Abs(remain-levelShown) >= 0.0015
		if !still || encActive || weatherAnim || pulseAnim || settling {
			fps := float32(waterFPS)
			falling := weatherAnim && (v.Weather == "rain" || v.Weather == "storm")
			if v.Motion != "calm" && (encActive || pulseAnim || falling || settling) {
				fps = livelyFPS
			}
			p.AnimationFrameRate(capped(fps, v.MaxFPS))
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
		pulseAt := s.scene.taskPulseAt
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
