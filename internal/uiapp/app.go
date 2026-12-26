package uiapp

import (
	"context"
	"errors"
	"fmt"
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

const AppVersion = "3.1.0"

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
	keepRunRel func()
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
	moveDate       time.Time // the day chosen in its calendar
	alarmTimeVal   time.Time
	alarmInputStr  string
	todoScroll     ui.ScrollState
	search         taskSearch
	foundTaskID    string // the task search opened, marked since foundAt
	foundAt        time.Time
	foundScroll    bool      // bring it into view on the next frame
	focusNewTask   bool      // Ctrl+N: focus the new-task input on the next frame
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
	tplTab        int // 0=daily, 1=task, 2=weekly
	tplDraft      [3]string
	tplPreview    string
	tplShowPrev   bool
	settingsScrl  ui.ScrollState

	// Data import / clear dialogs
	importOpen    bool
	importSummary *store.ImportSummary
	importBundle  []byte
	clearAskOpen  bool

	// Statistics & daily timeline
	statsTab         int // 0=day, 1=week, 2=month
	tlDayKey         string
	tlScroll         ui.ScrollState
	tlScrolledDay    string
	tlFormOpen       bool
	tlFormMode       string // "add" | "edit"
	tlEditKey        string
	tlFormTitle      string
	tlFormStart      string
	tlFormEnd        string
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
	yearHoverDay     string // year heatmap: day under the pointer at the last paint
	statsOnlyUnbound bool
	statsShowAllRecs bool

	// Compact timer window overlays & completion screen
	timerMiniPill    bool
	timerShowSetup   bool
	timerShowSet     bool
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
	netStopCh      chan struct{}

	// Pending cross-thread notifications/toasts and frame caches
	mu              sync.Mutex
	pendingToast    string
	pendingDo       func() // what the button of pendingToast does, nil for none
	pendingLabel    string
	pendingAt       time.Time
	sysDark         bool
	hasSysDark      bool
	cachedTotals    map[string]int
	totalsDirty     bool
	cachedRecovery  store.RecoveryInfo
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
	if !openStore(st, cfg.OnUnreadable) {
		return nil
	}
	logger.Info("汐", AppVersion, "存储文件:", st.File())
	st.RollingBackup()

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
		collapsed:      map[string]bool{},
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
	vp := a.Todo.ViewPrefs()
	a.onlyOpen = vp.OnlyOpen
	a.sidebarCollapsed = vp.SidebarCollapsed
	a.tlDrawerOpen = vp.TimelineOpen
	a.doneGroupOpen = vp.DoneGroupOpen
	for _, id := range vp.Collapsed {
		a.collapsed[id] = true
	}
	a.loadTemplateDrafts()
	a.loadSeaScene()
	firstStart := st.Empty()
	before := a.loadAppPrefs()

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
	a.Alarm = timer.NewAlarmScheduler(st, logger, func(title, body string) {
		a.SendNotification(title, body, a.openToday)
	}, nowFn)

	a.Timer.Init()
	a.followBoundTask()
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
	cp := a.seaScene
	cp.Sightings = make(map[string]int, len(a.seaScene.Sightings))
	for k, v := range a.seaScene.Sightings {
		cp.Sightings[k] = v
	}
	cp.LastSeen = make(map[string]string, len(a.seaScene.LastSeen))
	for k, v := range a.seaScene.LastSeen {
		cp.LastSeen[k] = v
	}
	return cp
}

