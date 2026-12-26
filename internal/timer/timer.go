package timer

import (
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/stats"
	"github.com/Stars76/Xi/internal/store"
)

const (
	TickInterval   = 250 * time.Millisecond
	ClockJumpLimit = 5 * time.Second
	// planPatience is how long after its end a step of a plan is still followed by the next one at once.
	// If it is noticed later, the computer has slept meanwhile and nobody was there.
	planPatience = time.Minute
	// endDriftLimit is how far the end of a running round may move before it is saved again.
	endDriftLimit = 2 * time.Second
)

type PlanPreset = store.PlanDef

// DefaultPlans are the plans as they come; Prefs.Plans has them as the user changed them.
var DefaultPlans = []PlanPreset{
	{Key: "classic", Name: "标准番茄", Rounds: 4, Focus: 25, Short: 5, Long: 15},
	{Key: "deep", Name: "深专注", Rounds: 2, Focus: 45, Short: 5, Long: 15},
	{Key: "sprint", Name: "短冲刺", Rounds: 4, Focus: 15, Short: 3, Long: 10},
	{Key: "marathon", Name: "长跑", Rounds: 2, Focus: 50, Short: 10, Long: 20},
}

func ExpandPlan(def PlanPreset) []store.PlanStep {
	steps := make([]store.PlanStep, 0, def.Rounds*2)
	for i := 0; i < def.Rounds; i++ {
		steps = append(steps, store.PlanStep{Phase: "focus", Sec: def.Focus * 60})
		if i < def.Rounds-1 {
			steps = append(steps, store.PlanStep{Phase: "short", Sec: def.Short * 60})
		}
	}
	if def.Long > 0 {
		steps = append(steps, store.PlanStep{Phase: "long", Sec: def.Long * 60})
	}
	return steps
}

func PhaseLabel(phase string) string {
	switch phase {
	case "short":
		return "短休息"
	case "long":
		return "长休息"
	default:
		return "专注"
	}
}

type Prefs struct {
	Sound        bool   `json:"sound"`
	Notify       bool   `json:"notify"`
	Motion       string `json:"motion"` // full | calm | off
	Theme        string `json:"theme"`  // light | dark | system
	Tray         bool   `json:"tray"`
	CloseToTray  bool   `json:"closeToTray"`
	HighContrast bool   `json:"highContrast"`
	ShowSeconds  bool   `json:"showSeconds"`
	Phases       Phases `json:"phases"`
	// Plans has the same keys in the same order as DefaultPlans. Snapshots share it: don't change it.
	Plans []PlanPreset `json:"plans"`
}

type Phases struct {
	Focus int `json:"focus"`
	Short int `json:"short"`
	Long  int `json:"long"`
}

func DefaultPrefs() Prefs {
	return Prefs{
		Sound:       true,
		Notify:      true,
		Motion:      "full",
		Theme:       "system",
		Tray:        true,
		CloseToTray: true,
		ShowSeconds: true,
		Phases:      Phases{Focus: 25 * 60, Short: 5 * 60, Long: 15 * 60},
		Plans:       slices.Clone(DefaultPlans),
	}
}

type PrefsPatch struct {
	Sound        *bool   `json:"sound,omitempty"`
	Notify       *bool   `json:"notify,omitempty"`
	Motion       *string `json:"motion,omitempty"`
	Theme        *string `json:"theme,omitempty"`
	Tray         *bool   `json:"tray,omitempty"`
	CloseToTray  *bool   `json:"closeToTray,omitempty"`
	HighContrast *bool   `json:"highContrast,omitempty"`
	ShowSeconds  *bool   `json:"showSeconds,omitempty"`
	FocusSec     *int    `json:"focusSec,omitempty"`
	ShortSec     *int    `json:"shortSec,omitempty"`
	LongSec      *int    `json:"longSec,omitempty"`
}

type Rejection struct {
	Command string `json:"command"`
	Reason  string `json:"reason"`
	At      string `json:"at"`
	From    string `json:"from"`
}

type PlanView struct {
	Name   string `json:"name"`
	Key    string `json:"key"`
	Index  int    `json:"index"`
	Total  int    `json:"total"`
	Rounds int    `json:"rounds"`
}

type TimerView struct {
	Phase      string          `json:"phase"`
	PhaseLabel string          `json:"phaseLabel"`
	TotalSec   int             `json:"totalSec"`
	LeftSec    int             `json:"leftSec"`
	LeftMs     int64           `json:"leftMs"`
	Running    bool            `json:"running"`
	StartedAt  string          `json:"startedAt"`
	PauseCount int             `json:"pauseCount"`
	PausedMs   int64           `json:"pausedMs"`
	Paused     bool            `json:"paused"`
	Idle       bool            `json:"idle"`
	Round      int             `json:"round"`
	Abandoned  bool            `json:"abandoned"`
	Task       *store.TaskRef  `json:"task"`
	AwaitPlan  bool            `json:"awaitPlan"`
	Plan       *PlanView       `json:"plan"`
	Progress   float64         `json:"progress"`
}

type Snapshot struct {
	Revision      int              `json:"revision"`
	ServerNow     int64            `json:"serverNow"`
	ClockJumpAt   int64            `json:"clockJumpAt"`
	SMState       string           `json:"smState"`
	LastRejection *Rejection       `json:"lastRejection"`
	Phases        Phases           `json:"phases"`
	Prefs         Prefs            `json:"prefs"`
	Stats         store.TimerStats `json:"stats"`
	Timer         TimerView        `json:"timer"`
}

type Event struct {
	Type           string `json:"type"` // done | abandoned | plan-advance | plan-set | phase-changed | break-skipped | day-rollover | await-plan
	Phase          string `json:"phase,omitempty"`
	PrevPhase      string `json:"prevPhase,omitempty"`
	Silent         bool   `json:"silent,omitempty"`
	Minutes        int    `json:"minutes,omitempty"`
	PlannedMinutes int    `json:"plannedMinutes,omitempty"`
	ActualMinutes  int    `json:"actualMinutes,omitempty"`
	ActualMs       int64  `json:"actualMs,omitempty"`
	Round          int    `json:"round,omitempty"`
	Rounds         int    `json:"rounds,omitempty"`
	MinutesToday   int    `json:"minutesToday,omitempty"`
	PauseCount     int    `json:"pauseCount,omitempty"`
	PausedMs       int64  `json:"pausedMs,omitempty"`
	StartedAt      string `json:"startedAt,omitempty"`
	FinishedAt     string `json:"finishedAt,omitempty"`
	AbandonedAt    string `json:"abandonedAt,omitempty"`
	Day            string `json:"day,omitempty"`
	Prev           string `json:"prev,omitempty"`
	TaskID         string `json:"taskId,omitempty"`
	TaskDay        string `json:"taskDay,omitempty"`
	TaskTitle      string `json:"taskTitle,omitempty"`
	Name           string `json:"name,omitempty"`
	Key            string `json:"key,omitempty"`
	Index          int    `json:"index,omitempty"`
	Total          int    `json:"total,omitempty"`
	TotalSec       int    `json:"totalSec,omitempty"`
	Steps          int    `json:"steps,omitempty"`
	Waiting        bool   `json:"waiting,omitempty"`  // the next step of the plan has not begun: nobody was there
	PlanDone       string `json:"planDone,omitempty"` // the name of the plan whose last step this was
	Early          bool   `json:"early,omitempty"`    // the user ended the round before its time was up
}

