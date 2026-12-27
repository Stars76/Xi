package uiapp

import (
	"cmp"
	"encoding/json"
	"fmt"
	"runtime"
	"time"

	"github.com/Stars76/Xi/internal/assets"
	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo/ui"
)

var (
	colorFadeFast = ui.ElementTransition{
		Animation: &ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut, Oklab: true, NonMotion: true},
		Colors:    true,
	}
	cardFadeFast = ui.ElementTransition{
		Animation: &ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut, Oklab: true, NonMotion: true},
		Colors:    true,
		Shadows:   true,
	}
	drawerTransition = ui.ElementTransition{
		Duration:     190 * time.Millisecond,
		Ease:         ui.EaseOut,
		ExitDuration: 140 * time.Millisecond,
		Enter:        &ui.Motion{X: 28, Opacity: 0},
		Exit:         &ui.Motion{X: 24, Opacity: 0},
	}
)

var cachedLogo ui.ImageSource

func logoSource() ui.ImageSource {
	if cachedLogo != nil {
		return cachedLogo
	}
	if src, derr := ui.DecodeImage(assets.AppIconPNG); derr == nil {
		cachedLogo = src
	}
	return cachedLogo
}

func marshalPretty(v any) ([]byte, error) {
	return json.MarshalIndent(v, "", "  ")
}

// turnBtn turns a page to the day, the week or the month beside. It keeps the keyboard, though what is around it
// is new then.
func (a *App) turnBtn(c *ui.Context, icon *ui.SVG, name string, p Palette) ui.Element {
	b := iconBtn(c.Key(name), icon, name, name, p)
	if a.focusTurn == name {
		a.focusTurn = ""
		b.Focus()
	}
	if b.Clicked() && b.FocusVisible() {
		a.focusTurn = name
	}
	return b
}

// turnedBack gives the keyboard to the button to turn as b, which had it, goes away.
func (a *App) turnedBack(b ui.Element, name string) {
	if b.FocusVisible() {
		a.focusTurn = name
	}
}

func iconBtn(c *ui.Context, icon *ui.SVG, label, tip string, p Palette) ui.Element {
	b := ui.ButtonBase(c).Size(32, 32).Radius(8).Center().Label(label).Tooltip(tip).
		Transition(colorFadeFast)
	hov := b.Hovered()
	if hov {
		b.Background(p.AccentSoft)
	}
	b.Children(func() {
		col := p.Ink3
		if hov {
			col = p.BlueDeep
		}
		ui.Icon(c, icon).Size(17, 17).TextColor(col)
	})
	return b
}

func badgeChip(c *ui.Context, text string, bg, fg, border ui.Color) ui.Element {
	el := ui.Row(c).Height(20).Padding(0, 8).Radius(999).Background(bg).AlignItems(ui.Center)
	if border != ui.Transparent {
		el.Border(1, border)
	}
	el.Children(func() {
		ui.Text(c, text).FontSize(11).FontWeight(700).FontFeatures("tnum").TextColor(fg).SingleLine()
	})
	return el
}

