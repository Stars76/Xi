package uiapp

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// What the app tells the user in passing: messages at the bottom of the main window, and what is wrong
// with something typed, right beside it.

var toastMotion = ui.ElementTransition{
	Duration: 180 * time.Millisecond,
	Ease:     ui.EaseOut,
	Enter:    &ui.Motion{Y: 8, Opacity: 0},
	Exit:     &ui.Motion{Opacity: 0},
}

// keepClear has the messages stay above el, which is at the bottom of a page and has things to click.
func (a *App) keepClear(c *ui.Context, el ui.Element) {
	at := el.LayoutBounds()
	if at.H > 0 {
		a.toastFloor = min(a.toastFloor, at.Y)
	}
	// That was where it is on the frame before. If it has moved since, there has to be one more.
	el.Draw(func(_ *ui.Painter, r ui.Rect) {
		if r.Y < at.Y-1 || r.Y > at.Y+1 {
			c.Invalidate()
		}
	})
}

// renderToasts shows the messages, over what keepClear has been told of on this frame.
func (a *App) renderToasts(c *ui.Context) {
	th := c.Theme()
	fill, ink := th.Text, th.Background
	w, h := c.Size()
	ui.ToastViewportBase(c, func(viewport ui.Element, toasts []ui.Toast) {
		viewport.Padding(0, 0, max(24, h-a.toastFloor+10), 0).AlignItems(ui.Center).Gap(8)
		for _, t := range toasts {
			toast := ui.ToastBase(c, t)
			toast.Root.Row().MaxWidth(w-48).Padding(10, 16).Gap(16).Radius(9).AlignItems(ui.Center).
				Background(fill).Shadow(0, 6, 20, 0, ui.RGBA(0, 0, 0, 0.25)).Transition(toastMotion)
			toast.Root.Children(func() {
				ui.Text(c, t.Title).TextColor(ink)
				if t.Action == "" {
					return
				}
				b := toast.ActionButton().Padding(4, 10).Radius(7).Shrink(0).Label(t.Action)
				if b.Hovered() {
					b.Background(ink.Alpha(0.12))
				}
				b.Children(func() {
					ui.Text(c, t.Action).FontWeight(600).TextColor(th.Accent.Mix(ink, 0.35)).SingleLine()
				})
			})
		}
	})
}

// pointTo tells of something that is not on this page, with a button that goes there.
func (a *App) pointTo(c *ui.Context, msg string, goThere func()) {
	c.AddToast(ui.Toast{Title: msg, Timeout: undoShown, Action: "去看看", OnAction: goThere})
}

// mistake is what is wrong with something typed.
type mistake struct{ typed, text string }

// renderMistake shows it, until something else is typed.
func (a *App) renderMistake(c *ui.Context, typed string, p Palette) {
	if a.mistake.text != "" && a.mistake.typed == typed {
		ui.Text(c, a.mistake.text).FontSize(12).FontWeight(600).TextColor(p.Danger).Role(ui.RoleAlert)
	}
}