type StartTaskResult struct {
	OK       bool
	Code     string
	Error    string
	Snapshot Snapshot
}

type runtimeState struct {
	phase          string
	totalSec       int
	leftMs         int64
	running        bool
	endAtMs        int64
	startMonoMs    int64
	leftAtStartMs  int64
	startedAt      string
	pauseCount     int
	pausedMs       int64
	pauseStartedAt int64
	round          int
	abandoned      bool
	task           *store.TaskRef
	plan           *store.PlanState
	awaitPlan      bool
}

// Engine is the single authoritative timer state machine.
type Engine struct {
	mu          sync.Mutex
	store       *store.Store
	log         *store.Logger
	now         func() time.Time
	mono        func() time.Duration
	onBroadcast func(Snapshot)
	onEvent     func(Event)
	notify      func(title, body string)

	prefs         Prefs
	stats         store.TimerStats // today's focus time as in the statistics, so with what was entered by hand
	st            *runtimeState
	revision      int
	savedEndAtMs  int64 // when the running round ends, as last saved
	lastWallMs    int64
	lastMonoMs    int64
	clockJumpAt   int64
	lastRejection *Rejection
	finishing     bool
	abandoning    bool

	tickerMu sync.Mutex
	ticker   *time.Ticker
	stopCh   chan struct{}
}

type Options struct {
	Store       *store.Store
	Log         *store.Logger
	Now         func() time.Time
	Mono        func() time.Duration
	OnBroadcast func(Snapshot)
	OnEvent     func(Event)
	Notify      func(title, body string)
}

func NewEngine(opts Options) *Engine {
	boot := time.Now()
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	monoFn := opts.Mono
	if monoFn == nil {
		monoFn = func() time.Duration { return time.Since(boot) }
	}
	e := &Engine{
		store:       opts.Store,
		log:         opts.Log,
		now:         nowFn,
		mono:        monoFn,
		onBroadcast: opts.OnBroadcast,
		onEvent:     opts.OnEvent,
		notify:      opts.Notify,
		prefs:       DefaultPrefs(),
	}
	return e
}

func (e *Engine) nowMs() int64  { return e.now().UnixMilli() }
func (e *Engine) monoMs() int64 { return e.mono().Milliseconds() }
func (e *Engine) todayKey() string {
	return dateutil.TodayKey(e.now())
}

func (e *Engine) Init() Snapshot {
	e.mu.Lock()
	e.loadPrefsLocked()
	e.countTodayLocked()
	e.loadStateLocked()
	e.store.Remove("sisy-active-task")
	e.lastWallMs = e.nowMs()
	e.lastMonoMs = e.monoMs()
	snap, cb := e.prepareBroadcastLocked()
	e.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
	return snap
}

func (e *Engine) StartTicker() {
	e.tickerMu.Lock()
	defer e.tickerMu.Unlock()
	if e.ticker != nil {
		return
	}
	t := time.NewTicker(TickInterval)
	stop := make(chan struct{})
	e.ticker = t
	e.stopCh = stop
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				e.Tick()
			}
		}
	}()
}

func (e *Engine) StopTicker() {
	e.tickerMu.Lock()
	defer e.tickerMu.Unlock()
	if e.stopCh != nil {
		close(e.stopCh)
		e.stopCh = nil
	}
	if e.ticker != nil {
		e.ticker.Stop()
		e.ticker = nil
	}
}

func (e *Engine) Flush() {
	e.mu.Lock()
	if e.st != nil {
		e.persistLocked(true)
	}
	e.mu.Unlock()
	_ = e.store.Flush()
}

func (e *Engine) Snapshot() Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.snapshotLocked()
}

func (e *Engine) Prefs() Prefs {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.prefs
}

// History returns every focus record, oldest first. The slice is shared: don't change it.
func (e *Engine) History() []store.HistoryEntry {
	return e.store.History()
}

// DeleteHistoryEntries permanently removes history entries, recalculates today's stats, and returns removed items for undo.
func (e *Engine) DeleteHistoryEntries(entries []store.HistoryEntry) []store.HistoryEntry {
	if len(entries) == 0 {
		return nil
	}
	e.mu.Lock()
	removed := e.store.DeleteHistory(entries)
	if len(removed) == 0 {
		e.mu.Unlock()
		return nil
	}
	e.recomputeTodayStatsLocked()
	snap, bcb := e.prepareBroadcastLocked()
	e.mu.Unlock()

	if bcb != nil {
		bcb(snap)
	}
	return removed
}

// RestoreHistoryEntries puts previously deleted history entries back (for undo) and recalculates today's stats.
func (e *Engine) RestoreHistoryEntries(entries []store.HistoryEntry) {
	if len(entries) == 0 {
		return
	}
	e.mu.Lock()
	e.addHistoryLocked(entries...)
	e.recomputeTodayStatsLocked()
	snap, bcb := e.prepareBroadcastLocked()
	e.mu.Unlock()

	if bcb != nil {
		bcb(snap)
	}
}

// Recount counts today's focus time anew, after the records or the times entered by hand have changed.
// The round in progress goes on.
func (e *Engine) Recount() Snapshot {
	e.mu.Lock()
	e.recomputeTodayStatsLocked()
	snap, cb := e.prepareBroadcastLocked()
	e.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
	return snap
}

func (e *Engine) recomputeTodayStatsLocked() {
	e.countTodayLocked()
	if !e.st.running {
		e.st.round = e.stats.Rounds + 1
		e.persistLocked(true)
	}
}

func (e *Engine) countTodayLocked() {
	today := e.todayKey()
	var byHand store.TimelineOverrides
	e.store.GetJSON(store.KeyTimelineOverrides, &byHand)
	minutes, rounds := stats.FocusTime(e.store.HistoryBetween(today, today), &byHand, today)
	e.stats = store.TimerStats{Day: today, Rounds: rounds, Minutes: minutes}
	e.persistStatsLocked()
}

