package uiapp

import (
	"fmt"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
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

				// Pop-out windows: the single home for PiP and the floating pill
				pipBtn := stageToolBtn(c, IconPiP, "画中画", "弹出画中画", "弹出置顶的小窗，与这里共享同一片海", false, p)
				if pipBtn.Clicked() {
					a.showFloating(false)
				}

				pillBtn := stageToolBtn(c, IconCompact, "灵动条", "弹出灵动条", "弹出置顶的细条，只留时间和按钮", false, p)
				if pillBtn.Clicked() {
					a.showFloating(true)
				}

				setBtn := timerBarBtn(c, IconSettings, "专注钟设置", "专注钟设置", a.timerShowSet, false, p)
				if setBtn.Clicked() {
					a.openClockDialog(&a.timerShowSet, false)
				}
			})

			// Center floating numeral + primary controls
			ui.Column(c).Grow(1).FillWidth().Center().Gap(16).Children(func() {
				timeStr := dateutil.FmtDuration(t.LeftSec, prefs.ShowSeconds)
				winW, winH := c.Size()
				size := countdownFor(winW*0.115, winH*0.155, 92, 168)
				numWrap := ui.Column(c).Center().Gap(6)
				strong, weight := a.highContrast(c), 600
				if strong {
					numWrap.Padding(14, 30).Radius(20).Background(p.TimerHCBack).Border(1, p.Line)
					weight = 800
				}
				numWrap.Children(func() {
					digits := rollDigits(c, ui.Text(c, timeStr).Font(FontNum).FontSize(float32(size)).LineHeight(1).FontWeight(weight).
						FontFeatures("tnum").TextColor(p.Navy).SingleLine(), prefs.Motion)
					if !strong {
						dry.hold(digits, p, size.ink)
					}
					if t.Plan != nil {
						line := ui.Textf(c, "%s · 第 %d / %d 段", t.Plan.Name, t.Plan.Index+1, t.Plan.Total).
							FontSize(13).FontWeight(700).TextColor(p.BlueDeep)
						if !strong {
							dry.hold(line, p, wholeLine)
						}
					}
				})

				// Clean centered control pill
				setupText := fmt.Sprintf("%d 分钟", (t.TotalSec+30)/60)
				if t.Plan != nil {
					setupText = t.Plan.Name
				}
				primaryLabel := "开始专注"
				if t.Phase != "focus" {
					primaryLabel = "开始休息"
				}
				if t.Running {
					primaryLabel = "暂停"
				} else if t.Paused {
					primaryLabel = "继续"
				}

				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					planBtn := ui.ButtonBase(c).Height(40).Padding(0, 16).Radius(11).
						Background(p.TimerChipBg).Border(1, p.Line).Shadow(0, 2, 8, 0, p.CardShadow).
						Transition(colorFadeFast).Label("选择计划 " + setupText)
					if planBtn.Hovered() {
						planBtn.Border(1, p.Blue)
					}
					planBtn.Children(func() {
						ui.Text(c, setupText).FontSize(14).FontWeight(600).TextColor(p.Ink).SingleLine()
					})
					if planBtn.Clicked() {
						a.openClockDialog(&a.timerShowSetup, false)
					}

					mainBtn := primaryBtn(c, primaryLabel, 14.5, p).Height(40).Padding(0, 24).Radius(11).Tooltip("空格")
					if mainBtn.Clicked() {
						if t.Running {
							a.Timer.Command("pause")
						} else {
							a.Timer.Command("start")
						}
					}

					if t.Phase != "focus" {
						for _, act := range []struct {
							text string
							do   func()
						}{{"延长 5 分钟", a.extendBreak}, {"跳过休息", a.skipBreak}} {
							if t.Idle && act.text != "跳过休息" {
								continue // a break that has not begun gets no longer
							}
							b := ui.ButtonBase(c.Key(act.text)).Height(40).Padding(0, 15).Radius(11).
								Background(p.TimerChipBg).Border(1, p.Line).Transition(colorFadeFast).Label(act.text)
							if b.Hovered() {
								b.Border(1, p.Blue)
							}
							b.Children(func() {
								ui.Text(c, act.text).FontSize(14).FontWeight(600).TextColor(p.Ink2).SingleLine()
							})
							if b.Clicked() {
								act.do()
							}
						}
					}

					if !t.Idle {
						rstBtn := ui.ButtonBase(c).Height(40).Padding(0, 15).Radius(11).
							Background(p.TimerChipBg).Border(1, p.Line).Transition(colorFadeFast).
							Label("重置计时")
						rstText, rstCol := "重置", p.Ink2
						if a.resetArmed() {
							rstText, rstCol = "确认放弃本轮", p.Danger
							rstBtn.Border(1, p.Danger).Tooltip("本轮会记为中断，再点一次确认")
						} else if rstBtn.Hovered() {
							rstBtn.Border(1, p.Blue)
						}
						rstBtn.Children(func() {
							ui.Text(c, rstText).FontSize(14).FontWeight(600).TextColor(rstCol).SingleLine()
						})
						if rstBtn.Clicked() {
							a.requestReset(snap)
						}
					}
				})
			})

			// Bottom unified Task Context Card (live subtasks checklist OR 1-click task binder!)
			bottom := ui.Row(c.Key("stage-bottom")).FillWidth().Justify(ui.Center)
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
				a.markStatsDirty()
			}
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Text(c, "当前任务").FontSize(11).FontWeight(700).TextColor(p.BlueDeep)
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
			unbind := ui.ButtonBase(c).Padding(4, 9).Radius(7).Background(p.Surface).Border(1, p.LineSoft).
				Transition(colorFadeFast).Label("解绑任务").Tooltip("这一轮不再记在它名下")
			if unbind.Hovered() {
				unbind.Border(1, p.Blue)
			}
			unbind.Children(func() {
				ui.Text(c, "解绑").FontSize(12).FontWeight(600).TextColor(p.Ink3).SingleLine()
			})
			if unbind.Clicked() {
				a.Timer.Command("unbindTask")
			}
		})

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
			b := pill(t.ID, "绑定 "+t.Title)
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
	title := func() {
		ui.Text(c, "绑定今日任务").FontSize(12).FontWeight(700).TextColor(p.Ink3).SingleLine().Shrink(0)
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
