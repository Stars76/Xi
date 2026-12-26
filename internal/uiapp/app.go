package uiapp

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Stars76/Xi/internal/assets"
	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/notes"
	"github.com/Stars76/Xi/internal/release"
	"github.com/Stars76/Xi/internal/sound"
	"github.com/Stars76/Xi/internal/stats"
	"github.com/Stars76/Xi/internal/store"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/Stars76/Xi/internal/todo"
	"github.com/Stars76/Xi/internal/weather"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const AppVersion = "3.2.0"

// App coordinates domain services, native windows, tray, audio, and UI state.
type App struct {
	Store   *store.Store
	Log     *store.Logger
	Timer   *timer.Engine
	Alarm   *timer.AlarmScheduler
	Todo    *todo.Service
	Sound   *sound.Player
	Ambient *sound.AmbientEngine
	Weather *weather.Client

	MainWin  *mygo.Window
	TimerWin *mygo.Window
	Tray     *TrayController

	stageSea   *SeaState
	miniSea    *SeaState
	awakeRel   func() // lets the computer sleep again, nil when it may
	quitting   bool
	trayHinted bool
	nowFn      func() time.Time
	customNow  bool

	// Main window navigation & modals
	activeOverlay    string // "" | "focus" | "calendar" | "settings" | "stats"
	sidebarCollapsed bool
	onlyOpen         bool
	doneGroupOpen    bool
	collapsed        map[string]bool
	calMonth         time.Time
	calFocus         string // the day of the calendar to put the keyboard on, on the next frame
	tlDrawerOpen     bool
	checkRippleID    string
	checkRippleAt    time.Time
	autostartLoaded  bool
	autostartOn      bool

	// Todo interactions
	newTaskDraft   string
	editingTaskID  string
	editingTaskVal string
	subAddTaskID   string
	subAddDraft    string
	editingSubKey  string // taskID/subID
	editingSubVal  string
	alarmTaskID    string
	moveTaskID     string    // the task a new day is being chosen for
	moveByKey      bool      // with the keyboard
	moveDate       time.Time // the day chosen in its calendar
	alarmInputStr  string
	todoScroll     ui.ScrollState
	search         taskSearch
	foundTaskID    string // the task search opened, marked since foundAt
	foundAt        time.Time
	foundScroll    bool   // bring it into view on the next frame
	focusNewTask   bool   // Ctrl+N: focus the new-task input on the next frame
	keyTaskID      string // the task whose line the keyboard is on
	focusTaskID    string // the task to put it on, on the next frame
	undos          []undoStep
	mistake        mistake
	toastFloor     float32   // what the messages stay above on this frame
	stageBindAll   bool      // Focus Clock: quick-bind strip expanded to every open task
	bindPickOpen   bool      // Today page: "which task is this round for?" picker
	resetArmedAt   time.Time // first click on 重置 during an active round arms a confirm step
	roundAsk       roundAsk

	// Settings view
	newDailyDraft string
	newDailyDays  repeatPick
	editingDid    string
	editingDVal   string
	editingDDays  repeatPick
	focusDaily    string // the repeating task to put the keyboard on, on the next frame
	tplTab        int    // 0=daily, 1=task, 2=weekly
	tplDraft      [3]string
	tplSaved      [3]string // the drafts as they are stored
	tplPreview    string
	tplPreviewOf  string // what tplPreview was made of
	tplShowPrev   bool
	settingsScrl  ui.ScrollState
	licensesOpen  bool

	// The data itself: see safety.go.
	notices      []notice
	restore      restoreAsk
	allBackups   bool // list every backup, not just the newest
	clearAskOpen bool
	askingQuit   bool // the question of askQuit is open
	quitUnsaved  bool // the user said to end the app without what can't be saved

	// Statistics & daily timeline
	statsTab         int // 0=day, 1=week, 2=month
	tlDayKey         string
	tlScroll         ui.ScrollState
	tlScrolledDay    string
	tlFormOpen       bool
	tlForm           timeForm
	tlFocusAdd       bool   // put the keyboard on 补录时段 on the next frame
	tlActionKey      string // currently clicked block key for quick edit/hide/note
	statsScroll      ui.ScrollState
	cachedOverrides  store.TimelineOverrides
	overridesDirty   bool
	cachedTlDay      string
	cachedTlBlocks   []stats.TimelineBlock
	cachedTlHidden   []string
	tlCacheDirty     bool
	cachedSumPeriod  string
	cachedSumDay     string
	cachedSummary    stats.PeriodSummary
	summaryDirty     bool
	cachedYearDay    string
	cachedYearSum    stats.YearSummary
	yearDirty        bool
	yearSelDay       string // year heatmap: day pinned by a click
	focusRecord      string // the record to put the keyboard on, on the next frame
	statsOnlyUnbound bool
	statsShowAllRecs bool

	// Compact timer window overlays & completion screen
	timerMiniPill    bool
	pillPlace        *unfolded // nil if the pill was not unfolded, or moved since
	cardSize         mygo.Size // of the floating window before it became the pill
	timerShowSetup   bool
	timerShowSet     bool
	clockDialogPip   bool // those two show in the floating window, not in the main one
	timerCustomMin   string
	planEdit         *timer.PlanPreset // the plan being edited in the setup overlay
	timerDoneVisible bool
	timerDoneEv      *timer.Event
	timerDoneDetail  bool
	confettiAt       time.Time

	// ASCII Sea Scene (weather, time-of-day lighting, random encounters & atlas)
	seaScene       store.SeaSceneConfig
	sceneModalOpen bool
	sceneCityDraft string
	sceneSyncBusy  bool
	sceneSyncErr   string
	weatherDue     time.Time // when to fetch the live weather next
	weatherFails   int       // in a row
	updateDue      time.Time // not to look for a new version before, after it failed
	choresStop     chan struct{}

	// Pending cross-thread notifications/toasts and frame caches
	mu              sync.Mutex
	pending         []pendingToast
	sysDark         bool
	hasSysDark      bool
	cachedTotals    map[string]int
	totalsDirty     bool
	cachedRecovery  store.RecoveryInfo
	cachedBackups   []store.Backup
	recoveryDirty   bool
	lastMainChipSig string
	lastTaskbar     mygo.ProgressBar

	// The program itself: see launch.go, hotkeys.go and update.go.
	launch     Launch
	desktop    bool // StartDesktop has run: there is a taskbar, a tray and a keyboard to talk to
	appPrefs   store.AppPrefs
	toggleKey  globalKey
	showKey    globalKey
	Releases   *release.Client
	updateBusy bool
}