func (e *Engine) SetPrefs(patch PrefsPatch) Snapshot {
	e.mu.Lock()
	if patch.Sound != nil {
		e.prefs.Sound = *patch.Sound
	}
	if patch.Notify != nil {
		e.prefs.Notify = *patch.Notify
	}
	if patch.Tray != nil {
		e.prefs.Tray = *patch.Tray
	}
	if patch.CloseToTray != nil {
		e.prefs.CloseToTray = *patch.CloseToTray
	}
	if patch.HighContrast != nil {
		e.prefs.HighContrast = *patch.HighContrast
	}
	if patch.ShowSeconds != nil {
		e.prefs.ShowSeconds = *patch.ShowSeconds
	}
	if patch.Motion != nil && slices.Contains(store.MotionSet, *patch.Motion) {
		e.prefs.Motion = *patch.Motion
	}
	if patch.Theme != nil && slices.Contains(store.ThemeSet, *patch.Theme) {
		e.prefs.Theme = *patch.Theme
	}
	if patch.FocusSec != nil {
		e.prefs.Phases.Focus = store.ClampInt(*patch.FocusSec, 60, 180*60)
	}
	if patch.ShortSec != nil {
		e.prefs.Phases.Short = store.ClampInt(*patch.ShortSec, 60, 180*60)
	}
	if patch.LongSec != nil {
		e.prefs.Phases.Long = store.ClampInt(*patch.LongSec, 60, 180*60)
	}
	e.savePrefsLocked()
	durations := patch.FocusSec != nil || patch.ShortSec != nil || patch.LongSec != nil
	if durations && e.st != nil && !e.st.running && e.st.startedAt == "" && e.st.plan == nil {
		if d := e.phaseDurationLocked(e.st.phase); d > 0 {
			e.st.totalSec = d
			e.st.leftMs = int64(d) * 1000
			e.persistLocked(true)
		}
	}
	snap, cb := e.prepareBroadcastLocked()
	e.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
	return snap
}

// SetPlan changes the plan that has p's key. The clock follows when it stands at the start of that plan.
func (e *Engine) SetPlan(p PlanPreset) bool {
	p, ok := p.Normalize()
	if !ok {
		return false
	}
	e.mu.Lock()
	plans := slices.Clone(e.prefs.Plans)
	for i := range plans {
		if plans[i].Key == p.Key {
			plans[i] = p
		}
	}
	e.prefs.Plans = plans
	e.savePrefsLocked()
	if t := e.st; t.startedAt == "" && t.plan != nil && t.plan.Key == p.Key && t.plan.Index == 0 {
		e.loadPlanLocked(p)
	}
	snap, cb := e.prepareBroadcastLocked()
	e.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
	return true
}

// loadPlanLocked puts the clock at the start of a plan. The task stays.
func (e *Engine) loadPlanLocked(def PlanPreset) {
	bound := e.st.task
	steps := ExpandPlan(def)
	e.st = e.newTimerLocked(steps[0].Phase)
	e.st.totalSec = steps[0].Sec
	e.st.leftMs = int64(steps[0].Sec) * 1000
	e.st.plan = &store.PlanState{Key: def.Key, Name: def.Name, Steps: steps, Index: 0}
	e.st.task = bound
	e.persistLocked(true)
}

// ReloadFromStore re-reads everything after a clear, or an import that replaced it.
func (e *Engine) ReloadFromStore() Snapshot {
	e.Init()
	return e.Recount()
}

func (e *Engine) phaseDurationLocked(phase string) int {
	switch phase {
	case "short":
		return e.prefs.Phases.Short
	case "long":
		return e.prefs.Phases.Long
	default:
		return e.prefs.Phases.Focus
	}
}

func (e *Engine) loadPrefsLocked() {
	e.prefs = DefaultPrefs()
	if !e.store.Empty() {
		e.prefs.Theme = "light" // as it was before "system": who already uses the app keeps its look
	}
	var raw store.TimerPrefs
	if !e.store.GetJSON(store.KeyTimerPrefs, &raw) {
		e.savePrefsLocked() // at the next start there is data, and nothing should look different
		return
	}
	if raw.Sound != nil {
		e.prefs.Sound = *raw.Sound
	}
	if raw.Notify != nil {
		e.prefs.Notify = *raw.Notify
	}
	if raw.Tray != nil {
		e.prefs.Tray = *raw.Tray
	}
	if raw.CloseToTray != nil {
		e.prefs.CloseToTray = *raw.CloseToTray
	}
	if raw.HighContrast != nil {
		e.prefs.HighContrast = *raw.HighContrast
	}
	if raw.ShowSeconds != nil {
		e.prefs.ShowSeconds = *raw.ShowSeconds
	}
	if slices.Contains(store.MotionSet, raw.Motion) {
		e.prefs.Motion = raw.Motion
	}
	if slices.Contains(store.ThemeSet, raw.Theme) {
		e.prefs.Theme = raw.Theme
	}
	if raw.Phases != nil {
		if raw.Phases.Focus > 0 {
			e.prefs.Phases.Focus = store.ClampInt(raw.Phases.Focus, 60, 180*60)
		}
		if raw.Phases.Short > 0 {
			e.prefs.Phases.Short = store.ClampInt(raw.Phases.Short, 60, 180*60)
		}
		if raw.Phases.Long > 0 {
			e.prefs.Phases.Long = store.ClampInt(raw.Phases.Long, 60, 180*60)
		}
	}
	for i := range e.prefs.Plans {
		for _, d := range raw.Plans {
			if d.Key == e.prefs.Plans[i].Key {
				e.prefs.Plans[i] = d
			}
		}
	}
}

func (e *Engine) savePrefsLocked() {
	b := func(v bool) *bool { return &v }
	p := store.TimerPrefs{
		Sound:        b(e.prefs.Sound),
		Notify:       b(e.prefs.Notify),
		Motion:       e.prefs.Motion,
		Theme:        e.prefs.Theme,
		Tray:         b(e.prefs.Tray),
		CloseToTray:  b(e.prefs.CloseToTray),
		HighContrast: b(e.prefs.HighContrast),
		ShowSeconds:  b(e.prefs.ShowSeconds),
		Phases: &store.PhaseDurations{
			Focus: e.prefs.Phases.Focus,
			Short: e.prefs.Phases.Short,
			Long:  e.prefs.Phases.Long,
		},
	}
	for i, d := range e.prefs.Plans {
		if d != DefaultPlans[i] {
			p.Plans = append(p.Plans, d)
		}
	}
	if r := e.store.SetJSON(store.KeyTimerPrefs, p); !r.OK && e.log != nil {
		e.log.Warn("保存偏好失败", r.Error)
	}
}

func (e *Engine) rollDayIfNeededLocked(silent bool, evs *[]Event) bool {
	today := e.todayKey()
	if e.stats.Day == today {
		return false
	}
	prev := e.stats.Day
	e.countTodayLocked() // there is something already if the date was put right
	if !silent {
		if e.log != nil {
			e.log.Info(fmt.Sprintf("跨天，专注统计已重置（%s -> %s）", prev, today))
		}
		*evs = append(*evs, Event{Type: "day-rollover", Day: today, Prev: prev})
	}
	if e.st != nil {
		e.persistLocked(true)
	}
	return true
}

func (e *Engine) newTimerLocked(phase string) *runtimeState {
	if !slices.Contains(store.PhaseSet, phase) {
		phase = "focus"
	}
	totalSec := e.phaseDurationLocked(phase)
	return &runtimeState{
		phase:         phase,
		totalSec:      totalSec,
		leftMs:        int64(totalSec) * 1000,
		leftAtStartMs: int64(totalSec) * 1000,
		round:         e.stats.Rounds + 1,
	}
}

