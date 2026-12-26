package uiapp

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/notes"
	"github.com/Stars76/Xi/internal/store"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// breakDisk makes every write of the app's fail, until mend is called.
func breakDisk(t *testing.T, a *App) (mend func()) {
	t.Helper()
	dir := a.Store.Dir()
	away := dir + ".away"
	if err := errors.Join(a.Store.Flush(), os.Rename(dir, away), os.WriteFile(dir, nil, 0o644)); err != nil {
		t.Fatal(err)
	}
	mended := false
	mend = func() {
		if mended {
			return
		}
		mended = true
		if err := errors.Join(os.Remove(dir), os.Rename(away, dir)); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(mend)
	return mend
}

func TestSaveTrouble(t *testing.T) {
	a := newUITestApp(t)
	tt := ui.NewTester(a.MainView, 1060, 780)
	mend := breakDisk(t, a)
	a.Todo.AddTask("写不下去的任务")
	if err := a.Store.Flush(); err == nil {
		t.Fatal("the write worked")
	}
	tt.Frame()
	if !tt.HasText("没能保存：") || !tt.HasText("另存一份") {
		t.Fatalf("nothing says that saving failed: %v", tt.Texts())
	}
	if tt.HasText("知道了") {
		t.Fatal("the trouble can be waved away")
	}

	mend()
	if err := a.Store.Flush(); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("没能保存：") {
		t.Fatal("the banner outlasts the trouble")
	}
}

func TestSaveTroubleWords(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{&fs.PathError{Op: "write", Path: "x", Err: syscall.ENOSPC}, "磁盘满了"},
		{fmt.Errorf("写入：%w", fs.ErrPermission), "没有写入权限，或者数据文件正被别的程序占用"},
		{&fs.PathError{Op: "mkdir", Path: "x", Err: fs.ErrNotExist}, "找不到数据文件夹"},
		{errors.New("别的"), "别的"},
	} {
		if got := saveTrouble(c.err); got != c.want {
			t.Errorf("%v: got %q, want %q", c.err, got, c.want)
		}
	}
}

func TestQuitWithUnsavedChanges(t *testing.T) {
	a := newUITestApp(t)
	if !a.savedForQuit(false) {
		t.Fatal("the app can't end although everything is saved")
	}
	mend := breakDisk(t, a)
	a.Todo.AddTask("还没写下去")

	answers, asked, quits := make(chan int), make(chan mygo.MessageOptions), make(chan bool, 1)
	msg, quit := showMessage, quitApp
	t.Cleanup(func() { showMessage, quitApp = msg, quit })
	showMessage = func(o mygo.MessageOptions) (mygo.MessageResult, error) {
		asked <- o
		return mygo.MessageResult{Button: <-answers}, nil
	}
	quitApp = func() { quits <- true }

	if a.savedForQuit(false) {
		t.Fatal("the app ends without the changes")
	}
	if o := <-asked; !slices.Equal(o.Buttons, []string{"再试一次", "另存一份", "仍然退出"}) || o.Message != "最近的改动还没有保存" {
		t.Fatalf("asked %+v", o)
	}
	if a.savedForQuit(false) { // asked once, however often the user tries
		t.Fatal("the second try ends the app")
	}
	if !a.savedForQuit(true) {
		t.Fatal("a computer that shuts down doesn't wait")
	}
	answers <- 0
	<-quits
	if a.savedForQuit(false) {
		t.Fatal("the disk is still broken")
	}
	<-asked
	mend()
	answers <- 0
	<-quits
	if !a.savedForQuit(false) {
		t.Fatal("the app doesn't end although it could save now")
	}

	breakDisk(t, a)
	a.Todo.AddTask("又一条没写下去")
	if a.savedForQuit(false) {
		t.Fatal("the app ends without the changes")
	}
	<-asked
	answers <- 2
	<-quits
	if !a.savedForQuit(false) {
		t.Fatal("仍然退出 doesn't end the app")
	}
}

// startAgain opens the data in dir as a new start of the app does.
func startAgain(t *testing.T, dir string, now time.Time) *App {
	t.Helper()
	a := NewApp(AppConfig{UserDataDir: dir, Now: func() time.Time { return now }})
	if a == nil {
		t.Fatal("the app doesn't start")
	}
	t.Cleanup(func() { _ = a.Store.Flush() })
	return a
}

