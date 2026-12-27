package uiapp

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Stars76/Xi/internal/store"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo/ui"
)

// The settings: a page for each kind of them, with a card for what belongs together and a row for each setting.

const (
	setGeneral = iota
	setFocus
	setDailies
	setTemplates
	setKeys
	setData
)

func (a *App) renderSettingsPanel(c *ui.Context, snap timer.Snapshot, p Palette) {
	ui.Column(c).Fill().AlignItems(ui.Center).Background(p.Paper).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(780).Grow(1).MinHeight(0).Padding(PagePadTop, PagePadX, 0, PagePadX).Gap(14).Children(func() {
			ui.Row(c).FillWidth().Height(40).AlignItems(ui.Center).Gap(10).Children(func() {
				plainTitle(c, "设置与备份", p).Shrink(0)
				ui.Spacer(c)
				ui.Segmented(c, &a.settingsTab, "通用", "专注", "重复任务", "笔记模板", "快捷键", "数据与关于").Label("设置的分类").Shrink(0)
			})

			// Each page begins at its top, and has the scroll bar in the gutter.
			ui.Scroll(c.Key(fmt.Sprint("settings-", a.settingsTab))).Grow(1).MinHeight(0).Margin(0, -14, 0, -6).
				Padding(4, 14, 24, 6).Gap(22).Children(func() {
				switch a.settingsTab {
				case setFocus:
					a.renderFocusSettings(c, snap.Prefs, p)
				case setDailies:
					settingCard(c, "重复任务", p, func() { a.renderDailies(c, p) })
				case setTemplates:
					settingCard(c, "笔记模板", p, func() { a.renderTemplates(c, p) })
				case setKeys:
					a.renderKeySettings(c, p)
				case setData:
					a.renderDataSettings(c, p)
				default:
					a.renderGeneralSettings(c, snap.Prefs, p)
				}
			})
		})
	})
}

// settingCard is a card for settings that belong together, with its title above it. A line parts its rows.
func settingCard(c *ui.Context, title string, p Palette, rows func()) {
	ui.Column(c.Key("set-" + title)).FillWidth().Gap(9).Children(func() {
		ui.Text(c, title).FontSize(16).FontWeight(700).TextColor(p.Navy)
		ui.Column(c).FillWidth().Padding(5, 18).Radius(14).Background(p.Paper).Border(1, p.Line).
			Shadow(0, 4, 14, 0, p.CardShadow).Children(func() {
			ui.Column(c).FillWidth().Dividers(1, p.LineSoft).Children(rows)
		})
	})
}

// settingRow is a row of a card: what it sets, a line to explain that unless it is "", and the control.
func settingRow(c *ui.Context, title, hint string, p Palette, control func()) {
	ui.Row(c.Key("row-"+title)).FillWidth().MinHeight(54).Padding(9, 0).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(14).FontWeight(500).TextColor(p.Ink)
			if hint != "" {
				ui.Text(c, hint).FontSize(12).TextColor(p.Ink3)
			}
		})
		control()
	})
}

// onOff is the switch of a setting that is on or off.
func onOff(c *ui.Context, label string, on bool, set func(bool)) {
	if ui.Switch(c.Key("sw-"+label), &on).Label(label).Changed() {
		set(on)
	}
}

func (a *App) renderGeneralSettings(c *ui.Context, prefs timer.Prefs, p Palette) {
	settingCard(c, "外观", p, func() {
		settingRow(c, "主题", "主窗口和小窗一起换。", p, func() { a.themeChoice(c, prefs) })
		settingRow(c, "动画", "舒缓动得少一些，也更省电；关闭后海面静止。", p, func() { a.motionChoice(c, prefs) })
		settingRow(c, "高对比度", "文字和线条更分明，海面也安静下来。Windows 开着对比度主题时一直如此。", p, func() {
			onOff(c, "高对比度", prefs.HighContrast, func(v bool) { a.Timer.SetPrefs(timer.PrefsPatch{HighContrast: &v}) })
		})
	})
	settingCard(c, "启动与托盘", p, func() {
		if AutostartSupported() {
			if !a.autostartLoaded {
				a.autostartOn = IsAutostartEnabled()
				a.autostartLoaded = true
			}
			settingRow(c, "开机自启", "开机后静默启动，待在任务栏右侧的托盘里。", p, func() {
				onOff(c, "开机自启", a.autostartOn, func(on bool) {
					if err := SetAutostartEnabled(on, a.launch.UserData); err != nil {
						c.Toast("开机自启设置失败：" + err.Error())
						return
					}
					a.autostartOn = on
					if on {
						c.Toast("已开启开机静默自启")
					} else {
						c.Toast("已关闭开机自启")
					}
				})
			})
		}
		settingRow(c, "托盘图标", "在任务栏右侧显示图标，右键可以记一件事、开始专注。", p, func() {
			onOff(c, "托盘图标", prefs.Tray, func(v bool) {
				a.Timer.SetPrefs(timer.PrefsPatch{Tray: &v})
				a.showTray(v)
			})
		})
		if prefs.Tray {
			settingRow(c, "关闭窗口后继续运行", "点 × 只是收进托盘，计时和闹钟照常。要退出，在托盘图标上点右键。", p, func() {
				onOff(c, "关闭窗口后继续运行", prefs.CloseToTray, func(v bool) { a.Timer.SetPrefs(timer.PrefsPatch{CloseToTray: &v}) })
			})
		}
	})
}