func (e *Engine) loadStateLocked() {
	var raw store.PersistedTimerState
	if !e.store.GetJSON(store.KeyTimerState, &raw) || !slices.Contains(store.PhaseSet, raw.Phase) {
		e.st = e.newTimerLocked("focus")
		return
	}
	t := e.newTimerLocked(raw.Phase)
	if raw.TotalSec > 0 {
		t.totalSec = store.ClampInt(raw.TotalSec, 1, 180*60)
	}
	t.pauseCount = max(0, raw.PauseCount)
	t.pausedMs = max(0, raw.PausedMs)
	if raw.StartedAt != nil {
		t.startedAt = *raw.StartedAt
	}
	if raw.Task != nil {
		cp := *raw.Task
		t.task = &cp
	}
	if raw.Plan != nil && len(raw.Plan.Steps) > 0 {
		steps := make([]store.PlanStep, len(raw.Plan.Steps))
		copy(steps, raw.Plan.Steps)
		t.plan = &store.PlanState{
			Key:   raw.Plan.Key,
			Name:  raw.Plan.Name,
			Steps: steps,
			Index: store.ClampInt(raw.Plan.Index, 0, len(steps)-1),
		}
	}
	t.abandoned = raw.Abandoned
	t.round = max(1, raw.Round)
	if !raw.Running && t.startedAt != "" && raw.PauseStartedAt > 0 {
		nowMs := e.nowMs()
		if raw.PauseStartedAt > nowMs {
			t.pauseStartedAt = nowMs
		} else {
			t.pauseStartedAt = raw.PauseStartedAt
		}
	}
	if raw.Running && raw.EndAt > 0 {
		remainMs := raw.EndAt - e.nowMs()
		if remainMs <= 0 {
			t.running = false
			t.leftMs = 0
			e.st = t
			if e.recordedLocked(t.startedAt) {
				// An imported backup made during a round that has long been finished here.
				e.nextTimerLocked("focus")
				e.persistLocked(true)
				return
			}
			var evs []Event
			var notes [][2]string
			e.completeLocked(time.UnixMilli(raw.EndAt), true, &evs, &notes)
			// Fire silent recovered event asynchronously via caller? Init doesn't suppress silent done event, fire directly
			for _, ev := range evs {
				if e.onEvent != nil {
					e.onEvent(ev)
				}
			}
			return
		}
		t.running = true
		t.endAtMs = raw.EndAt
		t.leftMs = min(remainMs, int64(t.totalSec)*1000)
		t.startMonoMs = e.monoMs()
		t.leftAtStartMs = t.leftMs
		if e.log != nil {
			e.log.Info(fmt.Sprintf("恢复运行中的计时：剩余 %ds", (t.leftMs+500)/1000))
		}
	} else {
		t.running = false
		t.leftMs = min(max(0, raw.LeftMs), int64(t.totalSec)*1000)
		if t.leftMs <= 0 {
			t.leftMs = int64(t.totalSec) * 1000
		}
	}
	e.st = t
}

// nextTimerLocked puts the clock at the start of phase. The task stays: it is what the user is at until
// they choose another one or have finished it.
func (e *Engine) nextTimerLocked(phase string) {
	bound := e.st.task
	e.st = e.newTimerLocked(phase)
	e.st.task = bound
}

// taskLocked returns the task the clock is on, by the title it has now. While no round is in progress,
// that takes a task that is still to be done today.
func (e *Engine) taskLocked() *store.TaskRef {
	if e.st.task == nil {
		return nil
	}
	ref := *e.st.task
	idle := e.st.startedAt == ""
	days := e.store.Tasks().Days
	for _, day := range []string{e.todayKey(), ref.Day} {
		if days[day] == nil || idle && day != e.todayKey() {
			continue
		}
		for _, t := range days[day].Tasks {
			if t.ID != ref.ID {
				continue
			}
			if idle {
				if t.Done {
					return nil
				}
				ref.Day = day
			}
			ref.Title = t.Title
			return &ref
		}
	}
	if idle {
		return nil
	}
	return &ref
}

// persistLocked saves the timer. Without force it does so only when the end of the running round has
// moved: that is all a restart needs to pick the round up again.
func (e *Engine) persistLocked(force bool) {
	t := e.st
	var endAt int64
	if t.running {
		endAt = t.endAtMs
	}
	if moved := endAt - e.savedEndAtMs; !force && max(moved, -moved) < endDriftLimit.Milliseconds() {
		return
	}
	e.savedEndAtMs = endAt
	var startedPtr *string
	if t.startedAt != "" {
		s := t.startedAt
		startedPtr = &s
	}
	ps := store.PersistedTimerState{
		Phase:          t.phase,
		TotalSec:       t.totalSec,
		LeftMs:         t.leftMs,
		Running:        t.running,
		EndAt:          endAt,
		StartedAt:      startedPtr,
		PauseCount:     t.pauseCount,
		PausedMs:       t.pausedMs,
		PauseStartedAt: t.pauseStartedAt,
		Round:          t.round,
		Abandoned:      t.abandoned,
		UpdatedAt:      e.now().UTC().Format(time.RFC3339Nano),
		Task:           t.task,
		Plan:           t.plan,
	}
	if r := e.store.SetJSON(store.KeyTimerState, ps); !r.OK && e.log != nil {
		e.log.Warn("保存计时状态失败", r.Error)
	}
	if t.running {
		e.store.SetJSON(store.KeyTimerRun, map[string]any{"totalSec": t.totalSec, "running": true, "endAt": t.endAtMs})
	} else {
		e.store.SetJSON(store.KeyTimerRun, map[string]any{"totalSec": t.totalSec, "running": false, "leftSec": (t.leftMs + 500) / 1000})
	}
}

func (e *Engine) persistStatsLocked() {
	st := store.TimerStats{
		Day:       e.stats.Day,
		Rounds:    e.stats.Rounds,
		Minutes:   e.stats.Minutes,
		UpdatedAt: e.now().UTC().Format(time.RFC3339Nano),
	}
	if r := e.store.SetJSON(store.KeyTimerStats, st); !r.OK && e.log != nil {
		e.log.Warn("保存统计失败", r.Error)
	}
}

func (e *Engine) addHistoryLocked(entries ...store.HistoryEntry) {
	if r := e.store.AddHistory(entries...); !r.OK && e.log != nil {
		e.log.Warn("保存专注历史失败", r.Error)
	}
}

// recordedLocked reports whether the round begun at startedAt is already in the history.
func (e *Engine) recordedLocked(startedAt string) bool {
	return startedAt != "" && slices.ContainsFunc(e.store.History(), func(h store.HistoryEntry) bool {
		return h.StartedAt == startedAt
	})
}

func (e *Engine) currentLeftMsLocked() int64 {
	t := e.st
	if !t.running {
		return max(0, t.leftMs)
	}
	left := t.leftAtStartMs - (e.monoMs() - t.startMonoMs)
	if left < -60_000 {
		left = t.endAtMs - e.nowMs()
	}
	return min(max(0, left), int64(t.totalSec)*1000)
}