type AppConfig struct {
	UserDataDir string
	Now         func() time.Time
	// Mono overrides the timer's monotonic clock; tests and screenshot generation use it to put a
	// round at an exact point. Nil means the real clock.
	Mono func() time.Duration
	// OnUnreadable decides what to do when the data file is there but can't be read, see AskUnreadable.
	OnUnreadable func(error) UnreadableChoice
	Launch       Launch
	// LastCrash is the report of a crash that ended the last run, see WatchCrashes.
	LastCrash string
}

// NewApp opens the data and sets up the app. It returns nil when the data file can't be read and
// cfg.OnUnreadable chose to quit.
func NewApp(cfg AppConfig) *App {
	dir := cfg.UserDataDir
	logDir := filepath.Join(dir, "logs")
	logger := store.NewLogger(logDir)
	st := store.NewStore(dir, logger)
	opened, ok := openStore(st, cfg.OnUnreadable)
	if !ok {
		return nil
	}
	logger.Info("汐", AppVersion, "存储文件:", st.File())
	firstStart := st.Empty()
	if !firstStart {
		_ = st.Flush() // what loading it put right belongs in today's backup
		st.RollingBackup()
	}

	customNow := cfg.Now != nil
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	a := &App{
		Store:          st,
		Log:            logger,
		Sound:          sound.NewPlayer(),
		Ambient:        sound.NewAmbientEngine(),
		Weather:        weather.NewClient(),
		Releases:       release.NewClient(AppVersion),
		launch:         cfg.Launch,
		stageSea:       NewSeaState(),
		miniSea:        NewSeaState(),
		nowFn:          nowFn,
		customNow:      customNow,
		calMonth:       time.Date(nowFn().Year(), nowFn().Month(), 1, 12, 0, 0, 0, time.Local),
		tlDayKey:       dateutil.TodayKey(nowFn()),
		totalsDirty:    true,
		recoveryDirty:  true,
		overridesDirty: true,
		tlCacheDirty:   true,
		summaryDirty:   true,
		yearDirty:      true,
	}

	a.Todo = todo.NewService(st, logger, nowFn)
	a.Todo.Init()
	a.loadViewPrefs()
	a.loadTemplateDrafts()
	a.loadSeaScene()

	a.Timer = timer.NewEngine(timer.Options{
		Store: st,
		Log:   logger,
		Now:   nowFn,
		Mono:  cfg.Mono,
		OnBroadcast: func(snap timer.Snapshot) {
			a.onTimerBroadcast(snap)
		},
		OnEvent: func(ev timer.Event) {
			a.onTimerEvent(ev)
		},
		Notify: func(title, body string) {
			a.SendNotification(title, body, a.OpenMainWindow)
		},
	})
	a.Alarm = timer.NewAlarmScheduler(st, logger, a.alarmDue, nowFn)

	a.Timer.Init()
	before := a.loadAppPrefs() // writes; the timer tells by an empty store that this is the first start
	a.followBoundTask()
	st.OnSaveState(a.saveStateChanged)

	var backedUp time.Time
	if info, err := os.Stat(opened.Backup); err == nil {
		backedUp = info.ModTime()
	}
	if text := openedNotice(opened, backedUp, nowFn()); text != "" {
		logger.Warn(text)
		a.notices = append(a.notices, notice{text, "打开数据文件夹", func() { a.openFolder(st.Dir()) }})
	}
	if !firstStart && before != AppVersion && !release.Newer(before, AppVersion) {
		a.SetPendingAction("汐已更新到 "+AppVersion, "看看变化", func() { a.openPage(release.Notes) })
	}
	if f := cfg.LastCrash; f != "" {
		logger.Warn("上次运行意外结束，记录在", f)
		a.SetPendingAction("汐上次意外退出了，数据都在", "看记录", func() { mygo.Shell.ShowItemInFolder(f) })
	}
	return a
}

func (a *App) now() time.Time {
	return a.nowFn()
}

// liveNow returns a deterministic timestamp only in tests with an injected clock;
// in the live desktop app it returns zero so 60fps GPU paint callbacks sample live time.Now() every frame.
func (a *App) liveNow() time.Time {
	if a.customNow {
		return a.nowFn()
	}
	return time.Time{}
}

func (a *App) loadSeaScene() {
	sc := store.DefaultSeaSceneConfig()
	if a.Store.GetJSON(store.KeySeaScene, &sc) {
		sc.Normalize()
	}
	a.mu.Lock()
	a.seaScene = sc
	a.sceneCityDraft = sc.City
	a.mu.Unlock()
}

func (a *App) seaSceneSnapshot() store.SeaSceneConfig {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.seaSceneLocked()
}

// seaSceneLocked copies the scene, maps and all, for use without a.mu.
func (a *App) seaSceneLocked() store.SeaSceneConfig {
	cp := a.seaScene
	cp.Sightings = maps.Clone(cp.Sightings)
	cp.LastSeen = maps.Clone(cp.LastSeen)
	return cp
}

func (a *App) updateSeaScene(fn func(*store.SeaSceneConfig)) {
	a.mu.Lock()
	fn(&a.seaScene)
	a.seaScene.Normalize()
	cp := a.seaSceneLocked()
	a.mu.Unlock()
	a.Store.SetJSON(store.KeySeaScene, cp)
	if a.Timer != nil {
		a.syncAmbientAudio(a.Timer.Snapshot())
	}
	a.InvalidateAll()
}

func (a *App) syncAmbientAudio(snap timer.Snapshot) {
	if a.Ambient == nil {
		return
	}
	sc := a.seaSceneSnapshot()
	wantPlay := sc.AmbientOn && snap.Timer.Running && snap.Timer.Phase == "focus"
	a.Ambient.Sync(wantPlay, a.effectiveWeather(), sc.AmbientVolume)
}

