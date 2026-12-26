package uiapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/store"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo/ui"
)

func TestParseLaunch(t *testing.T) {
	for _, tc := range []struct {
		args string
		want Launch
	}{
		{"", Launch{}},
		{"--start-hidden", Launch{Hidden: true}},
		{"--compact-timer --user-data D:\\x", Launch{Compact: true, UserData: `D:\x`}},
		{"--user-data=D:\\x=y --toggle-timer", Launch{Toggle: true, UserData: `D:\x=y`}},
		{"--new-task --unknown file.txt", Launch{NewTask: true}},
		{"--user-data", Launch{}},
	} {
		if got := ParseLaunch(strings.Fields(tc.args)); got != tc.want {
			t.Errorf("ParseLaunch(%q) = %+v, want %+v", tc.args, got, tc.want)
		}
	}
}

// TestRelaunch is what the taskbar's menu and a second start do to the running app.
func TestRelaunch(t *testing.T) {
	a := newUITestApp(t)
	a.Relaunch(Launch{Toggle: true})
	if v := a.Timer.Snapshot().Timer; !v.Running {
		t.Error("the round hasn't begun")
	}
	a.Relaunch(Launch{Toggle: true})
	if v := a.Timer.Snapshot().Timer; v.Running {
		t.Error("the round hasn't paused")
	}

	a.navigate("stats")
	a.startNewTask()
	tt := ui.NewTester(a.MainView, 1060, 780)
	tt.Frame()
	tt.Type("买牛奶")
	tt.Key(0, ui.KeyEnter)
	if got := taskTitles(a.Todo.Tasks()); got != "买牛奶" {
		t.Errorf("writing right after “新建任务” gives the tasks %q", got)
	}
}