// MainView renders the unified studio shell:
// Ocean-Tide Sidebar (196px, or a 56px icon rail) + Center Workspace (Today / Focus Clock / Calendar / Stats / Settings) + Optional Right Timeline Drawer.
func (a *App) MainView(c *ui.Context) {
	th, p := a.paletteOf(c)
	c.SetTheme(th)
	a.consumePendingToast(c)

	if a.Timer.Prefs().Motion == "off" {
		c.DisableAnimations()
	}
	fitText(c, minMainWidth, minMainHeight)
	_, a.toastFloor = c.Size()

	if c.Shortcut(0, ui.KeyEscape) {
		a.leave()
	}

	snap := a.Timer.Snapshot()
	a.handleGlobalShortcuts(c, snap)

	// Responsive shell: the sidebar folds to an icon rail (by choice, or when the window is narrow)
	// and the timeline drawer only opens when the workspace keeps a usable width beside it.
	winW, _ := c.Size()
	drawerFits := winW >= drawerMinWidth
	drawer := a.tlDrawerOpen && drawerFits && a.activeOverlay == ""
	noRoom := "" // for the full sidebar
	if winW < railBelowWidth {
		noRoom = "窗口较窄，侧栏先收成图标栏"
	} else if drawer && winW < bothMinWidth {
		noRoom = "时间轴开着，侧栏先收成图标栏"
	}
	rail := a.sidebarCollapsed || noRoom != ""
	alone := a.clockAlone(snap)
	a.pageWidth = winW - sidebarWidth
	if alone {
		a.pageWidth = winW
	} else if rail {
		a.pageWidth = winW - railWidth
	}
	bar := c.TitleBar()
	leftPad := float32(14)
	if runtime.GOOS == "darwin" && bar.Left > 0 {
		leftPad = bar.Left + 8
	}

	ui.Column(c).Fill().Background(p.Paper).Children(func() {
		// Sleek 48px studio titlebar
		tb := ui.Row(c).Height(titleBarHeight).Padding(0, 0, 0, 0).AlignItems(ui.Center).
			Background(p.Surface).BorderWidth(0, 0, 1, 0).BorderColor(p.Line).DragWindow()
		if alone {
			tb.Background(p.Paper).BorderColor(p.Paper)
		}
		if runtime.GOOS != "darwin" && tb.WindowDoubleClicked() && a.MainWin != nil {
			a.MainWin.ToggleMaximize()
		}
		tb.Children(func() {
			// Brand zone + collapsible sidebar toggle
			brandW := float32(sidebarWidth)
			if alone {
				ui.Spacer(c)
				a.renderCaptionButtons(c, snap, p)
				return
			}
			if rail {
				brandW = 160
			}
			brandRow := ui.Row(c).Width(brandW).FillHeight().Padding(0, 10, 0, leftPad).Gap(7).AlignItems(ui.Center)
			if !rail {
				brandRow.BorderWidth(0, 1, 0, 0).BorderColor(p.LineSoft)
			}
			brandRow.Children(func() {
				ui.Box(c).Tooltip(cmp.Or(noRoom, "展开 / 收起导航侧栏")).Children(func() {
					toggle := iconBtn(c, IconSidebar, "切换侧栏", "", p).Size(28, 28).Disabled(noRoom != "")
					if toggle.Clicked() {
						a.sidebarCollapsed = !a.sidebarCollapsed
						a.saveTodoViewPrefs()
					}
				})
				if logo := logoSource(); logo != nil {
					ui.Image(c, logo).Size(20, 20).Radius(5)
				}
				ui.Text(c, "汐").FontSize(18).FontWeight(800).TextColor(p.Navy).SingleLine()
			})

			ui.Spacer(c)

			// Right timeline drawer toggle + live timer status chip (opens in-window Focus Stage)
			ui.Row(c).Gap(8).Padding(0, 10, 0, 0).AlignItems(ui.Center).Children(func() {
				if a.activeOverlay == "" {
					a.renderDrawerButton(c, drawer, drawerFits, p)
				}
				if iconBtn(c, IconSearch, "搜索任务", "搜索任务（Ctrl+F）", p).Clicked() {
					a.openSearch()
				}
				a.renderShellTimerChip(c, snap, p)
			})

			a.renderCaptionButtons(c, snap, p)
		})

		a.renderBanner(c, p)
		a.renderRung(c, p)

		// Studio body: Collapsible 196px Ocean-Tide Sidebar + Center Workspace + Optional Right Timeline Drawer
		// (keyed, or it would be another one, without the focus and what is being typed, as a banner shows)
		ui.Row(c.Key("body")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			if !alone {
				a.renderSidebar(c, snap, p, rail)
			}

			// Center unified workspace
			ui.Column(c).Grow(1).MinHeight(0).MinWidth(0).FillHeight().Background(p.Paper).Clip().Children(func() {
				switch a.activeOverlay {
				case "focus":
					a.renderFocusStage(c, snap, p)
				case "calendar":
					a.renderCalendarOverlay(c, p)
				case "settings":
					a.renderSettingsPanel(c, snap, p)
				case "stats":
					a.renderStatsPanel(c, p)
				default:
					a.renderTodoWorkspace(c, snap, p)
				}
			})

			// Optional right-hand live Today Timeline drawer
			if drawer {
				a.renderRightTimelineDrawer(c, p)
			}
		})
	})

	a.renderRestore(c, p)
	a.renderClearAlert(c)
	a.renderSearch(c, p)
	a.renderRoundAsk(c, false)
	a.renderTimerDone(c, snap, p, false)
	a.renderToasts(c)
}

// clockAlone reports whether the Focus Clock has the main window to itself, as it does while a round of focus runs.
// Pausing it brings the sidebar back, and Escape leads to Today.
func (a *App) clockAlone(snap timer.Snapshot) bool {
	return a.activeOverlay == "focus" && snap.Timer.Running && snap.Timer.Phase == "focus"
}

