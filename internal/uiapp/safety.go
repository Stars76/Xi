package uiapp

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// What the user hears of data that can't be saved, or had to be recovered, and the way back to a backup.

// notice is something the user has to know. It stays above the page until they close it.
type notice struct {
	text  string
	label string // of its button
	do    func()
}

// openedNotice says what happened to the data as it was opened, "" when nothing did. backup is when the
// one that took its place was made.
func openedNotice(res store.LoadResult, backup, now time.Time) string {
	switch {
	case res.Recovered == "backup":
		return "数据文件不能用了，已经从" + momentName(backup, now) + " 的备份恢复。在那之后的改动不在里面。"
	case res.Corrupt && res.Recovered == "":
		return "数据文件损坏了，也没有能用的备份，汐从空白开始。损坏的文件还留在数据文件夹里。"
	case len(res.Damaged) > 0:
		return "有一部分内容读不出来：" + strings.Join(res.Damaged, "、") + "。其余都在，读不出的原样留在数据文件里。"
	}
	return ""
}

// momentName is a time as one says it: "今天 09:12", "9月8日 21:30".
func momentName(at, now time.Time) string {
	at = at.Local()
	return dayName(dateutil.TodayKey(at), now) + " " + at.Format("15:04")
}

// saveTrouble says why a write failed.
func saveTrouble(err error) string {
	var code syscall.Errno
	if runtime.GOOS == "windows" && errors.As(err, &code) {
		switch code {
		case 39, 112: // ERROR_HANDLE_DISK_FULL, ERROR_DISK_FULL
			return "磁盘满了"
		case 32, 33: // ERROR_SHARING_VIOLATION, ERROR_LOCK_VIOLATION
			return "数据文件正被别的程序占用"
		case 19: // ERROR_WRITE_PROTECT
			return "磁盘是只读的"
		case 15, 21, 53, 55, 64, 67, 121, 1167: // no such drive or server, or it has gone
			return "找不到数据文件夹所在的磁盘"
		}
	}
	switch {
	case errors.Is(err, syscall.ENOSPC):
		return "磁盘满了"
	case errors.Is(err, fs.ErrPermission):
		return "没有写入权限，或者数据文件正被别的程序占用"
	case errors.Is(err, fs.ErrNotExist):
		return "找不到数据文件夹"
	}
	return err.Error()
}

// renderBanner shows above the page that changes can't be saved, for as long as they can't, or else a
// notice.
func (a *App) renderBanner(c *ui.Context, p Palette) {
	bar := func(key string, bg, line, ink ui.Color, text string, buttons func()) {
		ui.Row(c.Key(key)).FillWidth().MinHeight(46).Shrink(0).Padding(7, 12, 7, 18).Gap(10).AlignItems(ui.Center).
			Background(bg).BorderWidth(0, 0, 1, 0).BorderColor(line).Role(ui.RoleAlert).Label(text).Children(func() {
			ui.Text(c, text).FontSize(13).FontWeight(600).TextColor(ink).Grow(1).MinWidth(0).MaxLines(2).Width(0)
			buttons()
		})
	}
	if err := a.Store.SaveError(); err != nil {
		text := "没能保存：" + saveTrouble(err) + "。新的改动还在汐里，每几秒会再试一次。"
		bar("save-trouble", p.DangerSoft, p.DangerLine, p.Danger, text, func() {
			if outlineBtn(c, "另存一份", 13, p).Height(30).Clicked() {
				a.LaunchExportDialog()
			}
			if outlineBtn(c, "打开文件夹", 13, p).Height(30).Clicked() {
				a.openFolder(a.Store.Dir())
			}
		})
		return
	}
	if len(a.notices) == 0 {
		return
	}
	n := a.notices[0]
	bar("notice", p.WarnBg, p.WarnLine, p.WarnInk, n.text, func() {
		if n.do != nil && outlineBtn(c, n.label, 13, p).Height(30).Clicked() {
			n.do()
		}
		if iconBtn(c, IconClose, "关闭提示", "知道了", p).Size(28, 28).Clicked() {
			a.notices = a.notices[1:]
		}
	})
}

// saveStateChanged runs, on any goroutine, when changes can't be saved any more, and when they can again.
func (a *App) saveStateChanged() {
	err := a.Store.SaveError()
	if err != nil && !a.anyWindowShowing() {
		a.SendNotification("汐没能保存数据", saveTrouble(err)+"。点这里看看。", a.OpenMainWindow)
	}
	a.InvalidateAll()
}

// savedForQuit writes what is not yet written, and reports whether the app can end. While something can't
// be written it asks what to do, unless the computer shuts down, which nothing can stop.
func (a *App) savedForQuit(shuttingDown bool) bool {
	a.Timer.Flush()
	err := a.Store.Flush()
	if err == nil || shuttingDown || a.quitUnsaved {
		return true
	}
	if !a.askingQuit {
		a.askingQuit = true
		go a.askQuit(err)
	}
	return false
}

// Tests have no system dialogs, and nothing to quit.
var (
	showMessage = mygo.Dialog.Message
	quitApp     = func() { mygo.RunOnMain(mygo.App.Quit) }
)

