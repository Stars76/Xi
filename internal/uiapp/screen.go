package uiapp

import "github.com/egoist/mygo"

// Where windows go on the screen, in its DIPs.

const (
	mainWidth, mainHeight = 1060, 780 // of the main window when it opens for the first time
	titleBarHeight        = 48        // of the main window, which draws its own
)

// roomFor returns size, or less on a small screen: at 150 %, a notebook has room for a height of 670 or so.
func roomFor(size mygo.Size, area mygo.Rectangle) mygo.Size {
	const around = 24 // of the desktop shows
	if area.Width <= 0 || area.Height <= 0 {
		return size
	}
	return mygo.Size{
		Width:  min(size.Width, max(minMainWidth, area.Width-2*around)),
		Height: min(size.Height, max(minMainHeight, area.Height-2*around)),
	}
}

// within moves r into area, as far as it fits.
func within(r, area mygo.Rectangle) mygo.Rectangle {
	r.X = max(area.X, min(r.X, area.X+area.Width-r.Width))
	r.Y = max(area.Y, min(r.Y, area.Y+area.Height-r.Height))
	return r
}

// reachable returns where a window at r belongs, area being the screen it is on and areas all of them: there,
// unless its title bar with the buttons doesn't show, or it is higher than the screen. It may have been put
// there on another screen, or at another scale.
func reachable(r, area mygo.Rectangle, areas []mygo.Rectangle) mygo.Rectangle {
	const border = 8 // around a window, invisible, and beyond the screen for one at its edge
	shows := 0
	for _, a := range areas {
		w := min(a.X+a.Width, r.X+r.Width) - max(a.X, r.X)
		h := min(a.Y+a.Height, r.Y+titleBarHeight) - max(a.Y, r.Y)
		shows += max(0, w) * max(0, h)
	}
	if r.Height <= area.Height+border && shows >= (r.Width-2*border)*(titleBarHeight-border) {
		return r
	}
	r.Width, r.Height = min(r.Width, area.Width), min(r.Height, area.Height)
	return within(r, area)
}

// keepReachable moves the window if it can't be reached where it is.
func keepReachable(w *mygo.Window) {
	if w.IsMaximized() || w.IsFullScreen() || w.IsMinimized() {
		return
	}
	var areas []mygo.Rectangle
	for _, d := range mygo.Screen.Displays() {
		areas = append(areas, d.WorkArea)
	}
	b := w.Bounds()
	area := mygo.Screen.DisplayMatching(b).WorkArea
	if area.Width <= 0 || area.Height <= 0 {
		return
	}
	if at := reachable(b, area, areas); at != b {
		w.SetBounds(at)
	}
}