func (a *App) updateSeaScene(fn func(*store.SeaSceneConfig)) {
	a.mu.Lock()
	fn(&a.seaScene)
	a.seaScene.Normalize()
	cp := a.seaScene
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

func (a *App) handleOceanClick(px, py float32) {
	kind, snd, caught := a.stageSea.HandleOceanClick(px, py, a.now())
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

func (a *App) applyFlowPreset(p store.FlowPreset) {
	theme := p.Theme
	if theme != "" {
		a.Timer.SetPrefs(timer.PrefsPatch{Theme: &theme})
	}
	if p.FocusMin >= 1 && p.FocusMin <= 180 {
		snap := a.Timer.Snapshot()
		if snap.Timer.Idle {
			a.Timer.Command("setDuration", timer.CmdPayload{Sec: p.FocusMin * 60})
		}
	}
	a.updateSeaScene(func(sc *store.SeaSceneConfig) {
		if p.WeatherMode != "" {
			sc.WeatherMode = p.WeatherMode
		}
		sc.AmbientOn = p.AmbientOn
		if p.AmbientVolume > 0 && p.AmbientVolume <= 1 {
			sc.AmbientVolume = p.AmbientVolume
		}
	})
}

func (a *App) saveCustomFlowPreset() {
	snap := a.Timer.Snapshot()
	mins := (snap.Phases.Focus + 30) / 60
	if mins < 1 {
		mins = 25
	}
	a.updateSeaScene(func(sc *store.SeaSceneConfig) {
		sc.CustomPreset = &store.FlowPreset{
			Name:          "我的预设",
			Theme:         snap.Prefs.Theme,
			WeatherMode:   sc.WeatherMode,
			FocusMin:      mins,
			AmbientOn:     sc.AmbientOn,
			AmbientVolume: sc.AmbientVolume,
		}
	})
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
		a.seaScene.LiveTempC = &tempVal
		a.seaScene.LiveUpdatedAt = cur.FetchedAt.UTC().Format(time.RFC3339)
		a.seaScene.WeatherMode = "live"
		a.seaScene.Normalize()
		cp := a.seaScene
		a.mu.Unlock()

		a.Store.SetJSON(store.KeySeaScene, cp)
		a.InvalidateAll()
		if !byItself {
			a.SetPendingToast(fmt.Sprintf("已同步 %s 实况：%s %s", resolved, weather.WeatherLabel(cur.Weather), formatTemp(cur.TempC)), nil)
		}
	}()
}

// startNetLoop fetches what the app fetches by itself, and only if the user has turned it on: the live
// weather, and the weekly look for a new version.
func (a *App) startNetLoop() {
	a.mu.Lock()
	if a.netStopCh != nil {
		a.mu.Unlock()
		return
	}
	stopCh := make(chan struct{})
	a.netStopCh = stopCh
	a.mu.Unlock()

	fetch := func() {
		if sc := a.seaSceneSnapshot(); sc.WeatherMode == "live" && strings.TrimSpace(sc.City) != "" {
			a.syncLiveWeatherAsync(sc.City, false, true)
		}
		a.checkForUpdateIfDue()
	}
	fetch()
	go func() {
		tk := time.NewTicker(45 * time.Minute)
		defer tk.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-tk.C:
				fetch()
			}
		}
	}()
}

func (a *App) stopNetLoop() {
	a.mu.Lock()
	ch := a.netStopCh
	a.netStopCh = nil
	a.mu.Unlock()
	if ch != nil {
		close(ch)
	}
}

func (a *App) loadTemplateDrafts() {
	var stored store.ExportTemplate
	has := a.Store.GetJSON(store.KeyExportTemplate, &stored)
	var ptr *store.ExportTemplate
	if has {
		ptr = &stored
	}
	kinds := []string{"daily", "task", "weekly"}
	for i, k := range kinds {
		a.tplDraft[i] = notes.Pick(ptr, k).Text
	}
}