func (a *App) askQuit(err error) {
	const retry, export, quit = 0, 1, 2
	res, derr := showMessage(mygo.MessageOptions{
		Type:         mygo.MessageWarning,
		Title:        "汐",
		Message:      "最近的改动还没有保存",
		Detail:       saveTrouble(err) + "。现在退出，这些改动就没有了。",
		Buttons:      []string{"再试一次", "另存一份", "仍然退出"},
		CancelButton: -1,
	})
	runOnUI(nil, func() {
		a.askingQuit = false
		switch {
		case derr != nil: // it can't be asked: the next time it just ends
			a.quitUnsaved = true
		case res.Button == retry:
			quitApp()
			return
		case res.Button == quit:
			a.quitUnsaved = true
			quitApp()
			return
		}
		a.OpenMainWindow() // it may have been closed already
		if derr == nil && res.Button == export {
			a.LaunchExportDialog()
		}
	})
}

// openFolder shows a folder of the app's, which it may not have needed yet.
func (a *App) openFolder(dir string) {
	err := os.MkdirAll(dir, 0o755)
	if err == nil {
		err = mygo.Shell.OpenPath(dir)
	}
	if err != nil {
		a.Log.Warn("文件夹没有打开", dir, err)
		a.SetPendingToast("文件夹没有打开："+saveTrouble(err), nil)
	}
}

// restoreAsk is a backup that was read, and the question what to do with it.
type restoreAsk struct {
	open  bool
	raw   []byte
	made  time.Time // zero when nothing tells
	holds *store.ImportSummary
}

// readBackup reads the backup at path and asks what to do with it.
func (a *App) readBackup(path string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		a.Log.Warn("备份读取失败", path, err)
		a.SetPendingToast("这份备份读不出来："+saveTrouble(err), nil)
		return
	}
	val := store.ValidateBundle(raw)
	if !val.OK {
		a.SetPendingToast(val.Errors[0], nil)
		return
	}
	made, err := time.Parse(time.RFC3339, val.Summary.ExportedAt)
	if info, serr := os.Stat(path); err != nil && serr == nil {
		made = info.ModTime()
	}
	runOnUI(a.MainWin, func() {
		a.restore = restoreAsk{open: true, raw: raw, made: made, holds: val.Summary}
	})
}

// renderRestore asks how to take over the backup that was read.
func (a *App) renderRestore(c *ui.Context, p Palette) {
	r := &a.restore
	if !r.open {
		return
	}
	empty := a.nothingHere()
	mode := ""
	ui.Modal(c.Key("restore"), &r.open, func() {
		ui.Column(c).Width(400).MaxWidthPercent(100).Gap(12).Children(func() {
			ui.Text(c, "从备份恢复").FontSize(16).FontWeight(700).TextColor(p.Navy)
			ui.Column(c).FillWidth().Padding(10, 12).Radius(9).Background(p.Surface).Border(1, p.Line).Gap(3).Children(func() {
				if !r.made.IsZero() {
					ui.Text(c, "备份于"+momentName(r.made, a.now())).FontSize(13).FontWeight(600).TextColor(p.Ink)
				}
				ui.Textf(c, "%d 天的 %d 项任务 · %d 项重复任务", r.holds.Days, r.holds.Tasks, r.holds.DailyTemplates).FontSize(12).TextColor(p.Ink2)
				ui.Textf(c, "%d 轮专注，共 %d 分钟", r.holds.TimerRounds, r.holds.TimerMinutes).FontSize(12).TextColor(p.Ink2)
			})
			if empty {
				ui.Text(c, "这里还没有数据，会用上备份里的全部内容。").FontSize(13).TextColor(p.Ink2)
			} else {
				replace := "这里的内容全部换成备份里的。"
				if a.Timer.Snapshot().Timer.StartedAt != "" {
					replace += "正在进行的这一轮会记为中断。"
				}
				for _, way := range [][2]string{{"合并", "只补上这里没有的任务和记录，已有的都不动。"}, {"整体替换", replace}} {
					ui.RichText(c, ui.Span{Text: way[0] + "  ", Weight: 700, Color: p.Navy}, ui.Span{Text: way[1], Color: p.Ink2}).
						FontSize(13).FillWidth()
				}
				ui.Text(c, "无论哪种，都会先把现在的数据备份一份。").FontSize(12).TextColor(p.Ink3)
			}
			ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
				if outlineBtn(c, "取消", 13, p).Clicked() {
					r.open = false
				}
				if empty {
					if primaryBtn(c, "恢复", 13, p).Clicked() {
						mode = "replace"
					}
					return
				}
				if ui.Button(c, "整体替换").Height(32).Padding(0, 14).Radius(9).FontSize(13).TextColor(p.Danger).Clicked() {
					mode = "replace"
				}
				if primaryBtn(c, "合并", 13, p).Clicked() {
					mode = "merge"
				}
			})
		})
	})
	if mode != "" {
		a.takeBackup(c, mode)
	}
	if !r.open {
		a.restore = restoreAsk{}
	}
}