func (e *Engine) smStateLocked() string {
	if e.st == nil {
		return "none"
	}
	if e.st.running {
		return "running"
	}
	if e.st.startedAt != "" {
		return "paused"
	}
	return "idle"
}

func (e *Engine) snapshotLocked() Snapshot {
	t := e.st
	leftMs := e.currentLeftMsLocked()
	leftSec := int((leftMs + 999) / 1000)
	var progress float64
	if t.totalSec > 0 {
		progress = 1.0 - float64(leftMs)/float64(int64(t.totalSec)*1000)
		if progress < 0 {
			progress = 0
		} else if progress > 1 {
			progress = 1
		}
	}
	var rej *Rejection
	if e.lastRejection != nil {
		cp := *e.lastRejection
		rej = &cp
	}
	task := e.taskLocked()
	var planView *PlanView
	if t.plan != nil {
		rounds := 0
		for _, s := range t.plan.Steps {
			if s.Phase == "focus" {
				rounds++
			}
		}
		planView = &PlanView{
			Name:   t.plan.Name,
			Key:    t.plan.Key,
			Index:  t.plan.Index,
			Total:  len(t.plan.Steps),
			Rounds: rounds,
		}
	}
	return Snapshot{
		Revision:      e.revision,
		ServerNow:     e.nowMs(),
		ClockJumpAt:   e.clockJumpAt,
		SMState:       e.smStateLocked(),
		LastRejection: rej,
		Phases:        e.prefs.Phases,
		Prefs:         e.prefs,
		Stats:         e.stats,
		Timer: TimerView{
			Phase:      t.phase,
			PhaseLabel: PhaseLabel(t.phase),
			TotalSec:   t.totalSec,
			LeftSec:    leftSec,
			LeftMs:     leftMs,
			Running:    t.running,
			StartedAt:  t.startedAt,
			PauseCount: t.pauseCount,
			PausedMs:   t.pausedMs,
			Paused:     !t.running && t.startedAt != "",
			Idle:       !t.running && t.startedAt == "",
			Round:      t.round,
			Abandoned:  t.abandoned,
			Task:       task,
			AwaitPlan:  t.awaitPlan && task != nil,
			Plan:       planView,
			Progress:   progress,
		},
	}
}

func (e *Engine) prepareBroadcastLocked() (Snapshot, func(Snapshot)) {
	e.revision++
	return e.snapshotLocked(), e.onBroadcast
}

func (e *Engine) rejectLocked(cmd, reason string) bool {
	if len(cmd) > 32 {
		cmd = cmd[:32]
	}
	if len(reason) > 120 {
		reason = reason[:120]
	}
	e.lastRejection = &Rejection{
		Command: cmd,
		Reason:  reason,
		At:      e.now().UTC().Format(time.RFC3339Nano),
		From:    e.smStateLocked(),
	}
	if e.log != nil {
		e.log.Warn(fmt.Sprintf("拒绝非法状态转换 %s @ %s：%s", cmd, e.lastRejection.From, reason))
	}
	return false
}

var transitions = map[string][]string{
	"start":       {"idle", "paused"},
	"pause":       {"running"},
	"toggle":      {"idle", "running", "paused"},
	"reset":       {"idle", "running", "paused"},
	"setPhase":    {"idle", "running", "paused"},
	"setDuration": {"idle", "running", "paused"},
	"applyPlan":   {"idle", "running", "paused"},
	"abandon":     {"running", "paused"},
	"finish":      {"running", "paused"},
	"finishPlan":  {"running", "paused"},
	"skipBreak":   {"idle", "running", "paused"},
	"extendBreak": {"running", "paused"},
	"refresh":     {"idle", "running", "paused"},
}

func (e *Engine) canRunLocked(cmd string) bool {
	allow, ok := transitions[cmd]
	if !ok {
		return e.rejectLocked(cmd, "未知命令")
	}
	cur := e.smStateLocked()
	if !slices.Contains(allow, cur) {
		return e.rejectLocked(cmd, fmt.Sprintf("当前状态=%s", cur))
	}
	return true
}

func (e *Engine) setRunningLocked(on bool) {
	t := e.st
	if on == t.running {
		return
	}
	if on {
		t.awaitPlan = false
		if t.startedAt == "" {
			t.task = e.taskLocked()
			t.startedAt = e.now().UTC().Format(time.RFC3339Nano)
		}
		if t.leftMs <= 0 {
			t.leftMs = int64(t.totalSec) * 1000
		}
		t.startMonoMs = e.monoMs()
		t.leftAtStartMs = t.leftMs
		t.endAtMs = e.nowMs() + t.leftMs
		t.running = true
		if t.pauseStartedAt > 0 {
			e.st.pausedMs += max(0, e.nowMs()-t.pauseStartedAt)
			t.pauseStartedAt = 0
		}
	} else {
		t.leftMs = e.currentLeftMsLocked()
		t.running = false
		t.endAtMs = 0
		if t.startedAt != "" {
			t.pauseCount++
			t.pauseStartedAt = e.nowMs()
		}
	}
	e.persistLocked(true)
}

// finishLocked ends the round of focus in progress before its time is up. It becomes one of as many minutes
// as it went on for, and its plan goes on, unless whole is set: then that ends as well.
func (e *Engine) finishLocked(whole, quiet bool, evs *[]Event) {
	t := e.st
	t.totalSec = int((t.workedMs(e) + 500) / 1000)
	if t.pauseStartedAt > 0 {
		t.pausedMs += max(0, e.nowMs()-t.pauseStartedAt)
		t.pauseStartedAt = 0
	}
	if whole {
		t.plan = nil
	}
	n := len(*evs)
	var told [][2]string // by the user, who needs no notification of it
	e.completeLocked(e.now(), false, evs, &told)
	for i := n; i < len(*evs); i++ {
		ev := &(*evs)[i]
		ev.Early = true
		ev.Silent = quiet || ev.Type == "plan-advance"
	}
}

// workedMs is how long the round in progress has gone on, without the pauses.
func (t *runtimeState) workedMs(e *Engine) int64 {
	return int64(t.totalSec)*1000 - e.currentLeftMsLocked()
}

// MinRound is how long a round has to go on to be kept in the records: one that is given up earlier was
// begun by mistake.
const MinRound = time.Minute