// renderCaptionButtons shows the edge-to-edge caption controls of Windows.
func (a *App) renderCaptionButtons(c *ui.Context, snap timer.Snapshot, p Palette) {
	if runtime.GOOS != "darwin" {
		ui.Row(c).FillHeight().AlignItems(ui.Center).Children(func() {
			minBtn := ui.ButtonBase(c).Width(42).FillHeight().Center().Label("最小化").Tooltip("最小化").
				Transition(colorFadeFast)
			if minBtn.Hovered() {
				minBtn.Background(p.AccentSoft)
			}
			minBtn.Children(func() {
				ui.Icon(c, IconMin).Size(12, 12).TextColor(p.Ink2)
			})
			if minBtn.Clicked() && a.MainWin != nil {
				a.MainWin.Minimize()
			}

			isMax := a.MainWin != nil && a.MainWin.IsMaximized()
			maxIcon := IconMax
			if isMax {
				maxIcon = IconRestore
			}
			// No tooltip here: it would show under the snap layouts, which Windows 11 brings up.
			maxBtn := ui.ButtonBase(c).Width(42).FillHeight().Center().Label("最大化").MaximizeButton().
				Transition(colorFadeFast)
			if maxBtn.Hovered() {
				maxBtn.Background(p.AccentSoft)
			}
			maxBtn.Children(func() {
				ui.Icon(c, maxIcon).Size(12, 12).TextColor(p.Ink2)
			})
			if maxBtn.Clicked() && a.MainWin != nil {
				a.MainWin.ToggleMaximize()
			}

			closeTip := "关闭"
			if snap.Prefs.CloseToTray && a.Tray != nil && a.Tray.Exists() {
				closeTip = "关闭（会留在系统托盘继续计时）"
			}
			clsBtn := ui.ButtonBase(c).Width(44).FillHeight().Center().Label("关闭").Tooltip(closeTip).
				Transition(colorFadeFast)
			clsHov := clsBtn.Hovered()
			if clsHov {
				clsBtn.Background(ui.Hex("#C42B35"))
			}
			clsBtn.Children(func() {
				col := p.Ink2
				if clsHov {
					col = ui.Hex("#FFFFFF")
				}
				ui.Icon(c, IconClose).Size(12, 12).TextColor(col)
			})
			if clsBtn.Clicked() && a.MainWin != nil {
				a.MainWin.Close()
			}
		})
	} else {
		ui.Box(c).Width(10)
	}
}

// fitText shows the window at the text size set in Windows, as far as what must fit into minW by minH still
// does.
func fitText(c *ui.Context, minW, minH float32) {
	want, zoom := c.Preferences().TextScale, c.Zoom()
	if want <= 1 && zoom == 1 {
		return
	}
	w, h := c.Size()
	c.SetZoom(max(1, min(want, w*zoom/minW, h*zoom/minH)))
}

// leave is what Escape does where nothing else wants it: it ends the innermost thing that is open on the
// page, and then leaves the page for the tasks. Dialogs close by themselves.
func (a *App) leave() {
	switch stats := a.activeOverlay == "stats"; {
	case a.activeOverlay == "settings" && a.settingsTab == setDailies && a.editingDid != "":
		a.editingDid = ""
	case stats && a.tlFormOpen:
		a.closeTimeForm()
	case stats && a.tlActionKey != "":
		a.tlActionKey = ""
	case a.activeOverlay == "calendar":
		a.closeCalendar()
	case a.activeOverlay != "":
		a.activeOverlay = ""
	case a.bindPickOpen:
		a.bindPickOpen = false
	case a.plan.task != "":
		a.closePlan()
	case a.editingTaskID != "":
		a.editingTaskID = ""
	case a.editingSubKey != "":
		a.editingSubKey = ""
	case a.subAddTaskID != "":
		a.subAddTaskID = ""
	case a.noteTaskID != "":
		a.noteTaskID = ""
	}
}

// renderDrawerButton opens and closes the timeline beside the tasks. Without room for it, it goes to the one
// on the Stats page.
func (a *App) renderDrawerButton(c *ui.Context, open, fits bool, p Palette) {
	tip := "展开今日时间轴"
	if open {
		tip = "收起今日时间轴"
	} else if !fits {
		tip = "查看今日时间轴"
	}
	b := iconBtn(c, IconTimeline, "切换今日时间轴侧栏", tip, p)
	if open {
		b.Background(p.AccentSoft).Border(1, p.AccentVeil)
	}
	if !b.Clicked() {
		return
	}
	if !fits {
		a.statsTab = 0
		a.navigate("stats")
		return
	}
	a.tlDrawerOpen = !open
	a.markStatsDirty()
	a.saveTodoViewPrefs()
}