func (a *App) renderFocusSettings(c *ui.Context, prefs timer.Prefs, p Palette) {
	row := func(title, hint string, control func()) { settingRow(c, title, hint, p, control) }
	settingCard(c, "时长与目标", p, func() {
		a.lengthRows(c, prefs, 14, p, row)
		row("多轮计划", "专注和休息自动接上，比如 25 分钟 4 轮。换回单轮也在这里。", func() {
			if outlineBtn(c, "选择与修改…", 13, p).Label("选择与修改多轮计划").Clicked() {
				a.navigate("focus")
				a.openClockDialog(&a.timerShowSetup, false)
			}
		})
	})
	settingCard(c, "提醒与显示", p, func() { a.signalRows(c, prefs, row) })
	settingCard(c, "海面与小窗", p, func() {
		row("海域场景", "天气、天色、环境音，还有海洋图鉴。", func() {
			if outlineBtn(c, "布置…", 13, p).Label("布置海域场景").Clicked() {
				a.navigate("focus")
				a.sceneModalOpen = true
			}
		})
		row("小窗", "置顶在其他窗口上方，还能收成一根细条。", func() {
			if outlineBtn(c, "打开", 13, p).Label("打开小窗").Clicked() {
				a.OpenTimerWindow()
			}
		})
	})
}

// lengthRows and signalRows are the rows for the settings of the clock, which the dialog in the floating window has
// too. The row is drawn by whoever calls them.
func (a *App) lengthRows(c *ui.Context, prefs timer.Prefs, fs float32, p Palette, row func(title, hint string, control func())) {
	for _, r := range []struct {
		title, hint string
		sec, step   int
		patch       func(sec *int) timer.PrefsPatch
	}{
		{"专注", "一轮有多长，在专注钟上也能直接改。", prefs.Phases.Focus, 5, func(sec *int) timer.PrefsPatch { return timer.PrefsPatch{FocusSec: sec} }},
		{"短休息", "一轮之后歇多久。", prefs.Phases.Short, 1, func(sec *int) timer.PrefsPatch { return timer.PrefsPatch{ShortSec: sec} }},
		{"长休息", "每 4 轮之后换成它。", prefs.Phases.Long, 5, func(sec *int) timer.PrefsPatch { return timer.PrefsPatch{LongSec: sec} }},
	} {
		row(r.title, r.hint, func() {
			mins := (r.sec + 30) / 60
			if numberField(c, r.title, "分钟", &mins, 1, store.MaxPhaseMin, r.step, fs, p) {
				sec := mins * 60
				a.Timer.SetPrefs(r.patch(&sec))
			}
		})
	}
	row("每日目标", "一天想专注多少分钟，填 0 就不设。", func() {
		goal := a.goal()
		if numberField(c, "每日目标", "分钟", &goal, 0, store.MaxGoalMin, 30, fs, p) {
			a.setGoal(goal)
		}
	})
}

func (a *App) signalRows(c *ui.Context, prefs timer.Prefs, row func(title, hint string, control func())) {
	for _, r := range []struct {
		title, hint string
		on          bool
		patch       func(on *bool) timer.PrefsPatch
	}{
		{"提示音", "一轮结束、休息结束和闹钟到点时响一声。", prefs.Sound, func(on *bool) timer.PrefsPatch { return timer.PrefsPatch{Sound: on} }},
		{"系统通知", "一轮结束、休息结束时弹出通知。任务的闹钟总会通知。", prefs.Notify, func(on *bool) timer.PrefsPatch { return timer.PrefsPatch{Notify: on} }},
		{"显示秒", "关掉以后，倒计时只看分钟。", prefs.ShowSeconds, func(on *bool) timer.PrefsPatch { return timer.PrefsPatch{ShowSeconds: on} }},
	} {
		row(r.title, r.hint, func() {
			onOff(c, r.title, r.on, func(v bool) { a.Timer.SetPrefs(r.patch(&v)) })
		})
	}
}

// choice is a setting that is one of a few, each with its name.
func choice(c *ui.Context, label, now string, values, names []string, set func(string)) {
	i := 0
	for k, v := range values {
		if v == now {
			i = k
		}
	}
	if ui.Segmented(c, &i, names...).Label(label).Shrink(0).Changed() {
		set(values[i])
	}
}

