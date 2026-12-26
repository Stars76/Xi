package uiapp

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/Stars76/Xi/internal/store"
	"github.com/egoist/mygo/ui"
)

const (
	searchLimit = 60 // the most results shown
	foundMark   = 1800 * time.Millisecond
)

// taskSearch is the search over the tasks of all days.
type taskSearch struct {
	open  bool
	query string
	sel   int // the result the arrows are on
	// scroll is set as the arrows move, to bring that result into view.
	scroll bool
	// hits are the results for the query done, and more is how many there are besides.
	done string
	hits []searchHit
	more int
}

type searchHit struct {
	day  string
	task store.Task
	// detail is the step or the line of the note that has a word the title has not, which kind says.
	kind, detail string
}

// findTasks returns the tasks that have every word of query in their title, steps and note, those of the
// latest day first, and how many more than limit there are.
func findTasks(days map[string]*store.DayBucket, query string, limit int) (hits []searchHit, more int) {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return nil, 0
	}
	keys := slices.Sorted(maps.Keys(days))
	for _, day := range slices.Backward(keys) {
		if days[day] == nil {
			continue
		}
		for _, t := range days[day].Tasks {
			kind, detail, ok := matchTask(t, words)
			switch {
			case !ok:
			case len(hits) < limit:
				hits = append(hits, searchHit{day, t, kind, detail})
			default:
				more++
			}
		}
	}
	return hits, more
}

func matchTask(t store.Task, words []string) (kind, detail string, ok bool) {
	has := func(text, w string) bool { return strings.Contains(strings.ToLower(text), w) }
	for _, w := range words {
		if has(t.Title, w) {
			continue
		}
		in, found := "步骤", ""
		if i := slices.IndexFunc(t.Subtasks, func(s store.Subtask) bool { return has(s.Title, w) }); i >= 0 {
			found = t.Subtasks[i].Title
		} else {
			in = "备注"
			for line := range strings.Lines(t.Note) {
				if has(line, w) {
					found = strings.TrimSpace(line)
					break
				}
			}
		}
		if found == "" {
			return "", "", false
		}
		if detail == "" {
			kind, detail = in, found
		}
	}
	return kind, detail, true
}

// markWords splits text into spans, with the words found in it in col.
func markWords(text string, words []string, col ui.Color) []ui.Span {
	runes := []rune(text)
	marked := make([]bool, len(runes))
	for _, w := range words {
		word := []rune(w)
		for i := 0; i+len(word) <= len(runes); i++ {
			if slices.EqualFunc(runes[i:i+len(word)], word, func(a, b rune) bool { return unicode.ToLower(a) == unicode.ToLower(b) }) {
				for j := range word {
					marked[i+j] = true
				}
			}
		}
	}
	var spans []ui.Span
	for from, to := 0, 0; from < len(runes); from = to {
		for to = from; to < len(runes) && marked[to] == marked[from]; to++ {
		}
		s := ui.Span{Text: string(runes[from:to])}
		if marked[from] {
			s.Color, s.Weight = col, 700
		}
		spans = append(spans, s)
	}
	return spans
}

func (a *App) openSearch() {
	a.search = taskSearch{open: true}
}

// showTask opens the list on a task, whichever day it is on, and marks it for a moment.
func (a *App) showTask(day string, t store.Task) {
	a.navigate("")
	a.goDay(day)
	if t.Done {
		a.doneGroupOpen = true
	}
	delete(a.collapsed, t.ID)
	a.markFound(t.ID)
}

// markFound brings a task of the list in view into sight, and marks it for a moment.
func (a *App) markFound(id string) {
	a.foundTaskID, a.foundAt, a.foundScroll = id, time.Now(), true
	time.AfterFunc(foundMark+50*time.Millisecond, a.InvalidateAll)
}