const (
	sidebarWidth   = 196
	railWidth      = 56
	railBelowWidth = 900  // below this window width the sidebar always shows as the icon rail
	drawerMinWidth = 1000 // the 280px timeline drawer needs at least this window width
	bothMinWidth   = 1140 // and this one for the full sidebar to stay beside it

	minMainWidth, minMainHeight = 720, 560 // of the main window
)

// navPages lists the main-window pages in sidebar order; Ctrl+1..5 follow the same order.
var navPages = []struct {
	ID    string
	Label string
	Icon  *ui.SVG
}{
	{"", "今日事", IconList},
	{"focus", "专注钟", IconTimer},
	{"calendar", "日历", IconCalendar},
	{"stats", "统计", IconChart},
	{"settings", "设置与备份", IconSettings},
}

// handleGlobalShortcuts wires the keyboard-first paths: Ctrl+1..5 pages, Ctrl+N new task,
// Ctrl+F search, Ctrl+Z undo, Space start / pause. Text inputs and focused buttons consume their own keys first.
func (a *App) handleGlobalShortcuts(c *ui.Context, snap timer.Snapshot) {
	if a.overlayOpen() {
		return
	}
	for i, pg := range navPages {
		if c.Shortcut(ui.Ctrl, ui.Key1+ui.Key(i)) {
			a.navigate(pg.ID)
		}
	}
	if c.Shortcut(ui.Ctrl, ui.KeyN) {
		a.startNewTask()
	}
	if !c.FocusTakesText() && c.Shortcut(ui.Ctrl, ui.KeyZ) {
		a.undoLast(c)
	}
	if c.Shortcut(ui.Ctrl, ui.KeyF) {
		a.openSearch()
	}
	if c.Shortcut(0, ui.KeySpace) && !c.ShortcutRepeated() {
		a.primaryTimerAction(snap, a.activeOverlay == "")
	}
}

func (a *App) renderSidebar(c *ui.Context, snap timer.Snapshot, p Palette, rail bool) {
	doneCount, totalCount := a.todayCount()
	openCount := totalCount - doneCount

	if rail {
		a.renderSidebarRail(c, snap, openCount, p)
		return
	}

	// Clean minimalist studio sidebar matching the quiet paper-and-ocean aesthetic
	ui.Column(c).Width(sidebarWidth).FillHeight().Background(p.Surface).
		BorderWidth(0, 1, 0, 0).BorderColor(p.Line).
		Padding(14, 10, 12, 10).Gap(5).Children(func() {

			navItem := func(id, label string, icon *ui.SVG, badge, hint string) {
				active := a.activeOverlay == id
				item := ui.ButtonBase(c.Key("nav-"+id)).FillWidth().Height(38).Radius(10).
					Padding(0, 11).Transition(cardFadeFast).Label(label).Tooltip(hint)
				hov := item.Hovered()
				if active {
					item.Background(p.Paper).Border(1, p.Line).Shadow(0, 2, 8, 0, p.CardShadow)
				} else if hov {
					item.Background(p.AccentSoft)
				}
				item.Children(func() {
					ui.Row(c).Fill().Gap(9).AlignItems(ui.Center).Children(func() {
						col := p.Ink2
						weight := 600
						if active {
							col = p.BlueDeep
							weight = 700
						} else if hov {
							col = p.Navy
						}
						ui.Icon(c, icon).Size(16.5, 16.5).TextColor(col)
						ui.Text(c, label).FontSize(14).FontWeight(weight).TextColor(col).Grow(1).SingleLine()
						if badge != "" {
							bg, fg := p.CreditBg, p.Ink2
							if id == "focus" {
								_, bg, _, fg = clockLook(snap.Timer, p)
							} else if active {
								bg, fg = p.AccentSoft, p.BlueDeep
							}
							badgeChip(c, badge, bg, fg, ui.Transparent)
						}
					})
				})
				if item.Clicked() {
					a.navigate(id)
				}
			}

			openBadge := ""
			if openCount > 0 {
				openBadge = fmt.Sprint(openCount)
			}
			focusBadge := ""
			if snap.Timer.Running || snap.Timer.Paused {
				focusBadge = dateutil.FmtClock(snap.Timer.LeftSec)
			}

			for i, pg := range navPages {
				badge := ""
				switch pg.ID {
				case "":
					badge = openBadge
				case "focus":
					badge = focusBadge
				case "settings":
					if a.newVersion() != "" {
						badge = "新版"
					}
				}
				navItem(pg.ID, pg.Label, pg.Icon, badge, fmt.Sprintf("Ctrl+%d", i+1))
			}

			ui.Spacer(c)

			// Crisp summary card of today anchored cleanly at the bottom of the sidebar
			ui.Column(c.Key("sidebar-summary")).FillWidth().Padding(12, 11).Radius(13).
				Background(p.Paper).Border(1, p.Line).
				Shadow(0, 4, 14, 0, p.CardShadow).Gap(8).Children(func() {
				ui.Text(c, "今天").FontSize(12).FontWeight(700).TextColor(p.Navy)
				focus, goal := fmt.Sprintf("专注 %d 分钟 · %d 轮", snap.Stats.Minutes, snap.Stats.Rounds), a.goal()
				if goal > 0 {
					focus = "专注 " + a.ofGoal(snap.Stats.Minutes)
				}
				ui.Text(c, focus).FontSize(11).FontFeatures("tnum").TextColor(p.Ink2).SingleLine()
				if goal > 0 {
					ui.Progress(c, min(1, float64(snap.Stats.Minutes)/float64(goal))).FillWidth().Height(4).TextColor(p.BlueDeep).Label("每日目标")
				}
				if totalCount == 0 {
					ui.Text(c, "还没有任务").FontSize(11).TextColor(p.Ink2).SingleLine()
					return
				}
				ui.Textf(c, "完成 %d/%d 项", doneCount, totalCount).
					FontSize(11).FontFeatures("tnum").TextColor(p.Ink2).SingleLine()
				// Pure at-a-glance summary: the pop-out windows are opened from the Focus Clock toolbar.
				ui.Progress(c, float64(doneCount)/float64(totalCount)).FillWidth().Height(4).TextColor(p.BlueDeep)
			})
		})
}