// handleOceanClick answers a click at px, py in the box sea.
func (a *App) handleOceanClick(sea ui.Element, px, py float32, pip bool) {
	at := sea.LayoutBounds()
	kind, snd, caught := a.stageSea.HandleOceanClick(at.X+px, at.Y+py, pip, a.now())
	if kind == "" {
		return
	}
	if a.Timer != nil && a.Timer.Prefs().Sound && snd != "" {
		a.Sound.Play(snd)
	}
	if caught {
		a.updateSeaScene(func(sc *store.SeaSceneConfig) {
			sc.FishCaught++
		})
	} else {
		a.InvalidateAll()
	}
}

func (a *App) effectiveWeather() string {
	a.mu.Lock()
	mode := a.seaScene.WeatherMode
	live := a.seaScene.LiveWeather
	a.mu.Unlock()
	if mode == "live" {
		if live != "" {
			return live
		}
		return "clear"
	}
	if mode == "" {
		return "clear"
	}
	return mode
}

func (a *App) recordNaturalEncounter(kind string) {
	if kind == "" {
		return
	}
	today := a.Todo.TodayKey()
	a.updateSeaScene(func(sc *store.SeaSceneConfig) {
		sc.Sightings[kind]++
		sc.LastSeen[kind] = today
	})
}

func (a *App) summonEncounter(kind string) string {
	now := a.now()
	chosen := a.stageSea.TriggerEncounter(kind, now, false)
	a.InvalidateAll()
	return chosen
}

// syncLiveWeatherAsync fetches the weather of city, in place of the one shown. By itself the app does so
// without a word, and only for as long as the scene follows the weather.
func (a *App) syncLiveWeatherAsync(city string, forceGeocode, byItself bool) {
	q := strings.TrimSpace(city)
	if q == "" {
		a.mu.Lock()
		a.sceneSyncErr = "请先输入城市名（如：杭州、北京、Tokyo）"
		a.sceneSyncBusy = false
		a.mu.Unlock()
		a.InvalidateAll()
		return
	}
	a.mu.Lock()
	if a.sceneSyncBusy {
		a.mu.Unlock()
		return
	}
	a.sceneSyncBusy = true
	a.sceneSyncErr = ""
	cachedCity := a.seaScene.City
	cachedResolved := a.seaScene.ResolvedCity
	cachedLat := a.seaScene.Lat
	cachedLon := a.seaScene.Lon
	a.mu.Unlock()
	a.InvalidateAll()

	failed := func(err error) {
		a.Log.Warn("天气同步失败", err, errors.Unwrap(err))
		a.mu.Lock()
		a.sceneSyncBusy = false
		a.weatherFails++
		a.weatherDue = a.now().Add(min(weatherEvery, time.Minute<<min(a.weatherFails, 10)))
		if !byItself {
			a.sceneSyncErr = err.Error()
		}
		a.mu.Unlock()
		a.InvalidateAll()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()

		lat, lon, resolved := cachedLat, cachedLon, cachedResolved
		if forceGeocode || q != cachedCity || resolved == "" || (lat == 0 && lon == 0) {
			geo, err := a.Weather.Geocode(ctx, q)
			if err != nil {
				failed(err)
				return
			}
			lat, lon, resolved = geo.Lat, geo.Lon, geo.Name
		}
		cur, err := a.Weather.FetchCurrent(ctx, lat, lon)
		if err != nil {
			failed(err)
			return
		}
		tempVal := cur.TempC
		a.mu.Lock()
		a.sceneSyncBusy = false
		a.sceneSyncErr = ""
		a.weatherFails = 0
		a.weatherDue = a.now().Add(weatherEvery)
		if byItself && (a.seaScene.WeatherMode != "live" || a.seaScene.City != cachedCity) {
			a.mu.Unlock() // the user has chosen another weather meanwhile
			a.InvalidateAll()
			return
		}
		a.seaScene.City = q
		a.seaScene.ResolvedCity = resolved
		a.seaScene.Lat = lat
		a.seaScene.Lon = lon
		a.seaScene.LiveWeather = cur.Weather
		a.seaScene.LiveCode = cur.WMOCode
		a.seaScene.LiveTempC = &tempVal
		a.seaScene.LiveUpdatedAt = cur.FetchedAt.UTC().Format(time.RFC3339)
		a.seaScene.WeatherMode = "live"
		a.seaScene.Normalize()
		cp := a.seaSceneLocked()
		a.mu.Unlock()

		a.Store.SetJSON(store.KeySeaScene, cp)
		a.InvalidateAll()
		if !byItself {
			a.SetPendingToast(fmt.Sprintf("已同步 %s 实况：%s %s", resolved, weather.Sky(cur.WMOCode), formatTemp(cur.TempC)), nil)
		}
	}()
}

// weatherEvery is how often the live weather is fetched. After a failure it is tried again sooner, in 2
// minutes, 4, 8 and so on.
const weatherEvery = 45 * time.Minute

// startChores has the app see to what comes up by the clock, once a minute.
func (a *App) startChores() {
	a.mu.Lock()
	if a.choresStop != nil {
		a.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	a.choresStop = stop
	a.mu.Unlock()

	a.chores()
	go func() {
		tk := time.NewTicker(time.Minute)
		defer tk.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tk.C:
				a.chores()
			}
		}
	}()
}

func (a *App) stopChores() {
	a.mu.Lock()
	ch := a.choresStop
	a.choresStop = nil
	a.mu.Unlock()
	if ch != nil {
		close(ch)
	}
}

// chores follows the computer into another time zone, and fetches what the app fetches by itself, only
// if the user has turned that on: the live weather, and once a week the number of the newest version.
func (a *App) chores() {
	if zone, changed := followZone(); changed {
		a.Log.Info("电脑换了时区", zone)
		a.Timer.Tick()
		a.Alarm.Tick()
		a.markStatsDirty()
		a.InvalidateAll()
	}
	a.mu.Lock()
	city := a.seaScene.City
	fetch := a.seaScene.WeatherMode == "live" && strings.TrimSpace(city) != "" && !a.now().Before(a.weatherDue)
	a.mu.Unlock()
	if fetch {
		a.syncLiveWeatherAsync(city, false, true)
	}
	a.checkForUpdateIfDue()
}