// renderSearch is the search dialog: a field, and the tasks found below it.
func (a *App) renderSearch(c *ui.Context, p Palette) {
	s := &a.search
	if !s.open {
		return
	}
	_, winH := c.Size()
	var chosen *searchHit
	ui.DialogBase(c.Key("search"), &s.open, func(back, panel ui.Element) {
		back.Background(p.ModalBackdrop).Justify(ui.Start).Padding(64, 20, 20, 20)
		panel.Width(560).MaxWidthPercent(100).MaxHeight(min(520, winH-84)).Radius(14).Clip().Background(p.Paper).
			Border(1, p.Line).Shadow(0, 16, 40, 0, p.ElevatedShadow).Label("搜索任务")
		ui.Row(c).FillWidth().Height(52).Shrink(0).Padding(0, 16).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, IconSearch).Size(16, 16).TextColor(p.BlueDeep)
			in := ui.TextInputBase(c.Key("search-in"), &s.query).Grow(1).MinWidth(0).FontSize(16).
				Placeholder("搜索所有日子的任务、步骤和备注").Label("搜索任务").Search()
			if s.query != s.done {
				s.hits, s.more = findTasks(a.Todo.Days(), s.query, searchLimit)
				s.done, s.sel = s.query, 0
			}
			moved := s.sel
			if in.Shortcut(0, ui.KeyDown) {
				moved++
			}
			if in.Shortcut(0, ui.KeyUp) {
				moved--
			}
			if moved = max(0, min(moved, len(s.hits)-1)); moved != s.sel {
				s.sel, s.scroll = moved, true
			}
			if in.Submitted() && len(s.hits) > 0 {
				chosen = &s.hits[s.sel]
			}
			ui.Text(c, "Esc").Font(FontMono).FontSize(11).TextColor(p.Ink3).SingleLine()
		})
		words := strings.Fields(s.done)
		if len(words) == 0 {
			return
		}
		hairline(c, p.LineSoft).FillWidth()
		if len(s.hits) == 0 {
			ui.Box(c).FillWidth().Padding(26, 16).Center().Children(func() {
				ui.Text(c, "没有找到相关的任务").FontSize(13).TextColor(p.Ink3)
			})
			return
		}
		ui.Scroll(c.Key("search-hits")).Shrink(1).MinHeight(0).Padding(6).Gap(2).Children(func() {
			for i := range s.hits {
				if row := a.renderSearchHit(c, i, words, p); row.Clicked() {
					chosen = &s.hits[i]
				}
			}
			if s.more > 0 {
				ui.Textf(c, "还有 %d 条更早的，多输入几个字可以缩小范围", s.more).FontSize(12).TextColor(p.Ink3).Padding(8, 12)
			}
		})
	})
	if chosen != nil {
		s.open = false
		a.showTask(chosen.day, chosen.task)
	}
}

func (a *App) renderSearchHit(c *ui.Context, i int, words []string, p Palette) ui.Element {
	s := &a.search
	hit := s.hits[i]
	day := dayName(hit.day, a.now())
	row := ui.ButtonBase(c.Key("hit-"+hit.day+hit.task.ID)).FillWidth().Padding(8, 12).Radius(9).
		Label(fmt.Sprintf("打开 %s %s", day, hit.task.Title))
	if i == s.sel {
		row.Background(p.AccentSoft)
		if s.scroll {
			s.scroll = false
			row.ScrollIntoView()
		}
	} else if row.Hovered() {
		row.Background(p.Surface)
	}
	row.Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(15, 15).Radius(999).Shrink(0).Center().Children(func() {
				if hit.task.Done {
					ui.Icon(c, IconCheck).Size(13, 13).TextColor(p.Success)
				} else {
					ui.Box(c).Size(11, 11).Radius(999).Border(1.5, p.CheckBorder)
				}
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				title := ui.RichText(c, markWords(hit.task.Title, words, p.BlueDeep)...).FontSize(14).TextColor(p.Ink).SingleLine()
				if hit.task.Done {
					title.TextColor(p.Ink3).Strikethrough()
				}
				if hit.detail != "" {
					ui.RichText(c, append([]ui.Span{{Text: hit.kind + " · "}}, markWords(hit.detail, words, p.BlueDeep)...)...).
						FontSize(12).TextColor(p.Ink3).SingleLine()
				}
			})
			ui.Text(c, fullDayName(hit.day, a.now(), " 星期")).FontSize(12).TextColor(p.Ink3).SingleLine()
		})
	})
	return row
}