func TestToggleNotice(t *testing.T) {
	for want, v := range map[string]timer.TimerView{
		"专注开始，25 分钟":  {PhaseLabel: "专注", Phase: "focus", Running: true, LeftSec: 1500, TotalSec: 1500},
		"专注中，剩 24:59": {PhaseLabel: "专注", Phase: "focus", Running: true, LeftSec: 1499, TotalSec: 1500},
		"已暂停，剩 10:00": {PhaseLabel: "专注", Phase: "focus", Paused: true, LeftSec: 600, TotalSec: 1500},
	} {
		if got := toggleNotice(v); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// stubKeys stands in for the desktop, where other holds the keys another program has.
func stubKeys(t *testing.T, other ...string) (held map[string]func()) {
	t.Helper()
	held = map[string]func(){}
	reg, unreg := registerKeys, unregisterKeys
	t.Cleanup(func() { registerKeys, unregisterKeys = reg, unreg })
	registerKeys = func(keys string, fn func()) error {
		if slices.Contains(other, keys) || held[keys] != nil {
			return errors.New("taken")
		}
		held[keys] = fn
		return nil
	}
	unregisterKeys = func(keys string) { delete(held, keys) }
	return held
}

func TestGlobalShortcuts(t *testing.T) {
	held := stubKeys(t, "Ctrl+Alt+J", "Ctrl+Alt+X")
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
	dir := t.TempDir()
	a := newClockApp(t, dir, c)
	a.desktop = true
	a.takeGlobalKeys()
	if len(held) != 0 {
		t.Fatalf("keys taken before anyone chose some: %v", held)
	}
	openSettings(a, setKeys)
	tt := ui.NewTester(a.MainView, 1060, 1100)
	clickAll(t, tt, "不使用", "Ctrl+Alt+F")
	if held["Ctrl+Alt+F"] == nil {
		t.Fatalf("holds %v after choosing Ctrl+Alt+F", held)
	}
	held["Ctrl+Alt+F"]()
	if !a.Timer.Snapshot().Timer.Running {
		t.Error("the shortcut hasn't begun the round")
	}

	// Another program has these: the old ones keep working.
	clickAll(t, tt, "Ctrl+Alt+F", "Ctrl+Alt+J")
	wantTexts(t, tt, "Ctrl+Alt+J 已被别的程序占用，换一个试试")
	if held["Ctrl+Alt+F"] == nil || a.appPrefsSnapshot().ToggleKeys != "Ctrl+Alt+F" {
		t.Errorf("after a refusal: %v, %+v", held, a.appPrefsSnapshot())
	}
	clickAll(t, tt, "不使用", "Ctrl+Alt+N", "不使用", "Ctrl+Alt+H")
	_ = a.Store.Flush()

	// The next start takes them again, and says so if it can't.
	clear(held)
	held["Ctrl+Alt+F"] = func() {}
	b := newClockApp(t, dir, c)
	b.desktop = true
	b.takeGlobalKeys()
	if held["Ctrl+Alt+H"] == nil || held["Ctrl+Alt+N"] == nil || !b.toggleKey.taken || b.showKey.taken {
		t.Errorf("after a restart: %v, taken %v and %v", held, b.toggleKey.taken, b.showKey.taken)
	}
	openSettings(b, setKeys)
	tt = ui.NewTester(b.MainView, 1060, 1100)
	wantTexts(t, tt, "被别的程序占用")
	clickAll(t, tt, "Ctrl+Alt+F", "不使用")
	if b.appPrefsSnapshot().ToggleKeys != "" || tt.HasText("被别的程序占用") {
		t.Errorf("after turning it off: %+v", b.appPrefsSnapshot())
	}

	// An edited or broken file can't have the app take Ctrl+C from every program.
	b.Store.SetJSON(store.KeyApp, store.AppPrefs{ToggleKeys: "Ctrl+C", ShowKeys: "Ctrl+Alt+H", NewKeys: "Ctrl+V"})
	b.loadAppPrefs()
	if ap := b.appPrefsSnapshot(); ap.ToggleKeys != "" || ap.NewKeys != "" || ap.ShowKeys != "Ctrl+Alt+H" {
		t.Errorf("read %+v", ap)
	}
}

// flip clicks the switch called name, not the text beside it.
func flip(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	sw, ok := tt.AccessByRole(ui.RoleSwitch, name)
	if !ok {
		t.Fatalf("no switch %q on screen: %q", name, tt.Texts())
	}
	tt.ClickAt(sw.Bounds.X+sw.Bounds.W/2, sw.Bounds.Y+sw.Bounds.H/2)
	tt.Frame()
}

func TestGlobalKeysDiffer(t *testing.T) {
	seen := map[string]bool{}
	for _, choices := range [][]string{toggleKeyChoices, showKeyChoices, newKeyChoices} {
		for _, k := range choices[1:] {
			if seen[k] {
				t.Errorf("%s can be chosen for two things", k)
			}
			seen[k] = true
		}
	}
}

func TestCheckForUpdate(t *testing.T) {
	latest, asked := "v9.0.0", 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		if latest == "" {
			w.WriteHeader(500)
			return
		}
		_, _ = w.Write([]byte(`{"tag_name":"` + latest + `","html_url":"https://github.com/Stars76/Xi/releases/tag/` + latest + `"}`))
	}))
	defer srv.Close()
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	a.Releases.URL = srv.URL
	wait := func() {
		t.Helper()
		for i := 0; ; i++ {
			a.mu.Lock()
			busy := a.updateBusy
			a.mu.Unlock()
			if !busy {
				return
			}
			if i > 500 {
				t.Fatal("still checking")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}

	a.checkForUpdateIfDue()
	wait()
	if asked != 0 {
		t.Fatal("asked GitHub though nobody turned it on")
	}

	openSettings(a, setData)
	tt := ui.NewTester(a.MainView, 1060, 1100)
	clickAll(t, tt, "检查更新")
	wait()
	tt.Frame()
	wantTexts(t, tt, "版本 "+AppVersion, "有新版本 9.0.0", "去下载", "新版")
	a.settingsTab = setGeneral
	clickAll(t, tt, "今日事", "设置与备份") // where the badge is
	wantTexts(t, tt, "有新版本 9.0.0")

	latest = "v" + AppVersion
	a.checkForUpdate(true)
	time.Sleep(50 * time.Millisecond)
	wait()
	time.Sleep(50 * time.Millisecond)
	tt.Frame()
	wantTexts(t, tt, "9月9日检查时是最新版", "检查更新", "已经是最新版")
	if slices.Contains(tt.Texts(), "新版") {
		t.Error("the sidebar still promises a new version")
	}

	// Weekly: not before a week has gone by, and without a word when it fails.
	flip(t, tt, "每周自动检查更新")
	c.wall = c.wall.Add(6 * 24 * time.Hour)
	before := asked
	a.checkForUpdateIfDue()
	wait()
	if asked != before {
		t.Error("asked again within a week")
	}
	c.wall = c.wall.Add(25 * time.Hour)
	latest = ""
	a.checkForUpdateIfDue()
	wait()
	tt.Frame()
	if asked != before+1 || tt.HasText("没有连上 GitHub，可以在浏览器里看看") {
		t.Errorf("asked %d times after a week, on screen %q", asked-before, tt.Texts())
	}
	a.checkForUpdate(true)
	wait()
	time.Sleep(50 * time.Millisecond)
	tt.Frame()
	wantTexts(t, tt, "没有连上 GitHub，可以在浏览器里看看", "打开下载页")
}

// TestUpdatedNotice: after an update the app says so once, and never on its first start.
func TestUpdatedNotice(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
	dir := t.TempDir()
	notice := "汐已更新到 " + AppVersion
	open := func(version string) *ui.Tester {
		a := newClockApp(t, dir, c)
		tt := ui.NewTester(a.MainView, 1060, 780)
		tt.Frame()
		if a.appPrefsSnapshot().Version != AppVersion {
			t.Errorf("the version isn't written down: %+v", a.appPrefsSnapshot())
		}
		if version != "" {
			a.updateAppPrefs(func(ap *store.AppPrefs) { ap.Version = version })
		}
		if err := a.Store.Flush(); err != nil {
			t.Fatal(err)
		}
		return tt
	}
	if tt := open(""); tt.HasText(notice) {
		t.Error("the first start talks of an update")
	}
	if tt := open("3.0.0"); tt.HasText(notice) {
		t.Error("another start of the same version talks of an update")
	}
	if tt := open("99.0.0"); !tt.HasText(notice) {
		t.Errorf("after an update: %q", tt.Texts())
	}
	if tt := open(""); tt.HasText(notice) {
		t.Error("going back to an older version is no update")
	}
}

// TestWeatherByItself: the app's own syncs neither nag nor undo what the user chose meanwhile.
func TestWeatherByItself(t *testing.T) {
	up, release := true, make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
		if !up {
			w.WriteHeader(502)
			return
		}
		_, _ = w.Write([]byte(`{"current":{"weather_code":71,"temperature_2m":-3}}`))
	}))
	defer srv.Close()
	a := newUITestApp(t)
	a.Weather.ForecastBaseURL = srv.URL
	a.seaScene.WeatherMode, a.seaScene.City, a.seaScene.ResolvedCity, a.seaScene.Lat, a.seaScene.Lon = "live", "哈尔滨", "哈尔滨", 45.8, 126.5
	sync := func(byItself bool, meanwhile func()) {
		t.Helper()
		a.syncLiveWeatherAsync("哈尔滨", false, byItself)
		meanwhile()
		release <- struct{}{}
		for i := 0; ; i++ {
			a.mu.Lock()
			busy := a.sceneSyncBusy
			a.mu.Unlock()
			if !busy {
				break
			}
			if i > 500 {
				t.Fatal("still syncing")
			}
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(30 * time.Millisecond)
	}
	toast := func() string { return takeMessage(a) }

	sync(true, func() {})
	if sc := a.seaSceneSnapshot(); sc.LiveWeather != "snow" || toast() != "" {
		t.Errorf("a sync by itself: %+v", sc)
	}
	sync(true, func() { a.updateSeaScene(func(sc *store.SeaSceneConfig) { sc.WeatherMode = "rain" }) })
	if sc := a.seaSceneSnapshot(); sc.WeatherMode != "rain" {
		t.Errorf("the sync put %q over the user's choice", sc.WeatherMode)
	}
	sync(false, func() {})
	if sc := a.seaSceneSnapshot(); sc.WeatherMode != "live" || !strings.HasPrefix(toast(), "已同步 哈尔滨 实况") {
		t.Errorf("a sync the user asked for: %+v", sc)
	}
	up = false
	sync(true, func() {})
	if a.sceneSyncErr != "" {
		t.Errorf("a failed sync by itself complains: %s", a.sceneSyncErr)
	}
	sync(false, func() {})
	if a.sceneSyncErr != "天气服务暂时不可用，稍后再试" {
		t.Errorf("the user reads %q", a.sceneSyncErr)
	}
}