func (a *App) loadViewPrefs() {
	vp := a.Todo.ViewPrefs()
	a.onlyOpen = vp.OnlyOpen
	a.sidebarCollapsed = vp.SidebarCollapsed
	a.tlDrawerOpen = vp.TimelineOpen
	a.doneGroupOpen = vp.DoneGroupOpen
	a.collapsed = map[string]bool{}
	for _, id := range vp.Collapsed {
		a.collapsed[id] = true
	}
}

func (a *App) saveTodoViewPrefs() {
	var col []string // of the tasks there still are
	for _, day := range a.Todo.Days() {
		for _, t := range day.Tasks {
			if a.collapsed[t.ID] {
				col = append(col, t.ID)
			}
		}
	}
	a.Todo.SaveViewPrefs(store.TodoViewPrefs{
		OnlyOpen:         a.onlyOpen,
		Collapsed:        col,
		SidebarCollapsed: a.sidebarCollapsed,
		TimelineOpen:     a.tlDrawerOpen,
		DoneGroupOpen:    a.doneGroupOpen,
	})
}

// alarmDue tells the user of a task's alarm, on any goroutine: with a sound, a notification, and a line in
// the app for whoever has it open, as Windows may be holding notifications back.
func (a *App) alarmDue(title, body string) {
	if a.Timer.Prefs().Sound {
		a.Sound.Play("warn")
	}
	a.SendNotification(title, body, a.openToday)
	a.SetPendingAction(title, "去看看", a.openToday)
}

// SendNotification shows a notification that calls onClick when the user clicks it. It makes no sound:
// the app plays its own.
func (a *App) SendNotification(title, body string, onClick func()) {
	if !mygo.App.IsReady() || !mygo.NotificationsSupported() {
		return
	}
	go func() {
		n := mygo.NewNotification(mygo.NotificationOptions{
			Title:  title,
			Body:   body,
			Silent: true,
		})
		n.OnClick(onClick)
		_ = n.Show()
	}()
}

// keepAwake keeps the computer from going to sleep by itself while the clock runs, which would stop it
// and swallow the sound at its end. The screen may still turn off.
func (a *App) keepAwake(running bool) {
	if !mygo.App.IsReady() {
		return
	}
	mygo.RunOnMain(func() {
		if running && a.awakeRel == nil {
			a.awakeRel = mygo.Power.KeepAwake("汐正在计时", false)
		} else if !running && a.awakeRel != nil {
			a.awakeRel()
			a.awakeRel = nil
		}
	})
}

func (a *App) markTotalsDirty() {
	a.mu.Lock()
	a.totalsDirty = true
	a.tlCacheDirty = true
	a.summaryDirty = true
	a.yearDirty = true
	a.mu.Unlock()
}

func (a *App) markStatsDirty() {
	a.mu.Lock()
	a.overridesDirty = true
	a.tlCacheDirty = true
	a.summaryDirty = true
	a.yearDirty = true
	a.mu.Unlock()
}

// recoveryInfo lists what is kept of damaged files, and the backups, newest first.
func (a *App) recoveryInfo() (store.RecoveryInfo, []store.Backup) {
	a.mu.Lock()
	if !a.recoveryDirty {
		defer a.mu.Unlock()
		return a.cachedRecovery, a.cachedBackups
	}
	a.mu.Unlock()

	rec, backups := a.Store.ListRecovery(), a.Store.Backups()
	a.mu.Lock()
	a.cachedRecovery, a.cachedBackups = rec, backups
	a.recoveryDirty = false
	a.mu.Unlock()
	return rec, backups
}

func (a *App) taskTotals() map[string]int {
	a.mu.Lock()
	if !a.totalsDirty && a.cachedTotals != nil {
		res := a.cachedTotals
		a.mu.Unlock()
		return res
	}
	a.mu.Unlock()

	totals := stats.TaskTotals(a.Store.History())

	a.mu.Lock()
	a.cachedTotals = totals
	a.totalsDirty = false
	a.mu.Unlock()
	return totals
}

func mainChipSignature(snap timer.Snapshot) string {
	t := snap.Timer
	taskKey := ""
	if t.Task != nil {
		taskKey = t.Task.Day + "|" + t.Task.ID + "|" + t.Task.Title
	}
	return fmt.Sprintf("%s|%d|%v|%v|%v|%s|%s|%v",
		t.Phase, t.TotalSec, t.Running, t.Paused, t.Idle, taskKey, snap.Prefs.Theme, snap.Prefs.CloseToTray)
}

// todayTideLevel returns a normalized [0.26..0.96] tide level combining today's task progress and focus minutes.
func (a *App) todayTideLevel(snap timer.Snapshot) (level float64, doneCount, totalCount int) {
	tasks := a.Todo.TasksForDay(a.Todo.TodayKey())
	totalCount = len(tasks)
	for _, t := range tasks {
		if t.Done {
			doneCount++
		}
	}
	taskRatio := 0.0
	if totalCount > 0 {
		taskRatio = float64(doneCount) / float64(totalCount)
	}
	focusRatio := float64(snap.Stats.Minutes) / 120.0
	if focusRatio > 1 {
		focusRatio = 1
	}
	combined := taskRatio*0.58 + focusRatio*0.42
	level = 0.26 + combined*0.70
	return level, doneCount, totalCount
}

func (a *App) onTimerBroadcast(snap timer.Snapshot) {
	a.keepAwake(snap.Timer.Running)
	a.syncAmbientAudio(snap)
	if a.Tray != nil {
		a.Tray.Refresh(snap)
	}
	SyncNativeThemeMode(snap.Prefs.Theme)
	a.syncTaskbar(snap)

	sig := mainChipSignature(snap)
	a.mu.Lock()
	mainChanged := sig != a.lastMainChipSig
	if mainChanged {
		a.lastMainChipSig = sig
	}
	a.mu.Unlock()

	if (mainChanged || a.mainShowsTime(snap)) && a.MainWin != nil && !a.MainWin.IsDestroyed() && a.MainWin.IsVisible() {
		a.MainWin.Invalidate()
	}
	if a.TimerWin != nil && !a.TimerWin.IsDestroyed() && a.TimerWin.IsVisible() {
		a.TimerWin.Invalidate()
	}
}