// renderSidebarRail is the 56px icon-only sidebar: navigation stays one click away when the sidebar
// is collapsed or the window is too narrow for the full one.
func (a *App) renderSidebarRail(c *ui.Context, snap timer.Snapshot, openCount int, p Palette) {
	ui.Column(c).Width(railWidth).FillHeight().Background(p.Surface).
		BorderWidth(0, 1, 0, 0).BorderColor(p.Line).
		Padding(14, 0, 12, 0).Gap(5).AlignItems(ui.Center).Children(func() {
		for i, pg := range navPages {
			active := a.activeOverlay == pg.ID
			item := ui.ButtonBase(c.Key("rail-"+pg.ID)).Size(38, 38).Radius(10).Center().
				Transition(cardFadeFast).Label(pg.Label).
				Tooltip(fmt.Sprintf("%s · Ctrl+%d", pg.Label, i+1))
			hov := item.Hovered()
			if active {
				item.Background(p.Paper).Border(1, p.Line).Shadow(0, 2, 8, 0, p.CardShadow)
			} else if hov {
				item.Background(p.AccentSoft)
			}
			// A small dot carries what the full sidebar shows as a badge: open tasks / a live round.
			dot := ui.Transparent
			switch {
			case pg.ID == "focus" && !snap.Timer.Idle:
				dot, _, _, _ = clockLook(snap.Timer, p)
			case pg.ID == "" && openCount > 0:
				dot = p.Blue
			}
			item.Children(func() {
				col := p.Ink2
				if active {
					col = p.BlueDeep
				} else if hov {
					col = p.Navy
				}
				ui.Icon(c, pg.Icon).Size(17, 17).TextColor(col)
				if dot != ui.Transparent {
					ui.Box(c).Absolute().Top(6).Right(6).Size(6, 6).Radius(999).Background(dot)
				}
			})
			if item.Clicked() {
				a.navigate(pg.ID)
			}
		}
	})
}

