package uiapp

import (
	"fmt"
	"time"

	"github.com/Stars76/Xi/internal/store"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo/ui"
)

// renderFocusStage renders the unified in-window immersive Focus Stage:
// full character ocean + floating rolling countdown + bound task with live subtask checkboxes + 1-click PiP pop-out.
func (a *App) renderFocusStage(c *ui.Context, snap timer.Snapshot, p Palette) {
	t := snap.Timer
	prefs := snap.Prefs

	if t.AwaitPlan && !a.timerShowSetup {
		a.openClockDialog(&a.timerShowSetup, false)
	}

	remainRatio := 1.0
	if t.TotalSec > 0 {
		remainRatio = float64(t.LeftMs) / float64(int64(t.TotalSec)*1000)
	}

	// Resolve bound task live from its exact day bucket (works even if Todo is viewing a historical day!)
	var boundTask *store.Task
	var boundTaskDay string
	if t.Task != nil {
		boundTaskDay = t.Task.Day
		if boundTaskDay == "" {
			boundTaskDay = a.Todo.TodayKey()
		}
		for _, tk := range a.Todo.TasksForDay(boundTaskDay) {
			if tk.ID == t.Task.ID {
				cp := tk
				boundTask = &cp
				break
			}
		}
	}

	// Layer 0: Full-bleed interactive character ocean (with synchronized weather, lighting & encounters)
	sc := a.seaSceneSnapshot()
	effWeather := a.effectiveWeather()

	// One flat paper colour behind the sea: the water is made of glyphs alone.
	root := ui.Box(c).Fill().Background(p.Paper).Clip()
	px, py, pIn := root.PointerPosition()
	if root.Clicked() {
		a.handleOceanClick(root, px, py, false)
	}
	root.Children(func() {
		seaBox := ui.Box(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(0).PassThrough()
		var dry dryPlace // for the countdown, built further down
		a.stageSea.Draw(c, seaBox, SeaView{
			RemainRatio:  remainRatio,
			RemainSec:    t.LeftSec,
			Running:      t.Running,
			Paused:       t.Paused,
			Idle:         t.Idle,
			Motion:       prefs.Motion,
			HighContrast: a.highContrast(c),
			Dark:         p.Dark,
			ReduceMotion: c.Preferences().ReduceMotion,
			PointerX:     px,
			PointerY:     py,
			PointerIn:    pIn,
			Weather:      effWeather,
			TimeLighting: sc.TimeLighting,
			EncountersOn: sc.EncountersOn,
			TodayMinutes: snap.Stats.Minutes,
			TodayRounds:  snap.Stats.Rounds,
			Now:          a.liveNow(),
			OnEncounter:  a.recordNaturalEncounter,
			MaxFPS:       frameCap(c, restFPS),
			Sky:          PagePadTop + 36,
			Dry:          &dry,
		})

		// Layer 2: Foreground immersive stage
		ui.Column(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(2).Padding(PagePadTop, PagePadX, 22, PagePadX).Children(func() {
			// Focus Clock top header
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				pageTitle(c, "专注", "钟", p)

				// Status pill
				dotCol, _, _, _ := clockLook(t, p)
				ui.Row(c).Height(26).Padding(0, 10).Radius(999).Background(p.TimerChipBg).Border(1, p.BorderSubtle).
					Gap(6).AlignItems(ui.Center).Children(func() {
					statusDot(c, 6, dotCol, t.Running, prefs.Motion)
					ui.Text(c, clockState(t)).FontSize(12).FontWeight(700).TextColor(p.Ink2).SingleLine()
				})

				ui.Spacer(c)

				// Ocean Scene & Encounter Atlas trigger
				sceneBtn := stageToolBtn(c, IconScene, sceneBadge(sc, a.now()), "海域场景", "天气、天色与海洋图鉴", a.sceneModalOpen, p)
				if sceneBtn.Clicked() {
					a.sceneModalOpen = true
				}

				if stageToolBtn(c, IconPiP, "小窗", "弹出小窗", "弹出置顶的小窗，还能再收成一根细条", false, p).Clicked() {
					a.OpenTimerWindow()
				}

				setBtn := timerBarBtn(c, IconSettings, "专注钟设置", "专注钟设置", a.timerShowSet, false, p)
				if setBtn.Clicked() {
					a.openClockDialog(&a.timerShowSet, false)
				}
			})

			// Center floating numeral + primary controls. They keep their height: in a low window the card gives way.
			ui.Spacer(c)
			ui.Column(c).Shrink(0).FillWidth().Center().Gap(14).Children(func() {
				a.renderCountdown(c, snap, false, &dry, p)
				a.renderRoundName(c, t, false, &dry, p)
				ui.Row(c).Margin(4, 0, 0, 0).Gap(10).AlignItems(ui.Center).Children(func() {
					mainBtn := primaryBtn(c, startLabel(t), 14.5, p).Height(42).Padding(0, 30).Radius(11).Tooltip("空格")
					if mainBtn.Clicked() {
						a.startOrPause(t)
					}
					beside := func(text string) ui.Element {
						b := ui.ButtonBase(c.Key(text)).Height(42).Padding(0, 18).Radius(11).
							Background(p.TimerChipBg).Border(1, p.Line).Transition(colorFadeFast).Label(text)
						if b.Hovered() {
							b.Border(1, p.Blue)
						}
						b.Children(func() {
							ui.Text(c, text).FontSize(14).FontWeight(600).TextColor(p.Ink2).SingleLine()
						})
						return b
					}
					if onBreak(t) && beside("延长 5 分钟").Clicked() {
						a.extendBreak()
					}
					if t.Phase != "focus" && beside("跳过休息").Clicked() {
						a.skipBreak()
					}
					if endings(t) != nil {
						a.endsRound(beside("结束"), t, false)
					}
				})
			})

			ui.Spacer(c).MinHeight(12)

			// Bottom unified Task Context Card (live subtasks checklist OR 1-click task binder!)
			bottom := ui.Row(c.Key("stage-bottom")).FillWidth().MinHeight(0).Justify(ui.Center).AlignItems(ui.Stretch)
			a.keepClear(c, bottom)
			bottom.Children(func() {
				if boundTask != nil {
					a.renderStageBoundTaskCard(c, boundTaskDay, *boundTask, p)
				} else {
					a.renderStageQuickBindStrip(c, p)
				}
			})
		})
	})
	a.renderTimerSetup(c, snap, p, false)
	a.renderTimerSettings(c, snap, p, false)
	a.renderSeaSceneModal(c, p)
}