// completeLocked ends the round, which was over at finishedAt. That can be well before now: when the
// computer slept or the app was closed, the round still belongs to the day and time it ended.
func (e *Engine) completeLocked(finishedAt time.Time, silent bool, evs *[]Event, notes *[][2]string) {
	if e.finishing {
		e.rejectLocked("complete", "重入被拦截")
		return
	}
	e.finishing = true
	defer func() { e.finishing = false }()

	t := e.st
	t.running = false
	t.endAtMs = 0

	plannedSec := t.totalSec
	actualMs := int64(plannedSec) * 1000 // the countdown stands still during a pause
	phase := t.phase
	activeTask := e.taskLocked()
	day := dateutil.TodayKey(finishedAt)
	credited := 0
	if phase == "focus" {
		e.rollDayIfNeededLocked(true, evs)
		credited = (plannedSec + 30) / 60
		if day == e.stats.Day {
			e.stats.Rounds++
			e.stats.Minutes += credited
			e.persistStatsLocked()
		}
	}

	var taskID, taskDay, taskTitle string
	if activeTask != nil {
		taskID = activeTask.ID
		taskDay = activeTask.Day
		taskTitle = activeTask.Title
	}
	plannedMin := (plannedSec + 30) / 60
	actualMin := max(1, int((actualMs+30_000)/60_000))
	finishedISO := finishedAt.UTC().Format(time.RFC3339Nano)

	payload := Event{
		Type:           "done",
		Phase:          phase,
		Silent:         silent,
		Minutes:        credited,
		PlannedMinutes: plannedMin,
		ActualMinutes:  actualMin,
		ActualMs:       actualMs,
		Round:          e.stats.Rounds,
		Rounds:         e.stats.Rounds,
		MinutesToday:   e.stats.Minutes,
		PauseCount:     t.pauseCount,
		PausedMs:       t.pausedMs,
		StartedAt:      t.startedAt,
		FinishedAt:     finishedISO,
		Day:            day,
		TaskID:         taskID,
		TaskDay:        taskDay,
		TaskTitle:      taskTitle,
	}

	result := "done"
	if silent {
		result = "recovered"
	}
	e.addHistoryLocked(store.HistoryEntry{
		Day:            payload.Day,
		Phase:          phase,
		StartedAt:      payload.StartedAt,
		FinishedAt:     finishedISO,
		PlannedMinutes: plannedMin,
		ActualMinutes:  actualMin,
		PauseCount:     payload.PauseCount,
		PausedMinutes:  int((payload.PausedMs + 30_000) / 60_000),
		Result:         result,
		TaskID:         taskID,
		TaskDay:        min(taskDay, day),
		TaskTitle:      taskTitle,
	})

	plan := t.plan
	if plan != nil && plan.Index+1 < len(plan.Steps) {
		waits := silent || e.now().Sub(finishedAt) > planPatience
		ev := e.nextStepLocked(!waits)
		if silent {
			*evs = append(*evs, payload)
			return
		}
		*evs = append(*evs, ev)
		if e.prefs.Notify {
			title := "☕ 休息一下"
			kindText := "休息"
			if ev.Phase == "focus" {
				title = "🔔 该专注了"
				kindText = "专注"
			}
			body := fmt.Sprintf("%s · %d/%d · %s %d 分钟", plan.Name, ev.Index+1, ev.Total, kindText, ev.Minutes)
			if waits {
				title = "⏸ 计划在等你"
				body += "，准备好了再开始"
			}
			*notes = append(*notes, [2]string{title, body})
		}
		if e.log != nil {
			e.log.Info(fmt.Sprintf("计划推进 %s %d/%d %s，等待=%v", plan.Name, ev.Index+1, ev.Total, ev.Phase, waits))
		}
		return
	}

	e.nextTimerLocked("focus") // a break is followed by a round as well
	e.persistLocked(true)
	if plan != nil {
		payload.PlanDone = plan.Name
	}
	*evs = append(*evs, payload)
	if !silent && e.prefs.Notify {
		var title, body string
		switch {
		case plan != nil:
			title = "🎉 计划完成"
			body = fmt.Sprintf("%s全部做完了 · 今日已专注 %d 分钟", plan.Name, e.stats.Minutes)
		case phase == "focus":
			title = "🎉 专注完成"
			body = fmt.Sprintf("本轮 %d 分钟 · 今日第 %d 轮 · 累计 %d 分钟", plannedMin, e.stats.Rounds, e.stats.Minutes)
			if day != e.stats.Day {
				body = fmt.Sprintf("本轮 %d 分钟 · 计入%s", plannedMin, dateutil.DayLabel(day, e.now().Year()))
			}
		default:
			title = "☕ 休息结束"
			body = fmt.Sprintf("该回到专注了 · 今日已专注 %d 分钟", e.stats.Minutes)
		}
		*notes = append(*notes, [2]string{title, body})
	}
	if e.log != nil {
		e.log.Info(fmt.Sprintf("阶段完成 %s 计划 %dmin 实际 %dmin 暂停 %d次", phase, plannedMin, actualMin, payload.PauseCount))
	}
}

func (e *Engine) abandonLocked(evs *[]Event) {
	if e.abandoning {
		e.rejectLocked("abandon", "重入被拦截")
		return
	}
	e.abandoning = true
	defer func() { e.abandoning = false }()

	t := e.st
	phase := t.phase
	activeTask := e.taskLocked()
	plannedMin := (t.totalSec + 30) / 60
	actualMs := t.workedMs(e)
	if t.pauseStartedAt > 0 {
		t.pausedMs += max(0, e.nowMs()-t.pauseStartedAt)
		t.pauseStartedAt = 0
	}
	abandonedISO := e.now().UTC().Format(time.RFC3339Nano)
	var taskID, taskDay, taskTitle string
	if activeTask != nil {
		taskID = activeTask.ID
		taskDay = activeTask.Day
		taskTitle = activeTask.Title
	}
	payload := Event{
		Type:           "abandoned",
		Phase:          phase,
		PlannedMinutes: plannedMin,
		ActualMinutes:  max(0, int((actualMs+30_000)/60_000)),
		PauseCount:     t.pauseCount,
		PausedMs:       t.pausedMs,
		StartedAt:      t.startedAt,
		AbandonedAt:    abandonedISO,
		TaskID:         taskID,
		TaskTitle:      taskTitle,
	}
	if e.log != nil {
		e.log.Info(fmt.Sprintf("放弃本轮 %s %dmin", phase, plannedMin))
	}
	e.nextTimerLocked("focus")
	e.persistLocked(true)
	if actualMs >= MinRound.Milliseconds() {
		e.addHistoryLocked(store.HistoryEntry{
			Day:            e.todayKey(),
			Phase:          phase,
			StartedAt:      payload.StartedAt,
			FinishedAt:     abandonedISO,
			PlannedMinutes: plannedMin,
			ActualMinutes:  payload.ActualMinutes,
			PauseCount:     payload.PauseCount,
			PausedMinutes:  int((payload.PausedMs + 30_000) / 60_000),
			Result:         "abandoned",
			TaskID:         taskID,
			TaskDay:        min(taskDay, e.todayKey()),
			TaskTitle:      taskTitle,
		})
	}
	*evs = append(*evs, payload)
}

