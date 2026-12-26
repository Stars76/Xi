package uiapp

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

// undoStep is something the user did that can be undone, by the button of its message or by Ctrl+Z,
// which still works when the message has gone.
type undoStep struct {
	toast string
	undo  func()
}

const (
	undoShown = 8 * time.Second // how long the message stays
	undoKept  = 20              // steps
)

// undoable says what was done, with a button to undo it. Each message has a place of its own, so that
// one thing after another can be undone.
func (a *App) undoable(c *ui.Context, msg string, undo func()) {
	id := ""
	run := func() {
		i := slices.IndexFunc(a.undos, func(s undoStep) bool { return s.toast == id })
		if i < 0 {
			return // done already
		}
		a.undos = slices.Delete(a.undos, i, i+1)
		undo()
	}
	id = c.AddToast(ui.Toast{Title: msg, Timeout: undoShown, Action: "撤销", OnAction: run})
	a.undos = append(a.undos, undoStep{id, run})
	if n := len(a.undos) - undoKept; n > 0 {
		a.undos = slices.Delete(a.undos, 0, n)
	}
}

// forgetUndos is for when all the data has been replaced. There is nothing left to undo in it.
func (a *App) forgetUndos(c *ui.Context) {
	for _, s := range a.undos {
		c.CloseToast(s.toast)
	}
	a.undos = nil
}

// undoLast undoes what was done last.
func (a *App) undoLast(c *ui.Context) {
	if len(a.undos) == 0 {
		return
	}
	last := a.undos[len(a.undos)-1]
	last.undo()
	c.CloseToast(last.toast)
}