// taskbarProgress is how far the round has come, for the taskbar button: blue while it runs, yellow
// while it is paused and nothing without one. It goes in steps of a hundredth, about what the button
// can show, so that it doesn't change every second.
func taskbarProgress(t timer.TimerView) mygo.ProgressBar {
	if t.TotalSec <= 0 || !t.Running && !t.Paused {
		return mygo.ProgressBar{}
	}
	done := 1 - float64(t.LeftSec)/float64(t.TotalSec)
	bar := mygo.ProgressBar{State: mygo.ProgressNormal, Value: math.Round(done*100) / 100}
	if t.Paused {
		bar.State = mygo.ProgressPaused
	}
	return bar
}

// syncTaskbar shows the round on the main window's taskbar button. The floating window has none.
func (a *App) syncTaskbar(snap timer.Snapshot) {
	if a.MainWin == nil || a.MainWin.IsDestroyed() {
		return
	}
	bar := taskbarProgress(snap.Timer)
	a.mu.Lock()
	changed := bar != a.lastTaskbar
	a.lastTaskbar = bar
	a.mu.Unlock()
	if changed {
		a.MainWin.SetProgressBar(bar)
	}
}

// mainShowsTime reports whether the main window has a clock to keep going. Every page shows the
// remaining time while a round runs, in the title bar if nowhere else.
func (a *App) mainShowsTime(snap timer.Snapshot) bool {
	return snap.Timer.Running || a.activeOverlay == "focus"
}

func (a *App) onTimerEvent(ev timer.Event) {
	switch ev.Type {
	case "await-plan":
		mygo.RunOnMain(func() {
			a.timerDoneVisible = false
			if a.MainWin != nil && !a.MainWin.IsDestroyed() && a.MainWin.IsVisible() {
				a.openClockDialog(&a.timerShowSetup, false)
				a.activeOverlay = "focus"
				a.MainWin.Focus()
			} else {
				a.openClockDialog(&a.timerShowSetup, true)
				a.showFloating(false)
			}
			a.InvalidateAll()
		})
	case "plan-advance":
		if a.Timer.Prefs().Sound && !ev.Silent {
			chime := "break"
			if ev.PrevPhase == "focus" || (ev.PrevPhase == "" && ev.Phase != "focus") {
				chime = "focus"
			}
			a.Sound.Play(chime)
		}
		a.markTotalsDirty()
		phaseWord := "休息"
		if ev.Phase == "focus" {
			phaseWord = "专注"
		}
		msg := fmt.Sprintf("%s · 第 %d/%d 段：%s %d 分钟", ev.Name, ev.Index+1, ev.Total, phaseWord, ev.Minutes)
		if ev.Waiting {
			msg += "，等你开始"
		}
		a.SetPendingToast(msg, nil)
		a.InvalidateAll()
	case "done":
		a.markTotalsDirty()
		if !ev.Silent {
			if a.Timer.Prefs().Sound {
				if ev.Phase == "focus" {
					a.Sound.Play("focus")
				} else {
					a.Sound.Play("break")
				}
			}
			// Reward completed focus rounds with a celebratory blue whale (or another ocean easter egg).
			if ev.Phase == "focus" && a.seaSceneSnapshot().EncountersOn {
				kind := a.stageSea.TriggerEncounter(EncounterWhale, a.now(), true)
				a.recordNaturalEncounter(kind)
			}
			evCopy := ev
			runOnUI(a.MainWin, func() {
				a.timerDoneEv = &evCopy
				a.timerDoneVisible = true
				a.timerDoneDetail = false
				a.confettiAt = time.Now()
				a.InvalidateAll()
			})
		} else {
			a.InvalidateAll()
		}
	case "abandoned", "break-skipped":
		a.markTotalsDirty()
		a.InvalidateAll()
	case "day-rollover":
		runOnUI(a.MainWin, func() { a.beginDay(ev.Prev) })
	}
}

// beginDay moves the app on to today when the date changes while it is open: unfinished tasks come
// along, daily tasks appear, and pages that showed prev, the day that was today, follow.
func (a *App) beginDay(prev string) {
	a.Todo.BeginDay(prev)
	a.followBoundTask()
	if a.tlDayKey == prev {
		a.tlDayKey = a.Todo.TodayKey()
		a.tlScrolledDay = ""
	}
	if strings.HasPrefix(prev, a.calMonth.Format("2006-01")) {
		now := a.now()
		a.calMonth = time.Date(now.Year(), now.Month(), 1, 12, 0, 0, 0, time.Local)
	}
	_ = a.Store.Flush()
	a.Store.RollingBackup()
	a.mu.Lock()
	a.recoveryDirty = true
	a.mu.Unlock()
	a.markTotalsDirty()
	a.InvalidateAll()
}

// followBoundTask keeps the current round with its task when that has moved on to today.
func (a *App) followBoundTask() {
	ref := a.Timer.Snapshot().Timer.Task
	if ref == nil {
		return
	}
	today := a.Todo.TodayKey()
	for _, t := range a.Todo.TasksForDay(today) {
		if t.ID == ref.ID {
			a.Timer.MoveTask(ref.ID, today)
			return
		}
	}
}

// pendingToast is a message for the next frame of the main window, with a button that does something if do
// is not nil.
type pendingToast struct {
	msg, label string
	do         func()
	at         time.Time
}

// SetPendingToast shows msg in the main window: from any goroutine, and only if the window is there to
// show it now. The floating window has its controls where a message would go.
func (a *App) SetPendingToast(msg string, undo func()) { a.SetPendingAction(msg, "撤销", undo) }

// SetPendingAction is SetPendingToast with another button than 撤销.
func (a *App) SetPendingAction(msg, label string, do func()) {
	const most = 3 // that show at a time
	a.mu.Lock()
	a.pending = append(a.pending, pendingToast{msg, label, do, a.now()})
	a.pending = a.pending[max(0, len(a.pending)-most):]
	a.mu.Unlock()
	a.InvalidateAll()
}