func (a *App) renderRightTimelineDrawer(c *ui.Context, p Palette) {
	today := a.Todo.TodayKey()
	blocks, _ := a.dayTimelineCached(today)

	ui.Column(c.Key("right-tl-drawer")).Width(280).FillHeight().Padding(18, 16, 14, 16).
		Background(p.Surface).BorderWidth(0, 0, 0, 1).BorderColor(p.Line).
		Transition(drawerTransition).Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "今日时间轴").FontSize(16).FontWeight(700).TextColor(p.Navy)
				ui.Text(c, a.dayWords(today)).FontSize(12).FontFeatures("tnum").TextColor(p.Ink3)
			})
			cls := iconBtn(c, IconClose, "收起时间轴", "收起", p).Size(28, 28)
			if cls.Clicked() {
				a.tlDrawerOpen = false
				a.saveTodoViewPrefs()
			}
		})

		ui.Scroll(c.Key("right-tl-list")).Grow(1).MinHeight(0).Gap(8).Children(func() {
			if len(blocks) == 0 {
				ui.Column(c).FillWidth().Padding(32, 12).Center().Gap(8).Children(func() {
					ui.Box(c).Size(140, 42).Draw(func(pt *ui.Painter, r ui.Rect) {
						a.miniSea.DrawCalmWave(pt, r, p.Dark)
					})
					ui.Text(c, "今天还没有专注时段").FontSize(13).FontWeight(600).TextColor(p.Ink3)
					ui.Text(c, "进入专注钟或点击下方补录").FontSize(12).TextColor(p.Ink4)
				})
				return
			}
			for idx, b := range blocks {
				bCopy := b
				accent := p.Blue
				bg := p.Paper
				bd := p.Line
				dur := blockLength(bCopy)
				if bCopy.Result == "abandoned" {
					accent = p.Warn
					bg = p.TlWarnBg
					bd = p.TlWarnBorder
				}
				card := ui.ButtonBase(c.Key(fmt.Sprintf("rtblk-%d-%s", idx, bCopy.Key))).FillWidth().Radius(10).
					Background(bg).Border(1, bd).Shadow(0, 2, 6, 0, p.CardShadow).Transition(cardFadeFast).
					Clip().Label("查看时段 " + bCopy.Title).Tooltip("点击在完整时间轴中定位或删除")
				if card.Hovered() {
					card.Border(1, p.Blue)
				}
				card.Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
						ui.Box(c).Width(3).FillHeight().Background(accent)
						ui.Column(c).Grow(1).Padding(8, 10).Gap(3).Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
								ui.Text(c, blockSpan(bCopy)).
									Font(FontMono).FontSize(11).FontWeight(600).TextColor(p.BlueDeep).SingleLine()
								ui.Spacer(c)
								ui.Text(c, dur).Font(FontMono).FontSize(11).TextColor(p.Ink3).SingleLine()
							})
							ui.Text(c, bCopy.Title).FontSize(13).FontWeight(600).TextColor(p.Ink).SingleLine()
						})
					})
				})
				if card.Clicked() {
					a.openDay(today, bCopy.Key)
				}
			}
		})

		fullBtn := ui.Button(c, "查看完整 24h 时间轴").FillWidth().Height(34).Radius(9).FontSize(13)
		if fullBtn.Clicked() {
			a.openDay(today, "")
		}
	})
}

func (a *App) renderShellTimerChip(c *ui.Context, snap timer.Snapshot, p Palette) {
	t := snap.Timer
	// Today and the Focus Clock show the clock themselves.
	if a.activeOverlay == "" && a.Todo.IsToday() || a.activeOverlay == "focus" || t.Idle && t.Phase == "focus" {
		return
	}
	dotCol, chipBg, chipBorder, textCol := clockLook(t, p)
	statusText := clockState(t)
	if !t.Idle {
		statusText += " · " + dateutil.FmtClock(t.LeftSec)
	}

	chip := ui.ButtonBase(c).Height(32).Padding(0, 12).Radius(999).Background(chipBg).Border(1, chipBorder).
		Transition(colorFadeFast).Label("打开专注钟状态条").Tooltip("打开专注钟")
	if chip.Hovered() {
		chip.Border(1, p.Blue)
	}
	chip.Children(func() {
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			statusDot(c, 6.5, dotCol, t.Running, snap.Prefs.Motion)
			if t.Task != nil && t.Task.Title != "" {
				ui.Text(c, t.Task.Title).FontSize(13).FontWeight(700).TextColor(p.Navy).MaxWidth(120).SingleLine()
				ui.Text(c, "·").FontSize(13).TextColor(p.Ink4)
			}
			ui.Text(c, statusText).Font(FontMono).FontSize(12).FontWeight(700).TextColor(textCol).SingleLine()
		})
	})
	if chip.Clicked() {
		a.navigate("focus")
	}
}