// stageToolBtn is the one icon+label button style used across the Focus Clock toolbar.
func stageToolBtn(c *ui.Context, icon *ui.SVG, text, label, tip string, active bool, p Palette) ui.Element {
	b := ui.ButtonBase(c).Height(32).Padding(0, 11).Radius(9).
		Background(p.TimerChipBg).Border(1, p.Line).Transition(colorFadeFast).
		Label(label).Tooltip(tip)
	if active {
		b.Background(p.AccentSoft).Border(1, p.Blue)
	} else if b.Hovered() {
		b.Border(1, p.Blue)
	}
	b.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon).Size(14, 14).TextColor(p.BlueDeep)
			ui.Text(c, text).FontSize(13).FontWeight(600).TextColor(p.Navy).SingleLine()
		})
	})
	return b
}

func (a *App) renderStageBoundTaskCard(c *ui.Context, taskDay string, task store.Task, p Palette) {
	ui.Column(c.Key("stage-bound-card")).FillWidth().MaxWidth(540).Padding(13, 16).Radius(14).
		Background(p.Paper).Border(1, p.Line).Shadow(0, 8, 24, 0, p.CardShadow).Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			cb := a.circleCheck(c.Key("stg-cb-"+task.ID), task.ID, task.Done, 22, "舞台完成 "+task.Title, p)
			if cb.Clicked() {
				willDone := !task.Done
				a.Todo.ToggleTaskInDay(taskDay, task.ID)
				if willDone {
					a.checkRippleID = task.ID
					a.checkRippleAt = time.Now()
					a.stageSea.PulseTaskWave(a.now())
				}
				if day, _, ok := a.Todo.Find(task.ID); ok {
					a.Timer.MoveTask(task.ID, day) // one without a day is done today
				}
				a.markStatsDirty()
			}
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Text(c, "这一轮在做").FontSize(11).FontWeight(700).TextColor(p.BlueDeep)
				ttl := ui.Text(c, task.Title).FontSize(14).FontWeight(700).SingleLine()
				if task.Done {
					ttl.TextColor(p.Ink3).Strikethrough()
				} else {
					ttl.TextColor(p.Ink)
				}
			})
			if len(task.Subtasks) > 0 {
				subDone := 0
				for _, s := range task.Subtasks {
					if s.Done {
						subDone++
					}
				}
				badgeChip(c, fmt.Sprintf("%d/%d 步骤", subDone, len(task.Subtasks)), p.AccentSoft, p.BlueDeep, ui.Transparent)
			}
			other := ui.ButtonBase(c).Padding(4, 9).Radius(7).Background(p.Surface).Border(1, p.LineSoft).
				Transition(colorFadeFast).Label("换一个任务").Tooltip("这一轮改记在别的任务名下，或者不记")
			if other.Hovered() {
				other.Border(1, p.Blue)
			}
			other.Children(func() {
				ui.Text(c, "换一个").FontSize(12).FontWeight(600).TextColor(p.Ink3).SingleLine()
			})
			if other.Clicked() {
				a.Timer.Command("unbindTask")
			}
		})

		if task.Note != "" {
			noteText(c, task.Note, 12, 2, p).Margin(0, 0, 0, 32)
		}
		if len(task.Subtasks) > 0 {
			ui.Scroll(c.Key("stage-sub-scroll")).MaxHeight(108).Gap(5).Padding(4, 0, 0, 32).Children(func() {
				for _, sub := range task.Subtasks {
					ui.Row(c.Key("stg-sub-"+sub.ID)).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						scb := a.circleCheck(c.Key("stg-scb-"+sub.ID), "", sub.Done, 18, "舞台步骤 "+sub.Title, p)
						if scb.Clicked() {
							a.Todo.ToggleSubtaskInDay(taskDay, task.ID, sub.ID)
						}
						st := ui.Text(c, sub.Title).FontSize(13).Grow(1).SingleLine()
						if sub.Done {
							st.TextColor(p.Ink3).Strikethrough()
						} else {
							st.TextColor(p.Ink2)
						}
					})
				}
			})
		}
	})
}

