package uiapp

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Stars76/Xi/internal/store"
	"github.com/egoist/mygo/ui"
)

// The note of a task: a link, an address, what to think of.

var webAddress = regexp.MustCompile(`https?://[^\s<>"'，。；、！？（）【】《》“”「」]+`)

// noteText shows a note on up to lines lines. Web addresses in it open in the browser.
func noteText(c *ui.Context, note string, size float32, lines int, p Palette) ui.Element {
	return ui.RichText(c).FontSize(size).TextColor(p.Ink2).MinWidth(0).MaxLines(lines).Children(func() {
		for note != "" {
			at := webAddress.FindStringIndex(note)
			if at == nil {
				ui.Text(c, note)
				return
			}
			url := strings.TrimRight(note[at[0]:at[1]], ".,:;!?)")
			if at[0] > 0 {
				ui.Text(c, note[:at[0]])
			}
			ui.Link(c, shortAddress(url), url).TextColor(p.BlueDeep).Tooltip(url)
			note = note[at[0]+len(url):]
		}
	})
}

// shortAddress is a web address as it is shown: without what goes without saying, and not too long.
func shortAddress(url string) string {
	const most = 44
	_, s, _ := strings.Cut(url, "://")
	s = strings.TrimSuffix(strings.TrimPrefix(s, "www."), "/")
	if utf8.RuneCountInString(s) > most {
		s = string([]rune(s)[:most-1]) + "…"
	}
	return s
}

// renderNote shows the note of a task below its title, or the field to write it.
func (a *App) renderNote(c *ui.Context, task store.Task, p Palette) {
	ui.Column(c.Key("note")).Margin(0, 0, 0, 64).Gap(8).Children(func() {
		if a.noteTaskID != task.ID {
			text := noteText(c, task.Note, 13, 4, p)
			if task.Done {
				text.TextColor(p.Ink3)
			}
			if text.Clicked() {
				a.startNote(task)
			}
			return
		}
		in := ui.TextArea(c.Key("note-in"), &a.noteDraft).FillWidth().Lines(2, 10).FontSize(14).Radius(9).
			MaxLength(store.MaxNoteLen).Placeholder("链接、地址、要点，想到什么记什么").Label("备注").AutoFocus()
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			save := primaryBtn(c, "保存", 12, p).Height(28)
			cancel := ui.Button(c, "取消").Height(28).Padding(0, 12).FontSize(12)
			ui.Text(c, "Ctrl+Enter 保存").FontSize(12).TextColor(p.Ink3).SingleLine()
			switch {
			case in.Shortcut(ui.Ctrl, ui.KeyEnter) || save.Clicked():
				a.settleEdits()
			case cancel.Clicked():
				a.noteTaskID = ""
			default:
				return
			}
			a.focusTaskID = task.ID
		})
	})
}

func (a *App) startNote(task store.Task) {
	a.settleEdits()
	a.noteTaskID, a.noteDraft = task.ID, task.Note
	delete(a.collapsed, task.ID)
}