func (a *App) consumePendingToast(c *ui.Context) {
	const late = 10 * time.Second
	a.mu.Lock()
	pending, now := a.pending, a.now()
	a.pending = nil
	a.mu.Unlock()
	for _, t := range pending {
		switch {
		case now.Sub(t.at) > late:
		case t.do != nil:
			c.ToastAction(t.msg, t.label, t.do)
		default:
			c.Toast(t.msg)
		}
	}
}

func (a *App) InvalidateAll() {
	if a.MainWin != nil && !a.MainWin.IsDestroyed() {
		a.MainWin.Invalidate()
	}
	if a.TimerWin != nil && !a.TimerWin.IsDestroyed() {
		a.TimerWin.Invalidate()
	}
}

func (a *App) paletteOf(c *ui.Context) (*ui.Theme, Palette) {
	a.mu.Lock()
	sysDark := a.sysDark
	hasSys := a.hasSysDark
	a.mu.Unlock()
	if !hasSys {
		sysDark = c.Theme().Dark
	}
	return BuildUITheme(ResolveDark(a.Timer.Prefs().Theme, sysDark), a.highContrast(c))
}

// highContrast reports whether the user wants more contrast, by the app's own setting or by Windows'.
func (a *App) highContrast(c *ui.Context) bool {
	return a.Timer.Prefs().HighContrast || c.Preferences().HighContrast
}

func (a *App) windowBgCSS() string {
	a.mu.Lock()
	sysDark := a.sysDark
	hasSys := a.hasSysDark
	a.mu.Unlock()
	if !hasSys && mygo.App.IsReady() {
		sysDark = mygo.Theme.IsDark()
	}
	if ResolveDark(a.Timer.Prefs().Theme, sysDark) {
		return "#0D141E"
	}
	return "#F3F7FC"
}

func (a *App) OpenMainWindow() {
	if a.MainWin != nil && !a.MainWin.IsDestroyed() {
		if a.MainWin.IsMinimized() {
			a.MainWin.Restore()
		}
		if !a.MainWin.IsVisible() {
			a.MainWin.Show()
		}
		a.MainWin.Focus()
		return
	}

	size := roomFor(mygo.Size{Width: mainWidth, Height: mainHeight}, mygo.Screen.PrimaryDisplay().WorkArea)
	opts := mygo.WindowOptions{
		Title:           "汐",
		Width:           size.Width,
		Height:          size.Height,
		MinWidth:        minMainWidth,
		MinHeight:       minMainHeight,
		BackgroundColor: a.windowBgCSS(),
		StateKey:        "main",
		TitleBarStyle:   mygo.TitleBarHidden,
		Content:         ui.View(a.MainView),
	}
	if runtime.GOOS == "darwin" {
		opts.TrafficLightPosition = &mygo.Point{X: 18, Y: 20}
	} else {
		opts.HideWindowButtons = true
	}
	w := mygo.NewWindow(opts)
	keepReachable(w) // where it was the last time
	w.OnUnmaximize(func() { keepReachable(w) })
	_ = w.SetIcon(assets.AppIconPNG)
	w.OnClose(func(e *mygo.CloseEvent) {
		if a.quitting {
			return
		}
		prefs := a.Timer.Prefs()
		if prefs.CloseToTray && a.Tray != nil && a.Tray.Exists() {
			e.PreventDefault()
			w.Hide()
			if !a.trayHinted {
				a.trayHinted = true
				body := "专注钟继续计时。右键任务栏托盘图标可开始/暂停或退出。"
				if runtime.GOOS == "darwin" {
					body = "专注钟继续计时。点菜单栏图标可回到主窗，右键可开始/暂停或退出。"
				}
				a.SendNotification("汐 仍在后台运行", body, a.OpenMainWindow)
			}
			a.Log.Info("主窗已隐藏到托盘")
		}
	})
	w.OnClosed(func() {
		a.MainWin = nil
	})
	a.MainWin = w
	a.mu.Lock()
	a.lastTaskbar = mygo.ProgressBar{} // a new window has nothing on its button yet
	a.mu.Unlock()
	a.syncTaskbar(a.Timer.Snapshot())
}

// openToday opens the main window on today's tasks.
func (a *App) openToday() {
	a.navigate("")
	a.OpenMainWindow()
}

// StartDesktop opens what the command line asks for and joins the desktop: tray, taskbar, power events.
func (a *App) StartDesktop() {
	a.desktop = true
	a.mu.Lock()
	a.sysDark = mygo.Theme.IsDark()
	a.hasSysDark = true
	a.mu.Unlock()
	SyncNativeThemeMode(a.Timer.Prefs().Theme)
	if runtime.GOOS == "darwin" {
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{Role: mygo.RoleEditMenu},
			{Role: mygo.RoleViewMenu},
			{Role: mygo.RoleWindowMenu},
		}))
	}

	a.Tray = NewTray(a)
	if a.Timer.Prefs().Tray || a.launch.Hidden {
		a.Tray.Create()
	}

	a.Timer.StartTicker()
	a.Alarm.Start()
	a.startChores()

	switch l := a.launch; {
	case l.Compact:
		a.OpenTimerWindow()
	case l.Hidden && a.Tray.Exists():
		a.Log.Info("已静默启动至系统托盘")
	case l.NewTask:
		a.openNewTask()
	default:
		a.OpenMainWindow()
		if l.Toggle {
			a.primaryTimerAction(a.Timer.Snapshot(), false)
		}
	}
	a.takeGlobalKeys()
	a.setJumpList()
	if !mygo.IsDev() && !a.launch.Hidden {
		if err := RefreshAutostart(a.launch.UserData); err != nil {
			a.Log.Warn("开机自启的位置没有更新", err)
		}
	}
	whenAsked(a.Quit)

	mygo.Theme.OnUpdated(func() {
		a.mu.Lock()
		a.sysDark = mygo.Theme.IsDark()
		a.hasSysDark = true
		a.mu.Unlock()
		a.InvalidateAll()
	})
	mygo.Power.OnSuspend(func() {
		a.Log.Info("系统休眠，暂停心跳")
		a.Timer.PauseBeforeSleep()
	})
	mygo.Power.OnResume(func() {
		a.Log.Info("系统唤醒，重算计时")
		a.chores() // the computer may have woken up somewhere else
		a.Timer.ResumeAfterWake()
		a.Alarm.Tick()
	})
	mygo.Power.OnUnlockScreen(func() {
		a.Timer.Tick()
		a.Alarm.Tick()
	})
	mygo.App.OnActivate(func(hasVisible bool) {
		if !hasVisible {
			if a.launch.Compact {
				a.OpenTimerWindow()
			} else {
				a.OpenMainWindow()
			}
		} else {
			a.OpenMainWindow()
		}
	})
	mygo.App.OnWindowAllClosed(func() {
		if runtime.GOOS == "darwin" {
			return
		}
		if a.Tray != nil && a.Tray.Exists() && !a.quitting {
			return
		}
		mygo.App.Quit()
	})
	mygo.App.OnQuitCanceled(func() { a.quitting = false })
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if !a.savedForQuit(e.SessionEnding) {
			e.PreventDefault()
			return
		}
		a.quitting = true
		a.keepAwake(false)
		a.stopChores()
		if a.Ambient != nil {
			a.Ambient.Close()
		}
		a.Timer.StopTicker()
		a.Alarm.Stop()
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.Timer.Flush()
		_ = a.Store.Flush()
		if a.Tray != nil {
			a.Tray.Destroy()
		}
		a.Log.Info("退出")
	})
}

