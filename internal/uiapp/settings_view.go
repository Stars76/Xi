package uiapp

import (
	"path/filepath"

	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderSettingsPanel(c *ui.Context, snap timer.Snapshot, p Palette) {
	ui.Column(c).Fill().AlignItems(ui.Center).Background(p.Paper).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(780).Grow(1).MinHeight(0).Padding(PagePadTop, PagePadX, 18, PagePadX).Gap(14).Children(func() {
			ui.Row(c).FillWidth().Height(40).AlignItems(ui.Center).Gap(10).Children(func() {
				plainTitle(c, "设置与备份", p)
			})

			ui.Scroll(c.Key("settings-scroll")).TrackScroll(&a.settingsScrl).Grow(1).MinHeight(0).Padding(4, 12, 4, 6).Margin(0, 0, 0, -6).Gap(18).Children(func() {
			// 1) Theme
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, "外观主题").FontSize(16).FontWeight(700).TextColor(p.Navy)
					ui.Text(c, "浅色、深色或跟随系统，主窗与专注钟小窗同步生效。").FontSize(13).TextColor(p.Ink3)
				})
				themeIdx := 0
				switch snap.Prefs.Theme {
				case "dark":
					themeIdx = 1
				case "system":
					themeIdx = 2
				}
				if ui.Segmented(c, &themeIdx, "浅色", "深色", "跟随系统").Label("外观主题").Changed() {
					modes := []string{"light", "dark", "system"}
					m := modes[themeIdx]
					a.Timer.SetPrefs(timer.PrefsPatch{Theme: &m})
				}
			})

			if AutostartSupported() {
				if !a.autostartLoaded {
					a.autostartOn = IsAutostartEnabled()
					a.autostartLoaded = true
				}
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						ui.Text(c, "开机自启").FontSize(16).FontWeight(700).TextColor(p.Navy)
						ui.Text(c, "开机后自动静默启动并常驻系统托盘，随时开始专注。").FontSize(13).TextColor(p.Ink3)
					})
					autoOn := a.autostartOn
					if ui.Switch(c.Key("settings-autostart"), &autoOn).Label("开机自启").Changed() {
						if err := SetAutostartEnabled(autoOn, a.launch.UserData); err != nil {
							c.Toast("开机自启设置失败：" + err.Error())
						} else {
							a.autostartOn = autoOn
							if autoOn {
								c.Toast("已开启开机静默自启")
							} else {
								c.Toast("已关闭开机自启")
							}
						}
					}
				})
			}

			hairline(c, p.Line).FillWidth()

			// Focus clock & reminders: the same preferences as the Focus Clock's quick overlay
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				ui.Text(c, "专注与提醒").FontSize(16).FontWeight(700).TextColor(p.Navy)
				ui.Text(c, "时长、提示音、系统通知、动画与托盘行为；专注钟右上角的快捷设置与这里同步。多轮计划在专注钟的计划列表里修改。").FontSize(13).TextColor(p.Ink3)
				a.renderTimerPrefRows(c, snap, p, 14, false)
			})

			hairline(c, p.Line).FillWidth()

			// Keyboard shortcuts reference
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Text(c, "快捷键").FontSize(16).FontWeight(700).TextColor(p.Navy)
				for _, sc := range [][2]string{
					{"空格", "开始 / 暂停 / 继续专注，小窗里也一样"},
					{"Ctrl+N", "新建任务，加到正在看的那一天"},
					{"Ctrl+F", "搜索所有日子的任务、步骤和备注"},
					{"Ctrl+1 … Ctrl+5", "切换 今日事 / 专注钟 / 日历 / 统计 / 设置"},
					{"Ctrl+Z", "撤销上一步：删除、改期、补录、恢复默认……"},
					{"Esc", "关闭当前浮层或取消编辑，再按一次回到今日事"},
					{"Tab 到任务上", "空格勾选，F2 改标题，Delete 删除，Alt+↑ / Alt+↓ 调整顺序"},
					{"右键任务", "开始专注、加步骤、写备注、改日期、设闹钟与重复、删除"},
				} {
					ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Text(c, sc[0]).Font(FontMono).FontSize(13).FontWeight(600).TextColor(p.BlueDeep).Width(150).SingleLine()
						ui.Text(c, sc[1]).FontSize(13).TextColor(p.Ink2).Grow(1)
					})
				}
				ui.Text(c, "全局快捷键：在别的程序里按下也有效。").FontSize(13).TextColor(p.Ink3).Margin(6, 0, 0, 0)
				a.renderGlobalKeys(c, p)
			})

			hairline(c, p.Line).FillWidth()

			// 2) Daily tasks config
			a.renderDailies(c, p)

			hairline(c, p.Line).FillWidth()

			// 3) Markdown Note Templates
			a.renderTemplates(c, p)

			hairline(c, p.Line).FillWidth()

			// 4) Data Backup & Diagnostics
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Text(c, "数据备份").FontSize(16).FontWeight(700).TextColor(p.Navy)
				ui.Text(c, "数据都在这台电脑上，不会上传。换电脑时，把导出的文件在那边“从文件恢复”。").FontSize(13).TextColor(p.Ink3)
				ui.Row(c).Gap(8).Wrap().Children(func() {
					if primaryBtn(c, "导出备份", 13, p).Clicked() {
						a.LaunchExportDialog()
					}
					if outlineBtn(c, "从文件恢复…", 13, p).Clicked() {
						a.LaunchImportPicker()
					}
					if ui.Button(c, "清空全部数据…").Height(32).Padding(0, 14).Radius(9).FontSize(13).TextColor(p.Danger).Clicked() {
						a.clearAskOpen = true
					}
				})
				a.renderBackups(c, p)

				rec, _ := a.recoveryInfo()
				ui.Column(c).FillWidth().Margin(6, 0, 0, 0).Padding(12, 14).Radius(10).Background(p.Surface).Border(1, p.LineSoft).Gap(8).Children(func() {
					ui.Text(c, a.Store.Dir()).Font(FontMono).FontSize(12).TextColor(p.Ink3).Selectable()
					if n := len(rec.Corrupt); n > 0 {
						ui.Textf(c, "里面还留着 %d 份损坏过的数据，供找回内容用。", n).FontSize(12).TextColor(p.Ink3)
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

			hairline(c, p.Line).FillWidth()

			a.renderAbout(c, p)
		})
	})
	})
}