// nothingHere reports whether there is nothing of the user's yet that a backup could replace.
func (a *App) nothingHere() bool {
	for _, day := range a.Todo.Days() {
		if day != nil && len(day.Tasks) > 0 {
			return false
		}
	}
	return len(a.Todo.DailyConfig().Tasks) == 0 && len(a.Store.History()) == 0 && len(a.loadOverrides().Manual) == 0
}

// takeBackup takes over the backup that was asked about.
func (a *App) takeBackup(c *ui.Context, mode string) {
	raw := a.restore.raw
	a.restore.open = false
	if mode == "replace" && a.Timer.Snapshot().Timer.StartedAt != "" {
		a.Timer.Command("abandon") // the copy made before has it
	}
	res := a.Store.ImportAll(raw, mode)
	if !res.OK {
		a.reloadData(true)
		c.Toast("没有恢复：" + res.Error)
		return
	}
	a.reloadData(mode == "replace")
	msg := "已合并备份"
	if mode == "replace" {
		msg = "已恢复到备份"
	}
	if res.Skipped > 0 {
		msg += fmt.Sprintf("，有 %d 条记录读不懂，跳过了", res.Skipped)
	}
	a.forgetUndos(c)
	before := res.Backup
	c.ToastAction(msg, "看之前的备份", func() { mygo.Shell.ShowItemInFolder(before) })
}

// reloadData takes over what the store has now, after a backup came in or everything was cleared. With
// replaced set, the settings and the round are others, too.
func (a *App) reloadData(replaced bool) {
	a.Todo.Init()
	if replaced {
		a.Timer.ReloadFromStore()
		a.loadViewPrefs()
		a.loadTemplateDrafts()
	} else {
		a.Timer.Recount()
	}
	a.loadSeaScene()
	a.loadAppPrefs()
	a.followBoundTask()
	a.markTotalsDirty()
	a.markStatsDirty()
	a.mu.Lock()
	a.recoveryDirty = true
	a.mu.Unlock()
	if a.desktop {
		a.showTray(a.Timer.Prefs().Tray)
	}
}

// renderClearAlert asks before everything is cleared.
func (a *App) renderClearAlert(c *ui.Context) {
	if !a.clearAskOpen {
		return
	}
	const clearAll = 0 // the last button has the focus
	if ui.AlertDialog(c.Key("clear-ask"), &a.clearAskOpen, "清空全部数据？",
		"任务、重复任务、专注记录、统计和设置都会清空。清空之前会自动备份一份，可以在“自动备份”里恢复。",
		"清空", "取消") != clearAll {
		return
	}
	if a.Timer.Snapshot().Timer.StartedAt != "" {
		a.Timer.Command("abandon")
	}
	res := a.Store.Clear(nil)
	a.reloadData(true)
	if !res.OK {
		c.Toast(res.Error)
		return
	}
	a.forgetUndos(c)
	before := res.PreBackup
	c.ToastAction("已全部清空", "恢复", func() { a.readBackup(before) })
}

// backupKinds names the backups the app makes, by their tag.
var backupKinds = map[string]string{"": "每日备份", "pre-import": "恢复备份之前", "pre-clear": "清空之前", "manual": "手动备份"}

// renderBackups lists the backups the app has made, each of which can be restored.
func (a *App) renderBackups(c *ui.Context, p Palette) {
	_, list := a.recoveryInfo()
	const few = 4
	shown := list
	if !a.allBackups && len(list) > few+1 {
		shown = list[:few]
	}
	ui.Column(c).FillWidth().Margin(8, 0, 0, 0).Children(func() {
		ui.Text(c, "自动备份").FontSize(14).FontWeight(600).TextColor(p.Ink)
		ui.Text(c, "每天第一次打开时留一份，恢复备份和清空之前也会，各保留最近 10 份。").FontSize(12).TextColor(p.Ink3).Margin(3, 0, 4, 0)
		if len(list) == 0 {
			ui.Text(c, "还没有备份，明天打开时会有第一份。").FontSize(13).TextColor(p.Ink3).Margin(4, 0, 0, 0)
		}
		for _, b := range shown {
			ruled(c.Key(b.Path), p).Children(func() {
				ui.Row(c).FillWidth().Height(40).Gap(10).AlignItems(ui.Center).Children(func() {
					when := momentName(b.Time, a.now())
					kind := backupKinds[b.Tag]
					ui.Text(c, when).FontSize(13).FontFeatures("tnum").TextColor(p.Ink).Width(150).SingleLine()
					ui.Text(c, kind).FontSize(12).TextColor(p.Ink3).Grow(1).SingleLine()
					if outlineBtn(c, "恢复…", 12, p).Height(28).Padding(0, 12).Label("恢复 " + when + " 的备份").Clicked() {
						go a.readBackup(b.Path)
					}
				})
			})
		}
		if n := len(list) - len(shown); n > 0 {
			if ui.Button(c, fmt.Sprintf("显示更早的 %d 份", n)).AlignSelf(ui.Start).Margin(8, 0, 0, 0).Height(28).Padding(0, 12).FontSize(12).Clicked() {
				a.allBackups = true
			}
		}
	})
}