// Quit ends the app, tray and all.
func (a *App) Quit() { quitApp() }

// showTray adds the tray icon, or takes it away.
func (a *App) showTray(on bool) {
	switch {
	case a.Tray == nil:
	case on:
		a.Tray.Create()
	default:
		a.Tray.Destroy()
	}
}

// navigate switches the main-window page ("" = Today, on today) and refreshes the caches that page reads.
func (a *App) navigate(id string) {
	switch id {
	case "stats":
		a.showDay(a.Todo.TodayKey())
		a.statsShowAllRecs = false
		a.markStatsDirty()
	case "settings":
		a.autostartLoaded = false
		a.mu.Lock()
		a.recoveryDirty = true
		a.mu.Unlock()
	}
	a.leaveList()
	if id == "" {
		a.goDay(a.Todo.TodayKey())
	}
	a.activeOverlay = id
}

// overlayOpen reports whether an in-page overlay or inline editor currently owns the keyboard,
// in which case global shortcuts stay out of the way. One left open on another page or day waits
// there, and leaves them alone.
func (a *App) overlayOpen() bool {
	if a.restore.open || a.clearAskOpen || a.askingRound(false) || a.search.open || a.timerDoneVisible {
		return true
	}
	switch a.activeOverlay {
	case "":
		withStep, _, _ := strings.Cut(a.editingSubKey, "/")
		open := []string{a.editingTaskID, withStep, a.subAddTaskID, a.alarmTaskID, a.moveTaskID}
		return slices.ContainsFunc(a.Todo.Tasks(), func(t store.Task) bool { return slices.Contains(open, t.ID) })
	case "focus":
		return a.sceneModalOpen || a.clockDialogOpen(false)
	case "stats":
		return a.tlFormOpen
	case "settings":
		return a.editingDid != ""
	}
	return false
}

// primaryTimerAction is the start / pause / resume toggle shared by buttons and the Space shortcut.
// From Today, an idle unbound start first asks which task the round is for.
func (a *App) primaryTimerAction(snap timer.Snapshot, askTask bool) {
	t := snap.Timer
	switch {
	case t.Running:
		a.Timer.Command("pause")
	case askTask && t.Idle && t.Phase == "focus" && t.Task == nil && a.hasOpenTaskToday():
		a.bindPickOpen = !a.bindPickOpen
	default:
		a.Timer.Command("start")
	}
}

// clockState says what the clock is doing: "专注中", "短休息", "已暂停".
func clockState(t timer.TimerView) string {
	switch {
	case t.Paused && t.Phase != "focus":
		return "休息已暂停"
	case t.Paused:
		return "已暂停"
	case t.Phase != "focus" && t.Idle:
		return t.PhaseLabel + "待开始"
	case t.Phase != "focus":
		return t.PhaseLabel
	case t.Running:
		return "专注中"
	}
	return "待机中"
}

// clockLook is how the state of the clock is coloured: quiet at rest, green while it runs, amber while it
// is paused.
func clockLook(t timer.TimerView, p Palette) (dot, bg, border, ink ui.Color) {
	switch {
	case t.Paused:
		return p.Warn, p.WarnBg, p.WarnLine, p.WarnInk
	case t.Running:
		return p.Run, p.SuccessSoft, p.SuccessLine, p.Success
	}
	return p.IdleDot, p.TimerChipBg, p.BorderMid, p.Navy
}

// breakExtra is how much longer a break gets at a time.
const breakExtra = 5 * time.Minute

// onBreak reports whether a break is in progress: it can be skipped, or made longer.
func onBreak(t timer.TimerView) bool { return t.Phase != "focus" && !t.Idle }

func (a *App) skipBreak() { a.Timer.Command("skipBreak") }
func (a *App) extendBreak() {
	a.Timer.Command("extendBreak", timer.CmdPayload{Sec: int(breakExtra.Seconds())})
}

func (a *App) hasOpenTaskToday() bool {
	for _, tk := range a.Todo.TasksForDay(a.Todo.TodayKey()) {
		if !tk.Done {
			return true
		}
	}
	return false
}

const resetConfirmWindow = 4 * time.Second

// Tests click faster than people.
var doubleClickTime = 500 * time.Millisecond

// resetArmed reports whether the reset button is currently waiting for its confirming second click.
func (a *App) resetArmed() bool {
	return !a.resetArmedAt.IsZero() && time.Since(a.resetArmedAt) < resetConfirmWindow
}

// requestReset resets immediately when no round is in progress. An in-progress round is recorded as
// abandoned by a reset, so it needs a second click within resetConfirmWindow.
func (a *App) requestReset(snap timer.Snapshot) {
	armed := a.resetArmed()
	if armed && time.Since(a.resetArmedAt) < doubleClickTime {
		return // the second click of a double click confirms nothing: the question was not there yet
	}
	if snap.Timer.StartedAt == "" || armed {
		a.resetArmedAt = time.Time{}
		a.Timer.Command("reset")
		return
	}
	a.resetArmedAt = time.Now()
	time.AfterFunc(resetConfirmWindow+50*time.Millisecond, a.InvalidateAll)
}