// nextStepLocked goes on to the next step of the plan, which begins at once if start is set, and returns
// the event that tells of it.
func (e *Engine) nextStepLocked(start bool) Event {
	t := e.st
	next := t.plan.Index + 1
	step := t.plan.Steps[next]
	nt := e.newTimerLocked(step.Phase)
	nt.totalSec = step.Sec
	nt.leftMs = int64(step.Sec) * 1000
	nt.plan = &store.PlanState{
		Key:   t.plan.Key,
		Name:  t.plan.Name,
		Steps: slices.Clone(t.plan.Steps),
		Index: next,
	}
	nt.task = t.task
	if start {
		nt.startedAt = e.now().UTC().Format(time.RFC3339Nano)
		nt.startMonoMs = e.monoMs()
		nt.leftAtStartMs = nt.leftMs
		nt.endAtMs = e.nowMs() + nt.leftMs
		nt.running = true
	}
	e.st = nt
	e.persistLocked(true)
	return Event{
		Type:      "plan-advance",
		Name:      nt.plan.Name,
		Index:     next,
		Total:     len(nt.plan.Steps),
		Phase:     step.Phase,
		PrevPhase: t.phase,
		Minutes:   (step.Sec + 30) / 60,
		Waiting:   !start,
	}
}

// skipBreakLocked ends the break early, or leaves out one that is waiting to begin. A plan goes on with
// its next step; otherwise the clock is ready for a round of focus.
func (e *Engine) skipBreakLocked() Event {
	t := e.st
	if t.startedAt != "" {
		now := e.now()
		rested := int64(t.totalSec)*1000 - e.currentLeftMsLocked()
		paused := t.pausedMs
		if t.pauseStartedAt > 0 {
			paused += max(0, e.nowMs()-t.pauseStartedAt)
		}
		h := store.HistoryEntry{
			Day:            dateutil.TodayKey(now),
			Phase:          t.phase,
			StartedAt:      t.startedAt,
			FinishedAt:     now.UTC().Format(time.RFC3339Nano),
			PlannedMinutes: (t.totalSec + 30) / 60,
			ActualMinutes:  int((rested + 30_000) / 60_000),
			PauseCount:     t.pauseCount,
			PausedMinutes:  int((paused + 30_000) / 60_000),
			Result:         "done",
		}
		if task := e.taskLocked(); task != nil {
			h.TaskID, h.TaskDay, h.TaskTitle = task.ID, min(task.Day, h.Day), task.Title
		}
		e.addHistoryLocked(h)
		if e.log != nil {
			e.log.Info(fmt.Sprintf("跳过休息 %s，已休息 %dmin", t.phase, h.ActualMinutes))
		}
	}
	if t.plan != nil && t.plan.Index+1 < len(t.plan.Steps) {
		ev := e.nextStepLocked(true)
		ev.Silent = true // it was asked for
		return ev
	}
	e.nextTimerLocked("focus")
	e.persistLocked(true)
	return Event{Type: "break-skipped", PrevPhase: t.phase}
}

// extendBreakLocked adds time to the break in progress.
func (e *Engine) extendBreakLocked(sec int) {
	t := e.st
	sec = max(0, min(sec, store.MaxPhaseMin*60-t.totalSec))
	more := int64(sec) * 1000
	t.totalSec += sec
	t.leftMs += more
	if t.running {
		t.leftAtStartMs += more
		t.endAtMs += more
	}
	e.persistLocked(true)
}

type CmdPayload struct {
	Phase string
	Sec   int
	Plan  string
	Quiet bool // with finish: something else begins at once, so nobody has to be told
}

func (e *Engine) Command(cmd string, p ...CmdPayload) Snapshot {
	var pl CmdPayload
	if len(p) > 0 {
		pl = p[0]
	}

	e.mu.Lock()
	var evs []Event
	var notes [][2]string
	needBroadcast := false

	// A round that has just run out, though no tick has come since, is over and not to be paused or lost.
	if e.st.running && e.currentLeftMsLocked() <= 0 {
		needBroadcast, _, _ = e.tickLocked(&evs, &notes)
		if cmd == "pause" || cmd == "toggle" {
			cmd = "refresh"
		}
	}

	switch cmd {
	case "start":
		if e.canRunLocked("start") {
			e.setRunningLocked(true)
			needBroadcast = true
		}
	case "pause":
		if e.canRunLocked("pause") {
			e.setRunningLocked(false)
			needBroadcast = true
		}
	case "toggle":
		if e.canRunLocked("toggle") {
			e.setRunningLocked(!e.st.running)
			needBroadcast = true
		}
	case "reset":
		if e.canRunLocked("reset") {
			phase := "focus"
			switch {
			case e.st.startedAt != "":
				e.abandonLocked(&evs)
			case e.st.plan == nil:
				phase = e.st.phase
			}
			e.nextTimerLocked(phase)
			e.persistLocked(true)
			needBroadcast = true
		}
	case "setPhase":
		if e.canRunLocked("setPhase") {
			if !slices.Contains(store.PhaseSet, pl.Phase) {
				e.rejectLocked("setPhase", "未知阶段 "+pl.Phase)
			} else if e.st.phase != pl.Phase || e.st.startedAt != "" {
				if e.st.startedAt != "" {
					e.abandonLocked(&evs)
				}
				e.nextTimerLocked(pl.Phase)
				e.persistLocked(true)
				needBroadcast = true
				evs = append(evs, Event{Type: "phase-changed", Phase: pl.Phase, TotalSec: e.st.totalSec})
			}
		}
	case "setDuration":
		if e.canRunLocked("setDuration") {
			if pl.Sec < 60 || pl.Sec > 180*60 {
				e.rejectLocked("setDuration", "sec 超出 60..10800 范围")
			} else {
				e.prefs.Phases.Focus = pl.Sec
				e.savePrefsLocked()
				if e.st.startedAt != "" {
					e.abandonLocked(&evs)
				}
				e.nextTimerLocked("focus")
				e.persistLocked(true)
				needBroadcast = true
			}
		}
	case "applyPlan":
		if e.canRunLocked("applyPlan") {
			i := slices.IndexFunc(e.prefs.Plans, func(d PlanPreset) bool { return d.Key == pl.Plan })
			if i < 0 {
				e.rejectLocked("applyPlan", "未知计划 "+pl.Plan)
			} else {
				def := e.prefs.Plans[i]
				if e.st.startedAt != "" {
					e.abandonLocked(&evs)
				}
				e.loadPlanLocked(def)
				needBroadcast = true
				evs = append(evs, Event{Type: "plan-set", Key: def.Key, Name: def.Name, Steps: len(e.st.plan.Steps)})
			}
		}
	case "abandon":
		if e.canRunLocked("abandon") {
			e.abandonLocked(&evs)
			needBroadcast = true
		}
	case "finish", "finishPlan":
		if e.canRunLocked(cmd) {
			switch {
			case e.st.phase != "focus":
				e.rejectLocked(cmd, "当前不在专注")
			case e.st.workedMs(e) < MinRound.Milliseconds():
				e.rejectLocked(cmd, "不到 1 分钟")
			default:
				e.finishLocked(cmd == "finishPlan", pl.Quiet, &evs)
				needBroadcast = true
			}
		}
	case "skipBreak", "extendBreak":
		if e.canRunLocked(cmd) {
			switch {
			case e.st.phase == "focus" || e.st.startedAt == "" && e.st.plan == nil:
				e.rejectLocked(cmd, "当前不在休息")
			case cmd == "skipBreak":
				evs = append(evs, e.skipBreakLocked())
				needBroadcast = true
			default:
				e.extendBreakLocked(pl.Sec)
				needBroadcast = true
			}
		}
	case "refresh":
		if e.canRunLocked("refresh") {
			ticked, _, _ := e.tickLocked(&evs, &notes)
			needBroadcast = needBroadcast || ticked
		}
	case "unbindTask":
		e.st.task = nil
		e.st.awaitPlan = false
		e.persistLocked(true)
		needBroadcast = true
	default:
		e.rejectLocked(cmd, "未知计时命令")
	}

	var snap Snapshot
	var bcb func(Snapshot)
	if needBroadcast {
		snap, bcb = e.prepareBroadcastLocked()
	} else {
		snap = e.snapshotLocked()
	}
	evCb := e.onEvent
	ntCb := e.notify
	e.mu.Unlock()

	if needBroadcast && bcb != nil {
		bcb(snap)
	}
	for _, ev := range evs {
		if evCb != nil {
			evCb(ev)
		}
	}
	for _, n := range notes {
		if ntCb != nil {
			ntCb(n[0], n[1])
		}
	}
	return snap
}

