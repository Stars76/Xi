package uiapp

import (
	"sync"

	"github.com/egoist/mygo/ui"
)

// 汐 (Xi) design rules. Today is the reference page; every other page follows what it does.
//
//   - Colour: paper white with one ocean-blue ramp. Amber marks an interrupted round,
//     red a destructive action.
//   - The sea is all there is to see on the Focus Clock: nothing swims in it, falls into it or
//     hangs above it, and it answers neither the pointer nor the last minute. While a round runs, the sidebar and
//     the tools of the title bar are away, and the floating window shows its bars only under the pointer.
//   - The sea is made of glyphs alone (~ ≈ ≋), filled continuously on one flat background,
//     and it stays where it belongs: the Focus Clock, and the tide ribbon on Today.
//   - Today carries the two-tone title; the other pages use a plain one, and the Focus Clock none.
//   - There is one primary button, and a page has it once: for the thing most people come to do.
//     The other actions get an outline (outlineBtn).
//   - Text has a contrast of 4.5:1 or more to what it stands on, in both themes. The sea
//     keeps clear of text, closely: it follows the shapes of the countdown (dryPlace).
//   - The Focus Clock shows the time, the sea and the buttons of the round, and nothing to choose from.
//   - The Calendar and Stats pages keep their own established layout and chart style.
//
// Type scale. Text is set at one of these sizes and nothing in between:
//
//	11  labels, badges, chart ticks        14  controls and emphasised lines
//	12  metadata and secondary lines       16  a task line, a section or dialog title
//	13  body text and buttons              18  a featured heading
//
// Page titles are 24 (26 for the two-tone ones); large numerals are sized by their own layout.
const (
	PagePadTop  = 18 // space between the title bar and a page's first element
	PagePadX    = 30 // a page's side gutters
	PageTitleFs = 26 // page title size, as on Today
)

// pageTitle is the two-tone heading reserved for Today: heavy navy, with the
// last character in ocean blue.
func pageTitle(c *ui.Context, head, tail string, p Palette) ui.Element {
	return ui.RichText(c,
		ui.Span{Text: head, Weight: 800, Size: PageTitleFs, Color: p.Navy},
		ui.Span{Text: tail, Weight: 800, Size: PageTitleFs, Color: p.Blue},
	).LetterSpacing(-0.5)
}

// plainTitle is the plain single-colour heading used by the other pages.
func plainTitle(c *ui.Context, text string, p Palette) ui.Element {
	return ui.Text(c, text).FontSize(24).FontWeight(700).TextColor(p.Navy).SingleLine()
}

// hairline is a thin line; give it a width in its column or row. A box of one DIP is not good enough for
// that: at a display scale of 125% or 150% its edges fall between pixels and round now one way, now the
// other, so that some lines come out twice as thick as others. A border is as thick everywhere.
func hairline(c *ui.Context, col ui.Color) ui.Element {
	return ui.Box(c).Height(2).Shrink(0).BorderWidth(1, 0, 0, 0).BorderColor(col)
}

// ruled is the place of a row in a list, on a thin line. The line has a box of its own: the row's has
// round corners, where the ends of the line would turn up.
func ruled(c *ui.Context, p Palette) ui.Element {
	return ui.Column(c).FillWidth().BorderWidth(0, 0, 1, 0).BorderColor(p.LineSoft)
}

// primaryBtn is the one primary button: Today's ocean-blue button, at any text size.
// Callers chain Height / Padding / Radius as they would on a stock button.
func primaryBtn(c *ui.Context, label string, fs float32, p Palette) ui.Element {
	b := primaryFill(ui.ButtonBase(c).Height(32).Padding(0, 14).Radius(9).Center(), p).Label(label)
	b.Children(func() {
		ui.Text(c, label).FontSize(fs).FontWeight(700).TextColor(ui.Hex("#FFFFFF")).SingleLine()
	})
	return b
}

// primaryFill gives a button the fill and glow of the primary one, for white text or a white icon.
func primaryFill(b ui.Element, p Palette) ui.Element {
	from, to, drop, blur := p.BtnA, p.BtnB, float32(3), float32(10)
	if b.Hovered() {
		from, to, drop, blur = p.BtnHotA, p.BtnHotB, 5, 14
	}
	return b.LinearGradient(ui.LinearGradient{From: from, To: to, Angle: 180, Oklab: true}).
		Shadow(0, drop, blur, 0, p.BtnGlow).Transition(cardFadeFast)
}

// outlineBtn is the button for what is not the page's main action.
func outlineBtn(c *ui.Context, label string, fs float32, p Palette) ui.Element {
	b := ui.ButtonBase(c).Height(32).Padding(0, 14).Radius(9).Center().
		Background(p.Paper).Border(1, p.BorderMid).Transition(colorFadeFast).Label(label)
	if b.Hovered() {
		b.Background(p.AccentSoft).Border(1, p.Blue)
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(fs).FontWeight(600).TextColor(p.BlueDeep).SingleLine()
	})
	return b
}

// pipBar is the height of the floating window's title bar.
const pipBar = 46