// renderStageQuickBindStrip offers the open tasks of today to focus on. It shows the first three, which keep it
// to a line, and all of them on demand, to scroll through so that the clock and its button stay in view.
func (a *App) renderStageQuickBindStrip(c *ui.Context, p Palette) {
	const few = 3
	today := a.Todo.TodayKey()
	var open []store.Task
	for _, t := range a.Todo.TasksForDay(today) {
		if !t.Done {
			open = append(open, t)
		}
	}
	if len(open) == 0 {
		return
	}
	more := len(open) - few
	if !a.stageBindAll && more > 0 {
		open = open[:few]
	}
	pill := func(key, label string) ui.Element {
		b := ui.ButtonBase(c.Key("qbind-"+key)).Height(28).Padding(0, 11).Radius(999).
			Background(p.Surface).Border(1, p.Line).Transition(colorFadeFast).Label(label)
		if b.Hovered() {
			b.Background(p.AccentSoft).Border(1, p.Blue)
		}
		return b
	}
	pills := func() {
		for _, t := range open {
			b := pill(t.ID, "这一轮做 "+t.Title)
			b.Children(func() {
				ui.Text(c, t.Title).FontSize(12).FontWeight(600).TextColor(p.Ink).MaxWidth(150).SingleLine()
			})
			if b.Clicked() {
				a.stageBindAll = false
				a.focusOn(c, t.ID, today, func() {})
			}
		}
	}
	toggle := func() {
		if more <= 0 {
			return
		}
		text, label := fmt.Sprintf("其余 %d 项", more), "展开全部今日任务"
		if a.stageBindAll {
			text, label = "收起", "收起今日任务"
		}
		b := pill("more", label).Background(p.AccentSoft).Border(1, p.AccentVeil).Expanded(a.stageBindAll)
		b.Children(func() {
			ui.Text(c, text).FontSize(12).FontWeight(700).TextColor(p.BlueDeep).SingleLine()
		})
		if b.Clicked() {
			a.stageBindAll = !a.stageBindAll
		}
	}
	strip := ui.Column(c.Key("quick-bind")).FillWidth().MaxWidth(620).Padding(10, 14).Radius(13).
		Background(p.Paper).Border(1, p.Line).Shadow(0, 6, 18, 0, p.CardShadow).Gap(8)
	ask := "从哪件事开始？"
	if t := a.Timer.Snapshot().Timer; !t.Idle && t.Phase == "focus" {
		ask = "这一轮在做什么？"
	}
	title := func() {
		ui.Text(c, ask).FontSize(12).FontWeight(700).TextColor(p.Ink3).SingleLine().Shrink(0)
	}
	strip.Children(func() {
		if !a.stageBindAll || more <= 0 {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				title()
				pills()
				toggle()
			})
			return
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			title()
			ui.Spacer(c)
			toggle()
		})
		ui.Scroll(c.Key("quick-bind-all")).MaxHeight(66).Children(func() {
			ui.Row(c).FillWidth().Padding(0, 10, 0, 0).Gap(8).AlignItems(ui.Center).Wrap().Children(pills)
		})
	})
}