func TestStartNotices(t *testing.T) {
	now := time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)
	a := newUITestApp(t)
	a.Todo.AddTask("写进备份的任务")
	if len(a.notices) != 0 {
		t.Fatalf("a first start has something to say: %+v", a.notices)
	}
	res := a.Store.Backup("")
	if !res.OK {
		t.Fatal(res.Error)
	}
	made := now.Add(-25 * time.Hour)
	if err := errors.Join(a.Store.Flush(), os.Chtimes(res.Path, made, made), os.WriteFile(a.Store.File(), []byte("{ damaged"), 0o644)); err != nil {
		t.Fatal(err)
	}

	b := startAgain(t, a.Store.Dir(), now)
	tt := ui.NewTester(b.MainView, 1060, 780)
	tt.Frame()
	if !tt.HasText("已经从昨天 09:00 的备份恢复") || !tt.HasText("写进备份的任务") {
		t.Fatalf("the start doesn't say what it did: %v", tt.Texts())
	}
	clickAll(t, tt, "关闭提示")
	if tt.HasText("的备份恢复") {
		t.Fatal("the notice doesn't close")
	}

	// Without a backup there is nothing to go back to.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sisy-store.json"), []byte("{ damaged"), 0o644); err != nil {
		t.Fatal(err)
	}
	b = startAgain(t, dir, now)
	if len(b.notices) != 1 || !strings.Contains(b.notices[0].text, "从空白开始") {
		t.Fatalf("notices %+v", b.notices)
	}
}

// takeMessage returns what waits to be shown in the main window.
func takeMessage(a *App) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var msgs []string
	for _, t := range a.pending {
		msgs = append(msgs, t.msg)
	}
	a.pending = nil
	return strings.Join(msgs, "\n")
}

func TestFirstStart(t *testing.T) {
	now := time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)
	dir := t.TempDir()
	a := startAgain(t, dir, now)
	if got := a.Timer.Prefs().Theme; got != "system" {
		t.Errorf("a new user gets the theme %q", got)
	}
	if msg := takeMessage(a); msg != "" {
		t.Errorf("the first start says %q", msg)
	}
	if err := a.Store.Flush(); err != nil {
		t.Fatal(err)
	}
	a = startAgain(t, dir, now)
	if msg := takeMessage(a); msg != "" {
		t.Errorf("the second start says %q", msg)
	}
	a.updateAppPrefs(func(ap *store.AppPrefs) { ap.Version = "3.0.0" })
	if err := a.Store.Flush(); err != nil {
		t.Fatal(err)
	}
	a = startAgain(t, dir, now)
	if msg := takeMessage(a); msg != "汐已更新到 "+AppVersion {
		t.Errorf("after an update it says %q", msg)
	}
}