// roundAsk is a change to the timer that waits for the user to give up the round in progress.
type roundAsk struct {
	open    bool
	pip     bool   // asked in the floating window instead of the main one
	started string // when the round asked about began
	apply   func()
}

// roundLoss says what is lost when the round in progress is given up. It is empty when nothing is: no
// round has begun, or it is just a break.
func roundLoss(t timer.TimerView) string {
	switch {
	case t.StartedAt == "":
		return ""
	case t.Plan != nil:
		return fmt.Sprintf("「%s」正进行到第 %d/%d 段。放弃后整个计划到此为止，这一段会记为中断。", t.Plan.Name, t.Plan.Index+1, t.Plan.Total)
	case t.Phase == "focus":
		if mins := (int64(t.TotalSec)*1000 - t.LeftMs) / 60_000; mins > 0 {
			return fmt.Sprintf("这一轮已经专注了 %d 分钟。放弃后会记为中断，不计入专注时长。", mins)
		}
		return "这一轮刚开始。放弃后会记为中断。"
	}
	return ""
}

// changeRound runs apply, which replaces the current round, after asking when that loses something.
func (a *App) changeRound(pip bool, apply func()) {
	round := a.Timer.Snapshot().Timer
	if roundLoss(round) == "" {
		apply()
		return
	}
	a.roundAsk = roundAsk{open: true, pip: pip, started: round.StartedAt, apply: apply}
}

// askingRound reports whether the question of changeRound is showing in the given window.
func (a *App) askingRound(pip bool) bool {
	return a.roundAsk.open && a.roundAsk.pip == pip
}

func (a *App) renderRoundAsk(c *ui.Context, pip bool) {
	if !a.askingRound(pip) {
		return
	}
	round := a.Timer.Snapshot().Timer
	if round.StartedAt != a.roundAsk.started {
		a.roundAsk.open = false // the round ended by itself, there is nothing left to give up
		return
	}
	// The last button has the focus, and Escape means it.
	if ui.AlertDialog(c.Key("round-ask"), &a.roundAsk.open, "放弃这一轮？", roundLoss(round), "放弃并更换", "继续本轮") == 0 {
		a.roundAsk.apply()
	}
}

// focusOn starts a round on a task, or gives the task the one in progress if that has none. A round on
// another task ends only if the user says so. then runs once the clock is on the task.
func (a *App) focusOn(c *ui.Context, id, day string, then func()) {
	res := a.Timer.StartTask(id, day, false)
	switch {
	case res.OK:
		then()
	case res.Code == "timer-busy":
		a.changeRound(false, func() {
			a.Timer.Command("reset")
			if a.Timer.StartTask(id, day, false).OK {
				then()
			}
		})
	default:
		c.Toast(res.Error)
	}
}

// StartTaskFocus starts a round on a task of the list, with the length or the plan the clock is set to, and
// shows the Focus Clock, where both can still be changed.
func (a *App) StartTaskFocus(c *ui.Context, t store.Task) {
	a.focusOn(c, t.ID, a.Todo.ViewDay(), func() {
		a.closeClockDialogs(false)
		a.bindPickOpen = false
		a.timerDoneVisible = false
		a.activeOverlay = "focus"
		a.InvalidateAll()
	})
}

// LaunchImportPicker has the user choose a file to restore from.
func (a *App) LaunchImportPicker() {
	parent := a.MainWin
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  parent,
			Title:   "选择汐的备份文件",
			Filters: []mygo.FileFilter{{Name: "JSON 备份", Extensions: []string{"json"}}},
		})
		if err == nil && len(paths) > 0 {
			a.readBackup(paths[0])
		}
	}()
}

func (a *App) LaunchExportDialog() {
	parent := a.MainWin
	go func() {
		bundle := a.Store.ExportAll()
		raw, err := marshalPretty(bundle)
		if err != nil {
			a.SetPendingToast("导出序列化失败", nil)
			return
		}
		docsDir, _ := mygo.App.Path(mygo.PathDocuments)
		defPath := filepath.Join(docsDir, fmt.Sprintf("Xi-backup-%s.json", a.now().Format("2006-01-02")))
		dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      parent,
			Title:       "导出汐的备份",
			DefaultPath: defPath,
			Filters:     []mygo.FileFilter{{Name: "JSON 文件", Extensions: []string{"json"}}},
		})
		if err != nil || dest == "" {
			return
		}
		if werr := os.WriteFile(dest, raw, 0o644); werr != nil {
			a.Log.Warn("导出备份失败", dest, werr)
			a.SetPendingToast("没有导出："+saveTrouble(werr), nil)
			return
		}
		a.Log.Info("已导出备份到", dest)
		a.SetPendingToast("已导出备份文件", nil)
	}()
}

func (a *App) SaveNoteToFile(req notes.BuildRequest) {
	res := notes.BuildNote(a.Store, req, a.now())
	if !res.OK {
		a.SetPendingToast(res.Error, nil)
		return
	}
	parent := a.MainWin
	go func() {
		docsDir, _ := mygo.App.Path(mygo.PathDocuments)
		dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      parent,
			Title:       "导出笔记（Markdown）",
			DefaultPath: filepath.Join(docsDir, res.FileName),
			Filters:     []mygo.FileFilter{{Name: "Markdown", Extensions: []string{"md"}}},
		})
		if err != nil || dest == "" {
			return
		}
		if werr := os.WriteFile(dest, []byte(res.Text), 0o644); werr != nil {
			a.Log.Warn("导出笔记失败", dest, werr)
			a.SetPendingToast("没有导出："+saveTrouble(werr), nil)
			return
		}
		a.Log.Info("已导出笔记到", dest)
		a.SetPendingToast("已保存笔记："+filepath.Base(dest), nil)
	}()
}

func runOnUI(w *mygo.Window, fn func()) {
	if w != nil && !w.IsDestroyed() {
		w.Update(fn)
		return
	}
	if mygo.App.IsReady() {
		mygo.RunOnMain(fn)
	} else {
		fn()
	}
}