func (a *App) saveTodoViewPrefs() {
	col := make([]string, 0, len(a.collapsed))
	for k, v := range a.collapsed {
		if v {
			col = append(col, k)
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

// SendNotification shows a notification that calls onClick when the user clicks it.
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

func (a *App) updateKeepRunning(running bool) {
	if !mygo.App.IsReady() {
		return
	}
	if running && a.keepRunRel == nil {
		a.keepRunRel = mygo.Power.KeepRunning("汐 专注计时中")
	} else if !running && a.keepRunRel != nil {
		rel := a.keepRunRel
		a.keepRunRel = nil
		rel()
	}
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

func (a *App) recoveryInfo() store.RecoveryInfo {
	a.mu.Lock()
	if !a.recoveryDirty {
		rec := a.cachedRecovery
		a.mu.Unlock()
		return rec
	}
	a.mu.Unlock()

	rec := a.Store.ListRecovery()
	a.mu.Lock()
	a.cachedRecovery = rec
	a.recoveryDirty = false
	a.mu.Unlock()
	return rec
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
	return fmt.Sprintf("%s|%d|%v|%v|%v|%v|%s|%s|%v",
		t.Phase, t.TotalSec, t.Running, t.Paused, t.Idle, t.Recovered, taskKey, snap.Prefs.Theme, snap.Prefs.CloseToTray)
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
	a.updateKeepRunning(snap.Timer.Running)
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
			a.timerShowSetup = true
			a.timerDoneVisible = false
			if a.MainWin != nil && !a.MainWin.IsDestroyed() && a.MainWin.IsVisible() {
				a.activeOverlay = "focus"
				a.MainWin.Focus()
			} else {
				a.OpenTimerWindow()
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
		a.SetPendingToast(fmt.Sprintf("%s · 第 %d/%d 段：%s %d 分钟", ev.Name, ev.Index+1, ev.Total, phaseWord, ev.Minutes), nil)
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
				if a.timerMiniPill {
					a.SetTimerMiniPill(false)
				}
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
	a.Store.RollingBackup()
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

// SetPendingToast shows msg in the main window: from any goroutine, and only if the window is there to
// show it now. The floating window has its controls where a message would go.
func (a *App) SetPendingToast(msg string, undo func()) { a.SetPendingAction(msg, "撤销", undo) }

// SetPendingAction is SetPendingToast with another button than 撤销.
func (a *App) SetPendingAction(msg, label string, do func()) {
	a.mu.Lock()
	a.pendingToast = msg
	a.pendingLabel = label
	a.pendingDo = do
	a.pendingAt = a.now()
	a.mu.Unlock()
	a.InvalidateAll()
}

func (a *App) consumePendingToast(c *ui.Context) {
	a.mu.Lock()
	msg := a.pendingToast
	label, do := a.pendingLabel, a.pendingDo
	late := a.now().Sub(a.pendingAt) > 10*time.Second
	a.pendingToast = ""
	a.pendingDo = nil
	a.mu.Unlock()
	if msg == "" || late {
		return
	}
	if do != nil {
		c.ToastAction(msg, label, do)
	} else {
		c.Toast(msg)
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
	mode := a.Timer.Prefs().Theme
	dark := ResolveDark(mode, sysDark)
	return BuildUITheme(dark)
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

	opts := mygo.WindowOptions{
		Title:           "汐",
		Width:           1060,
		Height:          780,
		MinWidth:        720,
		MinHeight:       560,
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
	a.Todo.GoToday()
	a.navigate("")
	a.OpenMainWindow()
}

func (a *App) OpenTimerWindow() {
	if a.TimerWin != nil && !a.TimerWin.IsDestroyed() {
		if !a.TimerWin.IsVisible() {
			a.TimerWin.Show()
		}
		a.TimerWin.Focus()
		return
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:             "专注钟",
		Width:             320,
		Height:            430,
		MinWidth:          210,
		MinHeight:         48,
		Frameless:         true,
		CornerRadius:      14,
		AlwaysOnTop:       true,
		SkipTaskbar:       true,
		DisableMaximize:   true,
		DisableMinimize:   true,
		DisableFullScreen: true,
		BackgroundColor:   a.windowBgCSS(),
		StateKey:          "timer-compact",
		Content:           ui.View(a.TimerView),
	})
	_ = w.SetIcon(assets.AppIconPNG)
	if runtime.GOOS == "darwin" {
		w.SetVisibleOnAllWorkspaces(true)
	}
	w.OnClosed(func() {
		a.TimerWin = nil
		a.timerMiniPill = false
		if a.askingRound(true) {
			a.roundAsk.open = false
		}
	})
	a.TimerWin = w
}

// SetTimerMiniPill toggles the compact timer between full ocean card (320x430) and floating mini pill (264x50).
func (a *App) SetTimerMiniPill(mini bool) {
	a.timerMiniPill = mini
	if mini {
		a.timerShowSetup = false
		a.timerShowSet = false
		a.timerDoneVisible = false
	}
	if a.TimerWin != nil && !a.TimerWin.IsDestroyed() {
		if mini {
			a.TimerWin.SetSize(264, 50)
		} else {
			a.TimerWin.SetSize(320, 430)
		}
		a.TimerWin.Invalidate()
	}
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
	a.startNetLoop()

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
	announce(AppVersion, a.Quit)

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
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.quitting = true
		a.updateKeepRunning(false)
		a.stopNetLoop()
		if a.Ambient != nil {
			a.Ambient.Close()
		}
		a.Timer.StopTicker()
		a.Alarm.Stop()
		a.Timer.Flush()
		_ = a.Store.Flush()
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
func (a *App) Quit() {
	mygo.RunOnMain(func() {
		a.quitting = true
		mygo.App.Quit()
	})
}

// navigate switches the main-window page ("" = Today) and refreshes the caches that page reads.
func (a *App) navigate(id string) {
	switch id {
	case "stats":
		a.tlDayKey = a.Todo.TodayKey()
		a.tlScrolledDay = ""
		a.statsShowAllRecs = false
		a.markStatsDirty()
	case "settings":
		a.autostartLoaded = false
		a.loadTemplateDrafts()
		a.mu.Lock()
		a.recoveryDirty = true
		a.mu.Unlock()
	}
	a.bindPickOpen = false
	a.activeOverlay = id
}

// overlayOpen reports whether an in-page overlay or inline editor currently owns the keyboard,
// in which case global shortcuts stay out of the way. One left open on another page or day waits
// there, and leaves them alone.
func (a *App) overlayOpen() bool {
	if a.importOpen || a.clearAskOpen || a.askingRound(false) || a.search.open || a.timerDoneVisible {
		return true
	}
	switch a.activeOverlay {
	case "":
		withStep, _, _ := strings.Cut(a.editingSubKey, "/")
		open := []string{a.editingTaskID, withStep, a.subAddTaskID, a.alarmTaskID, a.moveTaskID}
		return slices.ContainsFunc(a.Todo.Tasks(), func(t store.Task) bool { return slices.Contains(open, t.ID) })
	case "focus":
		return a.sceneModalOpen || a.timerShowSet || a.timerShowSetup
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
		return "休息暂停"
	case t.Paused:
		return "已暂停"
	case t.Phase != "focus":
		return t.PhaseLabel
	case t.Running:
		return "专注中"
	}
	return "待机中"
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

// copyDailyReview copies the Markdown daily review of day to the clipboard.
func (a *App) copyDailyReview(c *ui.Context, day string) {
	res := notes.BuildNote(a.Store, notes.BuildRequest{Kind: "daily", Day: day}, a.now())
	if !res.OK {
		c.Toast("生成复盘失败")
		return
	}
	c.WriteClipboard(res.Text)
	c.Toast("已复制「" + res.Name + "」到剪贴板")
}

const resetConfirmWindow = 4 * time.Second

// resetArmed reports whether the reset button is currently waiting for its confirming second click.
func (a *App) resetArmed() bool {
	return !a.resetArmedAt.IsZero() && time.Since(a.resetArmedAt) < resetConfirmWindow
}

// requestReset resets immediately when no round is in progress. An in-progress round is recorded as
// abandoned by a reset, so it needs a second click within resetConfirmWindow.
func (a *App) requestReset(snap timer.Snapshot) {
	if snap.Timer.StartedAt == "" || a.resetArmed() {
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
	if ui.AlertDialog(c, &a.roundAsk.open, "放弃这一轮？", roundLoss(round), "继续本轮", "放弃并更换") == 1 {
		a.roundAsk.apply()
	}
}

func (a *App) StartTaskFocus(c *ui.Context, t store.Task) {
	// One click starts the round with the current duration/plan; the plan can still be changed from the Focus Clock.
	res := a.Timer.StartTask(t.ID, a.Todo.ViewDay(), false)
	if !res.OK {
		c.Toast(res.Error)
		return
	}
	a.timerShowSetup = false
	a.bindPickOpen = false
	a.timerDoneVisible = false
	a.activeOverlay = "focus"
	if a.TimerWin != nil && !a.TimerWin.IsDestroyed() {
		a.TimerWin.Invalidate()
	}
}

func (a *App) LaunchImportPicker(c *ui.Context) {
	parent := a.MainWin
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  parent,
			Title:   "选择 汐 的备份文件",
			Filters: []mygo.FileFilter{{Name: "JSON 备份", Extensions: []string{"json"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		raw, rerr := os.ReadFile(paths[0])
		if rerr != nil {
			a.SetPendingToast("读取备份文件失败", nil)
			return
		}
		val := store.ValidateBundle(raw)
		if !val.OK {
			msg := strings.Join(val.Errors, "；")
			if len([]rune(msg)) > 120 {
				msg = string([]rune(msg)[:120])
			}
			a.SetPendingToast("备份校验失败："+msg, nil)
			return
		}
		runOnUI(parent, func() {
			a.importBundle = raw
			a.importSummary = val.Summary
			a.importOpen = true
		})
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
			Title:       "导出 汐 的备份",
			DefaultPath: defPath,
			Filters:     []mygo.FileFilter{{Name: "JSON 文件", Extensions: []string{"json"}}},
		})
		if err != nil || dest == "" {
			return
		}
		if werr := os.WriteFile(dest, raw, 0o644); werr != nil {
			a.SetPendingToast("导出保存失败："+werr.Error(), nil)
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
			a.SetPendingToast("导出笔记失败："+werr.Error(), nil)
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
