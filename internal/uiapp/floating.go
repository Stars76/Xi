package uiapp

import (
	"runtime"

	"github.com/Stars76/Xi/internal/assets"
	"github.com/Stars76/Xi/internal/store"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The floating window has two forms: the card with the sea, whose size the user can change, and the pill,
// which is little more than the time.
const (
	cardWidth, cardHeight       = 320, 430
	cardMinWidth, cardMinHeight = 280, 380
	pillWidth, pillHeight       = 264, 50
	pillMinWidth, pillMaxWidth  = 210, 420
)

// unfolded is where the pill was before it became a card, and where the card was put then: the card needs
// more room, so at the edge of the screen that is another place.
type unfolded struct{ pill, card mygo.Point }

// OpenTimerWindow shows the floating window as it is, or opens it as the card.
func (a *App) OpenTimerWindow() {
	if w := a.TimerWin; w != nil && !w.IsDestroyed() {
		if !w.IsVisible() {
			w.Show()
		}
		w.Focus()
		return
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:             "专注钟",
		Width:             cardWidth,
		Height:            cardHeight,
		Frameless:         true,
		CornerRadius:      14,
		AlwaysOnTop:       !a.appPrefsSnapshot().Unpinned,
		SkipTaskbar:       true,
		DisableMaximize:   true,
		DisableMinimize:   true,
		DisableFullScreen: true,
		Hidden:            true, // until it has the size of its form
		BackgroundColor:   a.windowBgCSS(),
		StateKey:          "timer-compact",
		Content:           ui.View(a.TimerView),
	})
	_ = w.SetIcon(assets.AppIconPNG)
	if runtime.GOOS == "darwin" {
		w.SetVisibleOnAllWorkspaces(true)
	}
	w.OnClosed(func() {
		a.TimerWin = nil
		a.timerMiniPill = false
		a.closeClockDialogs(true)
		if a.askingRound(true) {
			a.roundAsk.open = false
		}
	})
	a.TimerWin = w
	a.pillPlace = nil
	a.shapeFloating(w)
	w.Show()
	w.Focus()
}

// showFloating opens the floating window in the given form.
func (a *App) showFloating(pill bool) {
	if pill != a.timerMiniPill {
		a.SetTimerMiniPill(pill)
	}
	a.OpenTimerWindow()
}

// SetTimerMiniPill folds the floating window into the pill, or unfolds it into the card.
func (a *App) SetTimerMiniPill(pill bool) {
	a.timerMiniPill = pill
	if pill {
		a.closeClockDialogs(true)
		a.timerDoneVisible = false
	}
	if w := a.TimerWin; w != nil && !w.IsDestroyed() {
		a.shapeFloating(w)
		w.Invalidate()
	}
}

// shapeFloating gives the window the size and the limits of its form. A card is kept on the screen, and a
// pill goes back to where it was before it was unfolded, unless the user has moved the card since.
func (a *App) shapeFloating(w *mygo.Window) {
	b := w.Bounds()
	at := mygo.Point{X: b.X, Y: b.Y}
	isCard := b.Width >= cardMinWidth && b.Height >= cardMinHeight
	if a.timerMiniPill {
		if isCard {
			a.cardSize = mygo.Size{Width: b.Width, Height: b.Height}
		}
		if a.pillPlace != nil && a.pillPlace.card == at {
			at = a.pillPlace.pill
		}
		a.pillPlace = nil
		w.SetMinimumSize(pillMinWidth, pillHeight)
		w.SetMaximumSize(pillMaxWidth, pillHeight)
		w.SetBounds(mygo.Rectangle{X: at.X, Y: at.Y, Width: pillWidth, Height: pillHeight})
		return
	}
	card := b
	if !isCard {
		size := a.cardSize
		if size.Width < cardMinWidth || size.Height < cardMinHeight {
			size = mygo.Size{Width: cardWidth, Height: cardHeight}
		}
		card.Width, card.Height = size.Width, size.Height
	}
	card = within(card, mygo.Screen.DisplayMatching(b).WorkArea)
	if !isCard {
		a.pillPlace = &unfolded{pill: at, card: mygo.Point{X: card.X, Y: card.Y}}
	}
	w.SetMaximumSize(0, 0)
	w.SetMinimumSize(cardMinWidth, cardMinHeight)
	if card != b {
		w.SetBounds(card)
	}
}

// within moves r into area, as far as it fits.
func within(r, area mygo.Rectangle) mygo.Rectangle {
	r.X = max(area.X, min(r.X, area.X+area.Width-r.Width))
	r.Y = max(area.Y, min(r.Y, area.Y+area.Height-r.Height))
	return r
}

// pinFloating keeps the floating window above the others, or no longer, from now on.
func (a *App) pinFloating(on bool) {
	if a.TimerWin != nil {
		a.TimerWin.SetAlwaysOnTop(on)
	}
	a.updateAppPrefs(func(ap *store.AppPrefs) { ap.Unpinned = !on })
}

// openClockDialog shows the plans (&a.timerShowSetup) or the settings of the clock (&a.timerShowSet), in the
// floating window or in the main one.
func (a *App) openClockDialog(which *bool, pip bool) {
	a.timerShowSetup, a.timerShowSet, a.planEdit = false, false, nil
	a.timerCustomMin, a.mistake = "", mistake{}
	*which, a.clockDialogPip = true, pip
}

// closeClockDialogs closes them if they show in that window.
func (a *App) closeClockDialogs(pip bool) {
	if a.clockDialogPip != pip {
		return
	}
	if a.timerShowSetup {
		a.closeSetup()
	}
	a.timerShowSet = false
}

// clockDialogOpen reports whether one of them shows in that window.
func (a *App) clockDialogOpen(pip bool) bool {
	return (a.timerShowSetup || a.timerShowSet) && a.clockDialogPip == pip
}