// dialog shows a panel over the window while *open is true, for fn to fill. The keyboard goes to the panel
// itself, so that a key meant for something else presses none of its buttons. Escape and a click beside the
// panel close it. In the floating window the title bar stays free, to move the window by.
func dialog(c *ui.Context, name string, open *bool, pip bool, p Palette, fn func(panel ui.Element)) {
	_, winH := c.Size()
	ui.DialogBase(c.Key(name), open, func(back, panel ui.Element) {
		panel.Label(name).TabStop(false).AutoFocus().FocusRing(false).Radius(16).Background(p.Paper).Border(1, p.Line).
			Shadow(0, 16, 40, 0, p.ElevatedShadow).Transition(timerOverlayMotion)
		if pip {
			back.Top(pipBar).Padding(2, 10, 10, 10).Background(p.TimerDoneBg)
			panel.FillWidth().MaxHeight(winH - pipBar - 12).Padding(14).Gap(8)
		} else {
			back.Padding(24).Background(p.ModalBackdrop)
			panel.Width(420).MaxWidthPercent(100).MaxHeight(min(480, winH-48)).Padding(18).Gap(10)
		}
		fn(panel)
	})
}

// dialogTitle is the first line of a dialog, with a button to close it. That has no tooltip: with one, the
// first Escape would be for it and not for the dialog.
func dialogTitle(c *ui.Context, text string, p Palette, shut func()) {
	ui.Row(c).FillWidth().Shrink(0).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, text).FontSize(16).FontWeight(700).TextColor(p.Navy).Grow(1).SingleLine()
		if timerBarBtn(c, IconClose, "关闭"+text, "", false, false, p).Size(26, 26).Clicked() {
			shut()
		}
	})
}

// countdown is the size of the digits that stand in the sea. They grow with the window.
type countdown float32

// countdownFor returns the size for a window: that share of its width or height which is less, within bounds.
// It goes in steps, for the digits not to be made anew at every pixel of a window being resized.
func countdownFor(w, h, least, most float32) countdown {
	const step = 4
	return countdown(min(most, max(least, step*float32(int(min(w, h)/step)))))
}

// ink is where the digits show in the line of text they are, which is a good deal higher.
func (size countdown) ink(line ui.Rect) ui.Rect {
	const above, below = 0.74, 0.02 // the baseline, of the round ones, which reach the furthest
	return ui.Rect{X: line.X, Y: size.baseline(line) - above*float32(size), W: line.W, H: (above + below) * float32(size)}
}

func (size countdown) baseline(line ui.Rect) float32 {
	m := ui.Font{Family: FontNum, Size: float32(size)}.Metrics()
	return line.Y + (line.H-m.Ascent-m.Descent)/2 + m.Ascent
}

// digitFont is the font of the countdown.
func digitFont(size float32) ui.Font {
	return ui.Font{Family: FontNum, Size: size, Weight: 600, Features: "tnum"}
}

// The shapes of the digits, in stripes across them. The cell each is looked at in has room for one that begins left
// of its start.
const (
	stripes                       = 35
	stripeH                       = 0.04 // for a size of 1, as everything here
	cellTop, cellLeft, cellSide   = 1.1, 0.4, 1.4
	digitsKnown                   = "0123456789:"
	sheetSize, sheetCell, sheetDY = 100, 140, 4 // in pixels, what is drawn to see them
)

// digitEdges is where each digit begins and ends in each of the stripes, from its start on the baseline. The fonts
// differ, so they are drawn once to see. An empty stripe has no width.
var digitEdges = sync.OnceValue(func() map[rune][stripes][2]float32 {
	img := ui.Render(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(255, 255, 255)).Draw(func(p *ui.Painter, r ui.Rect) {
			for i, ch := range digitsKnown {
				p.Glyphs(ui.Shape(string(ch), digitFont(sheetSize)), (float32(i)*cellSide+cellLeft)*sheetSize, cellTop*sheetSize, ui.RGB(0, 0, 0))
			}
		})
	}, sheetCell*len(digitsKnown), sheetCell, 1)
	edges := map[rune][stripes][2]float32{}
	for i, ch := range digitsKnown {
		var e [stripes][2]float32
		for y := range sheetCell {
			for x := range sheetCell {
				if img.RGBAAt(i*sheetCell+x, y).G >= 128 {
					continue
				}
				from, to := float32(x)/sheetSize-cellLeft, float32(x+1)/sheetSize-cellLeft
				if at := &e[y/sheetDY]; at[0] == at[1] {
					*at = [2]float32{from, to}
				} else {
					at[0], at[1] = min(at[0], from), max(at[1], to)
				}
			}
		}
		edges[ch] = e
	}
	return edges
})

// shape is where the digits of text show in their line, stripe by stripe. Between them it has no gaps: water there
// would come and go with every second.
func (size countdown) shape(line ui.Rect, text string) (shape []ui.Rect) {
	base, s := size.baseline(line), float32(size)
	glyphs, runes := ui.Shape(text, digitFont(s)), []rune(text)
	for i := range stripes {
		var left, right float32
		for _, g := range glyphs {
			if e := digitEdges()[runes[g.Cluster]][i]; e[0] < e[1] {
				if left == right {
					left = g.X + e[0]*s
				}
				right = g.X + e[1]*s
			}
		}
		if left < right {
			shape = append(shape, ui.Rect{X: line.X + left, Y: base + (float32(i)*stripeH-cellTop)*s, W: right - left, H: stripeH * s})
		}
	}
	return shape
}

// drop is how far down to move the line for the digits to be in the middle of its place. How far off they are
// is up to the font: each has its own idea of the room that letters need above and below.
func (size countdown) drop() float32 {
	r := size.ink(ui.Rect{})
	return -(r.Y + r.H/2)
}