func TestRestoreBackup(t *testing.T) {
	a := newUITestApp(t)
	tt := ui.NewTester(a.MainView, 1060, 780)
	a.Todo.AddTask("备份里的任务")
	dark := "dark"
	a.Timer.SetPrefs(timer.PrefsPatch{Theme: &dark})
	a.updateSeaScene(func(sc *store.SeaSceneConfig) { sc.WeatherMode = "rain" })
	res := a.Store.Backup("")
	if !res.OK {
		t.Fatal(res.Error)
	}

	light := "light"
	a.Timer.SetPrefs(timer.PrefsPatch{Theme: &light})
	a.updateSeaScene(func(sc *store.SeaSceneConfig) { sc.WeatherMode = "snow" })
	later := a.Todo.AddTask("后来的任务")
	a.collapsed[later.ID] = true
	a.saveTodoViewPrefs()
	if r := a.Timer.StartTask(later.ID, a.Todo.TodayKey(), false); !r.OK {
		t.Fatal(r.Error)
	}

	// Merging adds what is missing here, and leaves the settings and the round alone.
	a.Todo.DeleteTask(a.Todo.Tasks()[1].ID)
	a.readBackup(res.Path)
	tt.Frame()
	if !tt.HasText("1 天的 1 项任务") || !tt.HasText("只补上这里没有的") || !tt.HasText("这一轮会记为中断") {
		t.Fatalf("the question: %v", tt.Texts())
	}
	clickAll(t, tt, "合并")
	if got := taskTitles(a.Todo.Tasks()); got != "后来的任务,备份里的任务" {
		t.Errorf("merged: %v", got)
	}
	snap := a.Timer.Snapshot()
	if !snap.Timer.Running || snap.Prefs.Theme != "light" || a.seaSceneSnapshot().WeatherMode != "snow" {
		t.Errorf("merging changed the round or the settings: %+v", snap.Timer)
	}
	if !tt.HasText("已合并备份") {
		t.Errorf("nothing says that it worked: %v", tt.Texts())
	}

	// Replacing takes over everything. The round in progress ends, and stays in the copy made before.
	a.readBackup(res.Path)
	tt.Frame()
	clickAll(t, tt, "整体替换")
	if got := taskTitles(a.Todo.Tasks()); got != "备份里的任务" {
		t.Errorf("replaced: %v", got)
	}
	snap = a.Timer.Snapshot()
	if snap.Timer.StartedAt != "" || snap.Timer.Task != nil || snap.Prefs.Theme != "dark" || a.seaSceneSnapshot().WeatherMode != "rain" || a.collapsed[later.ID] {
		t.Errorf("something of before is left: %+v %v", snap.Timer, a.collapsed)
	}
	if n := len(a.Store.History()); n != 0 {
		t.Errorf("%d rounds that the backup doesn't have", n)
	}
	copies := a.Store.Backups()
	i := slices.IndexFunc(copies, func(b store.Backup) bool { return b.Tag == "pre-import" })
	raw, _ := os.ReadFile(copies[max(i, 0)].Path)
	if i < 0 || !strings.Contains(string(raw), "后来的任务") || !strings.Contains(string(raw), "abandoned") {
		t.Error("the copy made before lacks the data of before")
	}

	// A file that is no backup changes nothing.
	junk := filepath.Join(t.TempDir(), "junk.json")
	if err := os.WriteFile(junk, []byte(`{"a":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	a.readBackup(junk)
	tt.Frame()
	if a.restore.open || a.Todo.Tasks()[0].Title != "备份里的任务" {
		t.Error("a file of another kind passes for a backup")
	}
}

func TestClearAndGetBack(t *testing.T) {
	a := newUITestApp(t)
	tt := ui.NewTester(a.MainView, 1060, 780)
	a.Todo.AddTask("清空前的任务")
	a.doneGroupOpen = true
	a.saveTodoViewPrefs()
	a.updateSeaScene(func(sc *store.SeaSceneConfig) { sc.WeatherMode, sc.City = "live", "杭州" })
	a.tplDraft[0] = "改过的模板"
	a.clearAskOpen = true
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	if a.clearAskOpen || len(a.Todo.Tasks()) != 1 {
		t.Fatal("Enter clears everything")
	}

	a.clearAskOpen = true
	tt.Frame()
	clickAll(t, tt, "清空")
	if len(a.Todo.Tasks()) != 0 || a.doneGroupOpen || a.seaSceneSnapshot().City != "" || a.tplDraft[0] != notes.DefaultTemplates["daily"].Text {
		t.Fatalf("something is left: %v %v %+v", a.Todo.Tasks(), a.doneGroupOpen, a.seaSceneSnapshot())
	}
	clickAll(t, tt, "恢复")
	tt.Frame()
	if !tt.HasText("这里还没有数据") || slices.Contains(tt.Texts(), "合并") {
		t.Fatalf("the question asks for a choice there isn't: %v", tt.Texts())
	}
	r := a.restore
	a.takeBackupForTest(t, tt)
	if got := taskTitles(a.Todo.Tasks()); got != "清空前的任务" || !a.doneGroupOpen || a.seaSceneSnapshot().City != "杭州" {
		t.Fatalf("after going back to %v: %v %v", r.made, got, a.doneGroupOpen)
	}
}

// takeBackupForTest presses 恢复 in the dialog; the toast that opened it has a button of that name too.
func (a *App) takeBackupForTest(t *testing.T, tt *ui.Tester) {
	t.Helper()
	tt.Advance(10 * time.Second) // the toast goes
	tt.Frame()
	clickAll(t, tt, "恢复")
}

func TestBackupList(t *testing.T) {
	a := newUITestApp(t)
	a.Todo.AddTask("任务")
	raw := func() []byte {
		b, err := os.ReadFile(a.Store.Backup("").Path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}()
	for _, old := range a.Store.Backups() {
		_ = os.Remove(old.Path)
	}
	for i := range 8 {
		at := a.now().AddDate(0, 0, -i)
		f := filepath.Join(a.Store.BackupDir(), "sisy-store-"+at.Format("20060102")+".json")
		if err := errors.Join(os.WriteFile(f, raw, 0o644), os.Chtimes(f, at, at)); err != nil {
			t.Fatal(err)
		}
	}
	tt := ui.NewTester(a.MainView, 1060, 1400)
	clickAll(t, tt, "设置与备份", "数据与关于")
	if !tt.HasText("今天 10:00") || !tt.HasText("9月6日 10:00") || tt.HasText("9月5日 10:00") {
		t.Fatalf("the newest four: %v", tt.Texts())
	}
	clickAll(t, tt, "显示更早的 4 份")
	if !tt.HasText("9月2日 10:00") {
		t.Fatalf("not all of them: %v", tt.Texts())
	}
	clickAll(t, tt, "恢复 昨天 10:00 的备份")
	for deadline := time.Now().Add(5 * time.Second); !a.restore.open && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	if !a.restore.open || a.restore.holds.Tasks != 1 {
		t.Fatalf("the list doesn't open its backup: %+v", a.restore.holds)
	}
	tt.Frame()
	clickAll(t, tt, "取消")
	if a.restore.open || a.restore.raw != nil {
		t.Fatal("the backup stays open")
	}
}