func (e *Engine) Tick() {
	e.mu.Lock()
	var evs []Event
	var notes [][2]string
	changed, snap, bcb := e.tickLocked(&evs, &notes)
	evCb := e.onEvent
	ntCb := e.notify
	e.mu.Unlock()

	if changed && bcb != nil {
		bcb(snap)
	}
	for _, ev := range evs {
		if evCb != nil {
			evCb(ev)
		}
	}
	for _, n := range notes {
		if ntCb != nil {
			ntCb(n[0], n[1])
		}
	}
}

func (e *Engine) tickLocked(evs *[]Event, notes *[][2]string) (bool, Snapshot, func(Snapshot)) {
	t := e.st
	wall := e.nowMs()
	m := e.monoMs()
	drift := (wall - e.lastWallMs) - (m - e.lastMonoMs)
	jumped := false
	if drift > ClockJumpLimit.Milliseconds() || drift < -ClockJumpLimit.Milliseconds() {
		e.clockJumpAt = wall
		jumped = true
		if e.log != nil {
			e.log.Warn(fmt.Sprintf("检测到系统时间跳变 %dms", drift))
		}
		if t.running {
			t.leftMs = e.currentLeftMsLocked()
			t.startMonoMs = m
			t.leftAtStartMs = t.leftMs
			t.endAtMs = wall + t.leftMs
		}
	}
	e.lastWallMs = wall
	e.lastMonoMs = m

	rolled := e.rollDayIfNeededLocked(false, evs)
	if !t.running {
		if jumped || rolled {
			snap, cb := e.prepareBroadcastLocked()
			return true, snap, cb
		}
		return false, Snapshot{}, nil
	}

	prevSec := int((t.leftMs + 999) / 1000)
	left := e.currentLeftMsLocked()
	end := min(wall, t.endAtMs)
	t.leftMs = left
	t.endAtMs = wall + left
	nowSec := int((left + 999) / 1000)
	if left <= 0 {
		e.completeLocked(time.UnixMilli(end), false, evs, notes)
		snap, cb := e.prepareBroadcastLocked()
		return true, snap, cb
	}
	if nowSec != prevSec || jumped || rolled {
		e.persistLocked(false)
		snap, cb := e.prepareBroadcastLocked()
		return true, snap, cb
	}
	return false, Snapshot{}, nil
}

// StartTask puts the clock on a task of today that is still to be done, and starts a round of focus. One
// in progress without a task gets this one, and a break is over then. A round for another task is the
// user's to give up first: Code is "timer-busy". With noStart the round waits for a plan to be chosen.
func (e *Engine) StartTask(id, day string, noStart bool) StartTaskResult {
	today := e.todayKey()
	if id == "" || len(id) > 128 || day != today {
		return StartTaskResult{Error: "请选择今天的有效任务。"}
	}
	var target *store.Task
	if bucket := e.store.Tasks().Days[day]; bucket != nil {
		for i := range bucket.Tasks {
			if bucket.Tasks[i].ID == id {
				target = &bucket.Tasks[i]
				break
			}
		}
	}
	if target == nil || target.Done {
		return StartTaskResult{Error: "任务不存在或已完成，请刷新任务列表。"}
	}

	e.mu.Lock()
	var evs []Event
	if e.st.phase != "focus" {
		if e.st.startedAt != "" || e.st.plan != nil {
			evs = append(evs, e.skipBreakLocked())
		} else {
			e.nextTimerLocked("focus")
		}
	} else if t := e.st.task; e.st.startedAt != "" && t != nil && t.ID != id {
		snap := e.snapshotLocked()
		e.mu.Unlock()
		return StartTaskResult{Code: "timer-busy", Error: "这一轮还没有结束", Snapshot: snap}
	}
	e.st.task = &store.TaskRef{ID: target.ID, Day: day, Title: target.Title}
	switch {
	case !noStart && !e.st.running:
		e.setRunningLocked(true)
	case noStart && e.st.startedAt == "":
		e.st.awaitPlan = true
		evs = append(evs, Event{Type: "await-plan", TaskID: target.ID, TaskTitle: target.Title})
		fallthrough
	default:
		e.persistLocked(true)
	}
	snap, cb := e.prepareBroadcastLocked()
	evCb := e.onEvent
	e.mu.Unlock()

	if cb != nil {
		cb(snap)
	}
	for _, ev := range evs {
		if evCb != nil {
			evCb(ev)
		}
	}
	return StartTaskResult{OK: true, Snapshot: snap}
}

// MoveTask tells the engine that task id is now listed under day, so the round bound to it follows. One
// that has not begun lets go of a task that is no longer for today.
func (e *Engine) MoveTask(id, day string) {
	e.mu.Lock()
	if e.st == nil || e.st.task == nil || e.st.task.ID != id || e.st.task.Day == day {
		e.mu.Unlock()
		return
	}
	if e.st.startedAt == "" && day != e.todayKey() {
		e.st.task, e.st.awaitPlan = nil, false
	} else {
		e.st.task = &store.TaskRef{ID: id, Day: day, Title: e.st.task.Title}
	}
	e.persistLocked(true)
	snap, cb := e.prepareBroadcastLocked()
	e.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
}

func (e *Engine) ClearAwaitPlan() {
	e.mu.Lock()
	if e.st != nil && e.st.awaitPlan {
		e.st.awaitPlan = false
		snap, cb := e.prepareBroadcastLocked()
		e.mu.Unlock()
		if cb != nil {
			cb(snap)
		}
		return
	}
	e.mu.Unlock()
}

func (e *Engine) ResumeAfterWake() {
	e.StartTicker()
	e.Tick()
}

func (e *Engine) PauseBeforeSleep() {
	e.StopTicker()
}

// MarshalSnapshot is useful for diagnostics or serialization checks.
func (s Snapshot) JSON() string {
	b, _ := json.Marshal(s)
	return string(b)
}