func (a *App) themeChoice(c *ui.Context, prefs timer.Prefs) {
	choice(c, "主题", prefs.Theme, []string{"light", "dark", "system"}, []string{"浅色", "深色", "跟随系统"}, func(v string) {
		a.Timer.SetPrefs(timer.PrefsPatch{Theme: &v})
	})
}

func (a *App) motionChoice(c *ui.Context, prefs timer.Prefs) {
	choice(c, "动画", prefs.Motion, []string{"full", "calm", "off"}, []string{"流畅", "舒缓", "关闭"}, func(v string) {
		a.Timer.SetPrefs(timer.PrefsPatch{Motion: &v})
	})
}

func (a *App) renderKeySettings(c *ui.Context, p Palette) {
	keys := func(title, hint, keys string) { settingRow(c, title, hint, p, func() { keyCaps(c, keys, p) }) }
	settingCard(c, "在任何程序里都有效", p, func() { a.renderGlobalKeys(c, p) })
	settingCard(c, "在汐的窗口里", p, func() {
		keys("开始、暂停或继续专注", "小窗里也一样。", "空格")
		keys("新建任务", "加到正在看的那一天。", "Ctrl N")
		keys("搜索", "所有日子的任务、步骤和备注。", "Ctrl F")
		keys("切换页面", "今日事、专注钟、日历、统计、设置。", "Ctrl 1 … 5")
		keys("撤销", "删除、改期、补录、恢复默认……都能一步步退回。", "Ctrl Z")
		keys("关闭浮层，取消编辑", "再按一次回到今日事。", "Esc")
	})
	settingCard(c, "用 Tab 移到一项任务上以后", p, func() {
		keys("勾选", "", "空格")
		keys("修改标题", "", "F2")
		keys("删除", "", "Delete")
		keys("往上、往下移", "", "Alt ↑ ↓")
		keys("更多操作", "加步骤、写备注、改日期、设闹钟与重复。用鼠标时，在任务上点右键。", "Shift F10")
	})
}

// keyCaps shows keys as they are on the keyboard, given with spaces between them.
func keyCaps(c *ui.Context, keys string, p Palette) {
	ui.Row(c).Shrink(0).Gap(5).AlignItems(ui.Center).Children(func() {
		for _, k := range strings.Fields(keys) {
			if k == "…" {
				ui.Text(c, k).FontSize(12).TextColor(p.Ink3)
				continue
			}
			ui.Row(c).Height(25).MinWidth(27).Padding(0, 8).Radius(6).Center().Background(p.Surface).
				BorderWidth(1, 1, 2, 1).BorderColor(p.BorderMid).Children(func() {
				ui.Text(c, k).FontSize(12).FontWeight(600).TextColor(p.Ink2).SingleLine()
			})
		}
	})
}

func (a *App) renderDataSettings(c *ui.Context, p Palette) {
	settingCard(c, "备份与恢复", p, func() {
		settingRow(c, "备份到文件", "数据都在这台电脑上，不会上传。换电脑时，把导出的文件在那边恢复。", p, func() {
			if primaryBtn(c, "导出备份", 13, p).Clicked() {
				a.LaunchExportDialog()
			}
		})
		settingRow(c, "用备份恢复", "先看里面有什么，再决定怎么恢复。", p, func() {
			if outlineBtn(c, "从文件恢复…", 13, p).Clicked() {
				a.LaunchImportPicker()
			}
		})
		settingRow(c, "重新开始", "清空之前会自动留一份备份。", p, func() {
			if ui.Button(c, "清空全部数据…").Height(32).Padding(0, 14).Radius(9).FontSize(13).TextColor(p.Danger).Clicked() {
				a.clearAskOpen = true
			}
		})
	})
	settingCard(c, "自动备份", p, func() { a.renderBackups(c, p) })
	settingCard(c, "文件位置", p, func() {
		ui.Column(c).FillWidth().Padding(12, 0).Gap(10).Children(func() {
			ui.Text(c, a.Store.Dir()).Font(FontMono).FontSize(12).TextColor(p.Ink2).Selectable()
			if rec, _ := a.recoveryInfo(); len(rec.Corrupt) > 0 {
				ui.Textf(c, "里面还留着 %d 份损坏过的数据，供找回内容用。", len(rec.Corrupt)).FontSize(12).TextColor(p.Ink3)
			}
			ui.Row(c).Gap(8).Wrap().Children(func() {
				for _, dir := range [][2]string{{"打开数据文件夹", a.Store.Dir()}, {"打开备份文件夹", a.Store.BackupDir()}, {"打开日志文件夹", filepath.Dir(a.Log.Path())}} {
					if ui.Button(c, dir[0]).Height(28).Padding(0, 12).FontSize(12).Clicked() {
						a.openFolder(dir[1])
					}
				}
			})
		})
	})
	settingCard(c, "关于汐", p, func() { a.renderAbout(c, p) })
	a.renderLicenses(c, p)
}
