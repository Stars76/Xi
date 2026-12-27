package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Stars76/Xi/internal/dateutil"
)

const (
	SchemaVersion  = 2
	KeyPrefix      = "sisy-"
	MaxKeyLen      = 128
	MaxValueBytes  = 5 * 1024 * 1024
	MaxBundleBytes = 128 * 1024 * 1024
	HistoryMax     = 300 // records kept in KeyTimerHistory; older ones are archived by month (history.go)
	MaxTemplateLen = 32 * 1024
	MaxTitleLen    = 500  // characters of a task's title kept with a round
	MaxNoteLen     = 5000 // characters of a task's note
)

const (
	KeyStateV2           = "sisy-focus-state-v2"
	KeyStateV1           = "sisy-focus-state"
	KeyDaily             = "sisy-daily-config"
	KeyTimerState        = "sisy-timer-state"
	KeyTimerRun          = "sisy-timer-run"
	KeyTimerStats        = "sisy-timer-stats"
	KeyTimerPrefs        = "sisy-timer-prefs"
	KeyTimerHistory      = "sisy-timer-history"
	KeyTodoView          = "sisy-todo-view"
	KeyTimelineOverrides = "sisy-timeline-overrides"
	KeyExportTemplate    = "sisy-export-template"
	KeySeaScene          = "sisy-sea-scene"
	KeyApp               = "sisy-app"
)

var (
	keyRe      = regexp.MustCompile(`^sisy-[A-Za-z0-9][A-Za-z0-9._-]*$`)
	PhaseSet   = []string{"focus", "short", "long"}
	ThemeSet   = []string{"light", "dark", "system"}
	MotionSet  = []string{"full", "calm", "off"}
	WeatherSet = []string{"clear", "rain", "snow", "storm", "fog", "live"}
	PlanKeys   = []string{"classic", "deep", "sprint", "marathon"}
	ResultSet  = []string{"done", "abandoned", "recovered"}
	KnownKeys  = []string{KeyStateV2, KeyStateV1, KeyDaily, KeyTimerState, KeyTimerRun, KeyTimerStats, KeyTimerPrefs, KeyTimerHistory, KeyTodoView, KeyTimelineOverrides, KeyExportTemplate, KeySeaScene, KeyApp}
	ClearScope = map[string][]string{
		"tasks":      {KeyStateV2, KeyStateV1, KeyTimelineOverrides},
		"daily":      {KeyDaily},
		"stats":      {KeyTimerStats},
		"history":    {KeyTimerHistory},
		"prefs":      {KeyTimerPrefs, KeyTodoView, KeyExportTemplate, KeySeaScene, KeyApp},
		"timerState": {KeyTimerState, KeyTimerRun},
	}
)

// Envelope represents the on-disk sisy-store.json root object.
type Envelope struct {
	Schema    int                        `json:"schema"`
	UpdatedAt string                     `json:"updatedAt"`
	Data      map[string]json.RawMessage `json:"data"`
}

// ExportBundle represents exported backup files.
type ExportBundle struct {
	App        string                     `json:"app"`
	Schema     int                        `json:"schema"`
	ExportedAt string                     `json:"exportedAt"`
	Backend    string                     `json:"backend"`
	Data       map[string]json.RawMessage `json:"data"`
}

// Subtask matches JS schema for a task step.
type Subtask struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Minutes int    `json:"minutes"`
	Done    bool   `json:"done"`
}

// Task matches JS schema for a daily todo item.
type Task struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Done       bool      `json:"done"`
	Subtasks   []Subtask `json:"subtasks"`
	DailyID    string    `json:"dailyId,omitempty"`
	CreatedAt  string    `json:"createdAt,omitempty"`
	Alarm      string    `json:"alarm,omitempty"`
	RolledFrom string    `json:"rolledFrom,omitempty"`
	Note       string    `json:"note,omitempty"`
	Snooze     string    `json:"snooze,omitempty"` // when to remind once more, as dateutil.MinuteLayout has it
}

// DayBucket holds one day's tasks and dismissed daily template IDs.
type DayBucket struct {
	Tasks          []Task          `json:"tasks"`
	DismissedDaily map[string]bool `json:"dismissedDaily"`
}

// FocusState corresponds to sisy-focus-state-v2.
type FocusState struct {
	ViewDay string                `json:"viewDay"`
	Days    map[string]*DayBucket `json:"days"`
}

// DailyTemplate is an entry in sisy-daily-config: a task that comes back, see repeat.go.
type DailyTemplate struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	dateutil.Repeat
	Alarm string `json:"alarm,omitempty"` // HH:MM, which each of its tasks comes with
}

// DailyConfig corresponds to sisy-daily-config.
type DailyConfig struct {
	Tasks []DailyTemplate `json:"tasks"`
}

// TaskRef is a bound task snapshot inside timer state.
type TaskRef struct {
	ID    string `json:"id"`
	Day   string `json:"day"`
	Title string `json:"title"`
}

// PlanStep represents a single segment inside a multi-round pomodoro plan.
type PlanStep struct {
	Phase string `json:"phase"`
	Sec   int    `json:"sec"`
}

// PlanDef describes a multi-round plan: rounds of focus with short breaks between them and a long one
// at the end. The times are in minutes.
type PlanDef struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Rounds int    `json:"rounds"`
	Focus  int    `json:"focus"`
	Short  int    `json:"short"`
	Long   int    `json:"long"` // 0 for none
}

// Limits of a plan. checkPlan drops a plan with a longer name, or more steps, from the saved timer.
const (
	MaxPlanName   = 12 // characters
	MaxPlanRounds = 12
	MaxPhaseMin   = 180
)

// Normalize brings d within the limits. It reports false when there is nothing to bring there.
func (d PlanDef) Normalize() (PlanDef, bool) {
	d.Name = strings.TrimSpace(d.Name)
	if r := []rune(d.Name); len(r) > MaxPlanName {
		d.Name = strings.TrimSpace(string(r[:MaxPlanName]))
	}
	d.Rounds = ClampInt(d.Rounds, 1, MaxPlanRounds)
	d.Focus = ClampInt(d.Focus, 1, MaxPhaseMin)
	d.Short = ClampInt(d.Short, 1, MaxPhaseMin)
	d.Long = ClampInt(d.Long, 0, MaxPhaseMin)
	return d, d.Name != "" && slices.Contains(PlanKeys, d.Key)
}

// PlanState holds an expanded pomodoro plan queue.
type PlanState struct {
	Key   string     `json:"key"`
	Name  string     `json:"name"`
	Steps []PlanStep `json:"steps"`
	Index int        `json:"index"`
}

// PersistedTimerState corresponds to sisy-timer-state.
type PersistedTimerState struct {
	Phase          string     `json:"phase"`
	TotalSec       int        `json:"totalSec"`
	LeftMs         int64      `json:"leftMs"`
	Running        bool       `json:"running"`
	EndAt          int64      `json:"endAt"`
	StartedAt      *string    `json:"startedAt"`
	PauseCount     int        `json:"pauseCount"`
	PausedMs       int64      `json:"pausedMs"`
	PauseStartedAt int64      `json:"pauseStartedAt"`
	Round          int        `json:"round"`
	Abandoned      bool       `json:"abandoned"`
	UpdatedAt      string     `json:"updatedAt,omitempty"`
	Task           *TaskRef   `json:"task"`
	Plan           *PlanState `json:"plan"`
	AwaitPlan      bool       `json:"awaitPlan,omitempty"`
}

// TimerStats corresponds to sisy-timer-stats.
type TimerStats struct {
	Day       string `json:"day"`
	Rounds    int    `json:"rounds"`
	Minutes   int    `json:"minutes"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// PhaseDurations stores phase seconds in prefs.
type PhaseDurations struct {
	Focus int `json:"focus,omitempty"`
	Short int `json:"short,omitempty"`
	Long  int `json:"long,omitempty"`
}

// TimerPrefs corresponds to sisy-timer-prefs.
type TimerPrefs struct {
	Sound        *bool           `json:"sound,omitempty"`
	Notify       *bool           `json:"notify,omitempty"`
	Motion       string          `json:"motion,omitempty"`
	Theme        string          `json:"theme,omitempty"`
	Tray         *bool           `json:"tray,omitempty"`
	CloseToTray  *bool           `json:"closeToTray,omitempty"`
	HighContrast *bool           `json:"highContrast,omitempty"`
	ShowSeconds  *bool           `json:"showSeconds,omitempty"`
	Phases       *PhaseDurations `json:"phases,omitempty"`
	Plans        []PlanDef       `json:"plans,omitempty"` // the plans the user has changed
}

// HistoryEntry corresponds to one item in sisy-timer-history.
type HistoryEntry struct {
	Day            string `json:"day"`
	Phase          string `json:"phase"`
	StartedAt      string `json:"startedAt,omitempty"`
	FinishedAt     string `json:"finishedAt,omitempty"`
	PlannedMinutes int    `json:"plannedMinutes"`
	ActualMinutes  int    `json:"actualMinutes"`
	PauseCount     int    `json:"pauseCount"`
	PausedMinutes  int    `json:"pausedMinutes"`
	Result         string `json:"result"`
	TaskID         string `json:"taskId,omitempty"`
	TaskDay        string `json:"taskDay,omitempty"`
	TaskTitle      string `json:"taskTitle,omitempty"`
}

// TodoViewPrefs corresponds to sisy-todo-view.
type TodoViewPrefs struct {
	OnlyOpen  bool     `json:"onlyOpen"`
	Collapsed []string `json:"collapsed"`
	// Window layout the user left behind; optional so older stores stay valid.
	SidebarCollapsed bool `json:"sidebarCollapsed,omitempty"`
	TimelineOpen     bool `json:"timelineOpen,omitempty"`
	DoneGroupOpen    bool `json:"doneGroupOpen,omitempty"`
}

// TimelineEdit overrides a derived timeline block.
type TimelineEdit struct {
	Key    string `json:"key"`
	Start  string `json:"start,omitempty"`
	End    string `json:"end,omitempty"`
	Hidden *bool  `json:"hidden,omitempty"`
	// Until is when the last round of the block ended as it was changed. Rounds after it make a block of
	// their own, which the change is not meant for.
	Until string `json:"until,omitempty"`
}

// ManualBlock is a user-added timeline block.
type ManualBlock struct {
	ID    string `json:"id"`
	Day   string `json:"day"`
	Start string `json:"start"`
	End   string `json:"end"`
	Title string `json:"title"`
}

// TimelineOverrides corresponds to sisy-timeline-overrides.
type TimelineOverrides struct {
	Edits  []TimelineEdit `json:"edits"`
	Manual []ManualBlock  `json:"manual"`
}

// NoteTemplateEntry holds a single markdown template.
type NoteTemplateEntry struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// ExportTemplate corresponds to sisy-export-template.
type ExportTemplate struct {
	Templates map[string]NoteTemplateEntry `json:"templates"`
}

// FlowPreset captures a 1-click focus atmosphere bundle (theme + weather + duration + ambient noise).
type FlowPreset struct {
	Name          string  `json:"name"`
	Theme         string  `json:"theme"`         // light | dark | system
	WeatherMode   string  `json:"weatherMode"`   // clear | rain | snow | storm | fog | live
	FocusMin      int     `json:"focusMin"`      // 1..180
	AmbientOn     bool    `json:"ambientOn"`
	AmbientVolume float64 `json:"ambientVolume"` // 0..1
}

// SeaSceneConfig corresponds to sisy-sea-scene (weather, ambient sound & presets).
// EncountersOn, TimeLighting, Sightings, LastSeen and FishCaught are of versions up to 3.2, which had boats and whales come by on the
// sea, and lit it by the hour. They are kept as they were, for the data and its backups to stay good for those versions.
type SeaSceneConfig struct {
	WeatherMode   string            `json:"weatherMode"`   // clear | rain | snow | storm | fog | live
	TimeLighting  bool              `json:"timeLighting"`  // not used any more
	EncountersOn  bool              `json:"encountersOn"`  // not used any more
	AmbientOn     bool              `json:"ambientOn,omitempty"`
	AmbientVolume float64           `json:"ambientVolume,omitempty"` // 0..1 (default 0.45)
	City          string            `json:"city,omitempty"`
	ResolvedCity  string            `json:"resolvedCity,omitempty"`
	Lat           float64           `json:"lat,omitempty"`
	Lon           float64           `json:"lon,omitempty"`
	LiveWeather   string            `json:"liveWeather,omitempty"` // clear | rain | snow | storm | fog
	LiveCode      int               `json:"liveCode,omitempty"`    // the WMO code LiveWeather was made from
	LiveTempC     *float64          `json:"liveTempC,omitempty"`
	LiveUpdatedAt string            `json:"liveUpdatedAt,omitempty"`
	Sightings     map[string]int    `json:"sightings,omitempty"` // {"angler":n, "pirate":n, "whale":n, ...}
	LastSeen      map[string]string `json:"lastSeen,omitempty"`  // {"whale":"YYYY-MM-DD"}
	FishCaught    int               `json:"fishCaught,omitempty"`
	CustomPreset  *FlowPreset       `json:"customPreset,omitempty"`
}

// AppPrefs corresponds to sisy-app: the settings of the program itself.
type AppPrefs struct {
	ToggleKeys   string `json:"toggleKeys,omitempty"`   // global shortcut that starts and pauses the round
	ShowKeys     string `json:"showKeys,omitempty"`     // global shortcut that shows and hides the main window
	NewKeys      string `json:"newKeys,omitempty"`      // global shortcut to write a task down
	CheckUpdates bool   `json:"checkUpdates,omitempty"` // look for a new version every week
	CheckedAt    string `json:"checkedAt,omitempty"`    // when it last did, RFC 3339
	NewVersion   string `json:"newVersion,omitempty"`   // the newest version found, if the app was older
	Version      string `json:"version,omitempty"`      // the app that used this data last
	Unpinned     bool   `json:"unpinned,omitempty"`     // the floating window doesn't stay above the others
	Pill         bool   `json:"pill,omitempty"`         // it was folded into the pill when it was last seen
	GoalMin      int    `json:"goalMin,omitempty"`      // how many minutes of focus a day is meant to have, 0 for no goal
}

const MaxGoalMin = 24 * 60

func DefaultSeaSceneConfig() SeaSceneConfig {
	return SeaSceneConfig{
		WeatherMode:   "clear",
		TimeLighting:  true,
		EncountersOn:  true,
		AmbientOn:     false,
		AmbientVolume: 0.45,
		LiveWeather:   "clear",
		Sightings:     map[string]int{},
		LastSeen:      map[string]string{},
	}
}

func (c *SeaSceneConfig) Normalize() {
	if !slices.Contains(WeatherSet, c.WeatherMode) {
		c.WeatherMode = "clear"
	}
	if !slices.Contains([]string{"clear", "rain", "snow", "storm", "fog"}, c.LiveWeather) {
		c.LiveWeather = "clear"
	}
	if c.AmbientVolume <= 0 || c.AmbientVolume > 1 {
		if c.AmbientVolume <= 0 {
			c.AmbientVolume = 0.45
		} else {
			c.AmbientVolume = 1.0
		}
	}
	if c.FishCaught < 0 {
		c.FishCaught = 0
	}
	if len([]rune(c.City)) > 64 {
		c.City = string([]rune(c.City)[:64])
	}
	if len([]rune(c.ResolvedCity)) > 96 {
		c.ResolvedCity = string([]rune(c.ResolvedCity)[:96])
	}
	if c.Sightings == nil {
		c.Sightings = map[string]int{}
	}
	if c.LastSeen == nil {
		c.LastSeen = map[string]string{}
	}
	if c.CustomPreset != nil {
		p := c.CustomPreset
		if strings.TrimSpace(p.Name) == "" {
			p.Name = "我的预设"
		}
		if len([]rune(p.Name)) > 24 {
			p.Name = string([]rune(p.Name)[:24])
		}
		if !slices.Contains(ThemeSet, p.Theme) {
			p.Theme = "light"
		}
		if !slices.Contains(WeatherSet, p.WeatherMode) {
			p.WeatherMode = "clear"
		}
		p.FocusMin = ClampInt(p.FocusMin, 1, 180)
		if p.AmbientVolume <= 0 || p.AmbientVolume > 1 {
			p.AmbientVolume = 0.45
		}
	}
}

// ImportSummary describes backup contents without leaking task titles.
type ImportSummary struct {
	ExportedAt      string `json:"exportedAt,omitempty"`
	App             string `json:"app,omitempty"`
	Schema          int    `json:"schema,omitempty"`
	Keys            int    `json:"keys"`
	Days            int    `json:"days"`
	Tasks           int    `json:"tasks"`
	DailyTemplates  int    `json:"dailyTemplates"`
	TimerMinutes    int    `json:"timerMinutes"` // of the finished rounds of focus
	TimerRounds     int    `json:"timerRounds"`
	RecoveryEntries int    `json:"recoveryEntries"`
}

type ValidationResult struct {
	OK       bool
	Errors   []string
	Repaired []string
	Dropped  []string // parts of the value that nothing can be made of; Raw is without them
	Raw      json.RawMessage
}

type BundleValidation struct {
	OK       bool
	Errors   []string // for the user to read
	Details  []string // the same for the log
	Repaired []string
	Dropped  []string
	PerKey   map[string]json.RawMessage
	Corrupt  map[string]json.RawMessage
	Summary  *ImportSummary
}

type ClearScopeResult struct {
	All  bool
	Keys []string
	Bad  []string
}

func IsValidStoreKey(k string) bool {
	return len(k) > len(KeyPrefix) && len(k) <= MaxKeyLen && strings.HasPrefix(k, KeyPrefix) && keyRe.MatchString(k)
}

func IsCorruptKey(k string) bool {
	return strings.Contains(k, "__corrupt_")
}

func IsKnownKey(k string) bool {
	return slices.Contains(KnownKeys, k) || isHistoryKey(k)
}

func RandID(prefix string) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s%x%s", prefix, time.Now().UnixNano(), hex.EncodeToString(b[:]))
}

func ClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func ResolveClearScopes(scopes []string) ClearScopeResult {
	if scopes == nil {
		return ClearScopeResult{All: true}
	}
	if len(scopes) == 0 {
		return ClearScopeResult{Bad: []string{"空列表"}}
	}
	var out []string
	var bad []string
	seen := map[string]bool{}
	add := func(k string) {
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	for _, s := range scopes {
		if s == "all" {
			for _, ks := range ClearScope {
				for _, k := range ks {
					add(k)
				}
			}
			continue
		}
		if ks, ok := ClearScope[s]; ok {
			for _, k := range ks {
				add(k)
			}
			continue
		}
		if IsValidStoreKey(s) && !IsCorruptKey(s) {
			add(s)
			continue
		}
		bad = append(bad, s)
	}
	return ClearScopeResult{All: false, Keys: out, Bad: bad}
}

func decodeObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	var m map[string]json.RawMessage
	if len(raw) == 0 || raw[0] != '{' {
		trimmed := strings.TrimSpace(string(raw))
		if !strings.HasPrefix(trimmed, "{") {
			return nil, false
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return nil, false
	}
	return m, true
}

func decodeArray(raw json.RawMessage) ([]json.RawMessage, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(trimmed, "[") {
		return nil, false
	}
	var arr []json.RawMessage
	if err := json.Unmarshal(raw, &arr); err != nil || arr == nil {
		return nil, false
	}
	return arr, true
}

func asStringLoose(raw json.RawMessage) (string, bool, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return "", true, false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s, false, true
	}
	var v any
	if err := json.Unmarshal(raw, &v); err == nil {
		return fmt.Sprint(v), false, false
	}
	return trimmed, false, false
}

func asBool(raw json.RawMessage) (bool, bool) {
	var b bool
	if err := json.Unmarshal(raw, &b); err == nil {
		return b, true
	}
	return false, false
}

func asFloat(raw json.RawMessage) (float64, bool) {
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return f, true
	}
	return 0, false
}

func firstRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func mustMarshal(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return json.RawMessage(b)
}

// ValidateValue validates a single key's JSON payload against schema rules.
func ValidateValue(key string, raw json.RawMessage) ValidationResult {
	res := ValidationResult{OK: true, Raw: raw}
	if len(raw) == 0 {
		res.OK = false
		res.Errors = append(res.Errors, key+"：值为空")
		return res
	}
	if IsCorruptKey(key) {
		m, ok := decodeObject(raw)
		if !ok {
			res.OK = false
			res.Errors = append(res.Errors, key+"：恢复键内容异常")
			return res
		}
		var r string
		if rawStr, exists := m["raw"]; !exists || json.Unmarshal(rawStr, &r) != nil {
			res.OK = false
			res.Errors = append(res.Errors, key+"：恢复键内容异常")
		}
		return res
	}

	kind := key
	if isHistoryKey(key) {
		kind = KeyTimerHistory
	}
	var errs, repaired, dropped []string
	switch kind {
	case KeyTodoView:
		m, ok := decodeObject(raw)
		if !ok {
			errs = append(errs, "任务视图偏好格式非法")
			break
		}
		ooRaw, hasOO := m["onlyOpen"]
		oo, ooOK := asBool(ooRaw)
		colRaw, hasCol := m["collapsed"]
		var col []string
		colErr := !hasCol || json.Unmarshal(colRaw, &col) != nil || col == nil || len(col) > 1000
		if !colErr {
			for _, item := range col {
				if len(item) > 256 {
					colErr = true
					break
				}
			}
		}
		if !hasOO || !ooOK || colErr {
			errs = append(errs, "任务视图偏好格式非法")
			break
		}
		optBool := func(name string) bool {
			v, _ := asBool(m[name])
			return v
		}
		res.Raw = mustMarshal(TodoViewPrefs{
			OnlyOpen:         oo,
			Collapsed:        col,
			SidebarCollapsed: optBool("sidebarCollapsed"),
			TimelineOpen:     optBool("timelineOpen"),
			DoneGroupOpen:    optBool("doneGroupOpen"),
		})

	case KeyStateV2, KeyStateV1:
		st := validateFocusState(raw, key, &errs, &repaired, &dropped)
		if len(errs) == 0 && st != nil {
			res.Raw = mustMarshal(st)
		}

	case KeyDaily:
		dc := validateDailyConfig(raw, &errs, &dropped)
		if len(errs) == 0 && dc != nil {
			res.Raw = mustMarshal(dc)
		}

	case KeyTimerStats:
		st := validateTimerStats(raw, &errs, &repaired)
		if len(errs) == 0 && st != nil {
			res.Raw = mustMarshal(st)
		}

	case KeyTimerPrefs:
		pr := validateTimerPrefs(raw, &errs, &repaired)
		if len(errs) == 0 && pr != nil {
			res.Raw = mustMarshal(pr)
		}

	case KeySeaScene:
		if _, ok := decodeObject(raw); !ok {
			errs = append(errs, "海域场景配置格式非法")
			break
		}
		sc := DefaultSeaSceneConfig()
		if err := json.Unmarshal(raw, &sc); err != nil {
			errs = append(errs, "海域场景配置解析失败")
			break
		}
		sc.Normalize()
		res.Raw = mustMarshal(sc)

	case KeyApp:
		var ap AppPrefs
		if json.Unmarshal(raw, &ap) != nil {
			errs = append(errs, KeyApp+"：格式非法")
			break
		}
		for _, s := range []*string{&ap.ToggleKeys, &ap.ShowKeys, &ap.NewKeys, &ap.CheckedAt, &ap.NewVersion, &ap.Version} {
			if len(*s) > 64 {
				*s = ""
				repaired = append(repaired, KeyApp+"：过长的内容已丢弃")
			}
		}
		if ap.GoalMin < 0 || ap.GoalMin > MaxGoalMin {
			ap.GoalMin = 0
			repaired = append(repaired, KeyApp+"：每日目标不合理，已去掉")
		}
		res.Raw = mustMarshal(ap)

	case KeyTimerState:
		ts := validateTimerState(raw, &errs, &repaired)
		if len(errs) == 0 && ts != nil {
			res.Raw = mustMarshal(ts)
		}

	case KeyTimerHistory:
		hist := validateTimerHistory(key, raw, &errs, &repaired, &dropped)
		if len(errs) == 0 {
			res.Raw = mustMarshal(hist)
		}

	case KeyTimelineOverrides:
		ov := validateTimelineOverrides(raw, &errs, &repaired)
		if len(errs) == 0 && ov != nil {
			res.Raw = mustMarshal(ov)
		}

	case KeyExportTemplate:
		tpl := validateExportTemplate(raw, &errs, &repaired)
		if len(errs) == 0 && tpl != nil {
			res.Raw = mustMarshal(tpl)
		}

	case KeyTimerRun:
		if _, ok := decodeObject(raw); !ok {
			errs = append(errs, KeyTimerRun+"：必须是对象")
		}
	}

	res.OK = len(errs) == 0
	res.Errors = errs
	res.Repaired = repaired
	res.Dropped = dropped
	return res
}

func checkTask(raw json.RawMessage, label string, repaired, dropped *[]string) (Task, bool) {
	m, ok := decodeObject(raw)
	if !ok {
		*dropped = append(*dropped, label+"：任务必须是对象")
		return Task{}, false
	}
	var out Task
	if idRaw, ok := m["id"]; ok {
		var id string
		if json.Unmarshal(idRaw, &id) == nil && id != "" {
			out.ID = id
		}
	}
	if out.ID == "" {
		out.ID = RandID("t")
		*repaired = append(*repaired, label+"：任务缺 id，已补")
	}

	if tRaw, ok := m["title"]; ok {
		s, isNull, wasStr := asStringLoose(tRaw)
		if isNull {
			out.Title = ""
			*repaired = append(*repaired, label+"：任务缺 title，按空处理")
		} else {
			out.Title = s
			if !wasStr {
				*repaired = append(*repaired, label+"：任务 title 非字符串，已转")
			}
		}
	} else {
		*repaired = append(*repaired, label+"：任务缺 title，按空处理")
	}

	if dRaw, ok := m["done"]; ok {
		b, _ := asBool(dRaw)
		out.Done = b
	}

	out.Subtasks = []Subtask{}
	if subRaw, ok := m["subtasks"]; ok && strings.TrimSpace(string(subRaw)) != "null" {
		arr, ok := decodeArray(subRaw)
		if !ok {
			*repaired = append(*repaired, label+"：subtasks 非数组，已置空")
		} else {
			for i, sr := range arr {
				sl := fmt.Sprintf("%s.subtasks[%d]", label, i)
				sm, sok := decodeObject(sr)
				if !sok {
					*dropped = append(*dropped, sl+"：小步骤必须是对象")
					continue
				}
				var sub Subtask
				if sidRaw, ok := sm["id"]; ok {
					var sid string
					if json.Unmarshal(sidRaw, &sid) == nil && sid != "" {
						sub.ID = sid
					}
				}
				if sub.ID == "" {
					sub.ID = RandID("s")
					*repaired = append(*repaired, sl+"：缺 id，已补")
				}
				if stRaw, ok := sm["title"]; ok {
					s, isNull, wasStr := asStringLoose(stRaw)
					if isNull {
						sub.Title = ""
						*repaired = append(*repaired, sl+"：title 非字符串，已转")
					} else {
						sub.Title = s
						if !wasStr {
							*repaired = append(*repaired, sl+"：title 非字符串，已转")
						}
					}
				} else {
					*repaired = append(*repaired, sl+"：title 非字符串，已转")
				}
				sub.Minutes = 5
				if minRaw, ok := sm["minutes"]; ok {
					if f, fok := asFloat(minRaw); fok {
						sub.Minutes = ClampInt(int(f+0.5), 1, 180)
					}
				}
				if doneRaw, ok := sm["done"]; ok {
					sub.Done, _ = asBool(doneRaw)
				}
				out.Subtasks = append(out.Subtasks, sub)
			}
		}
	}

	if didRaw, ok := m["dailyId"]; ok {
		var did string
		if json.Unmarshal(didRaw, &did) == nil && did != "" {
			out.DailyID = did
		}
	}
	if caRaw, ok := m["createdAt"]; ok {
		var ca string
		if json.Unmarshal(caRaw, &ca) == nil {
			out.CreatedAt = ca
		}
	}
	if nRaw, ok := m["note"]; ok {
		_ = json.Unmarshal(nRaw, &out.Note)
		out.Note = firstRunes(strings.TrimSpace(out.Note), MaxNoteLen)
	}
	if alRaw, ok := m["alarm"]; ok && strings.TrimSpace(string(alRaw)) != "null" {
		var al string
		if json.Unmarshal(alRaw, &al) == nil && dateutil.IsValidAlarm(al) {
			out.Alarm = al
		} else {
			*repaired = append(*repaired, label+"：alarm 非 HH:MM，已丢弃")
		}
	}
	if raw, ok := m["snooze"]; ok {
		var at string
		if json.Unmarshal(raw, &at) == nil {
			if _, err := time.Parse(dateutil.MinuteLayout, at); err == nil {
				out.Snooze = at
			}
		}
	}
	if rfRaw, ok := m["rolledFrom"]; ok && strings.TrimSpace(string(rfRaw)) != "null" {
		var rf string
		if json.Unmarshal(rfRaw, &rf) == nil {
			if nk := dateutil.NormalizeKey(rf); nk != "" {
				out.RolledFrom = nk
			} else {
				*repaired = append(*repaired, label+"：rolledFrom 非法，已丢弃")
			}
		} else {
			*repaired = append(*repaired, label+"：rolledFrom 非法，已丢弃")
		}
	}
	if out.Title == "" && len(out.Subtasks) == 0 {
		*dropped = append(*dropped, label+"：任务既无标题也无小步骤")
		return Task{}, false
	}
	return out, true
}

func validateFocusState(raw json.RawMessage, label string, errs, repaired, dropped *[]string) *FocusState {
	m, ok := decodeObject(raw)
	if !ok {
		*errs = append(*errs, label+"：必须是对象")
		return nil
	}
	var daysMap map[string]json.RawMessage
	migrated := false
	if dRaw, hasDays := m["days"]; hasDays {
		if dm, dok := decodeObject(dRaw); dok {
			daysMap = dm
		}
	}
	if daysMap == nil {
		if tRaw, hasTasks := m["tasks"]; hasTasks {
			if _, aok := decodeArray(tRaw); aok {
				today := dateutil.TodayKey(time.Now())
				bucket := mustMarshal(map[string]any{"tasks": tRaw, "dismissedDaily": map[string]bool{}})
				daysMap = map[string]json.RawMessage{today: bucket}
				*repaired = append(*repaired, label+"：旧版扁平结构已迁移到 "+today)
				migrated = true
			}
		}
	}
	if daysMap == nil {
		*errs = append(*errs, label+"：缺少 days 对象（必需字段）")
		return nil
	}

	out := &FocusState{Days: map[string]*DayBucket{}}
	// Sort keys for deterministic merging and repair messages
	keys := make([]string, 0, len(daysMap))
	for k := range daysMap {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	for _, k := range keys {
		nk := dateutil.NormalizeKey(k)
		if nk == "" {
			*dropped = append(*dropped, fmt.Sprintf("%s.days[%s]：日期键非法", label, k))
			continue
		}
		if nk != k {
			*repaired = append(*repaired, fmt.Sprintf("%s：日期键 %s 已补零为 %s", label, k, nk))
		}
		dl := fmt.Sprintf("%s.days[%s]", label, nk)
		ddRaw := daysMap[k]
		var ddObj map[string]json.RawMessage
		if strings.TrimSpace(string(ddRaw)) == "null" {
			ddObj = map[string]json.RawMessage{}
			*repaired = append(*repaired, dl+"：缺失，按空天处理")
		} else {
			var dok bool
			ddObj, dok = decodeObject(ddRaw)
			if !dok {
				*dropped = append(*dropped, dl+"：必须是对象")
				continue
			}
		}

		dayOut := &DayBucket{Tasks: []Task{}, DismissedDaily: map[string]bool{}}
		if tr, hasTasks := ddObj["tasks"]; !hasTasks || strings.TrimSpace(string(tr)) == "null" {
			*repaired = append(*repaired, dl+"：tasks 缺省，按空列表")
		} else if arr, aok := decodeArray(tr); !aok {
			*dropped = append(*dropped, dl+"：tasks 必须是数组")
		} else {
			seen := map[string]bool{}
			for i, item := range arr {
				fixed, ok := checkTask(item, fmt.Sprintf("%s.tasks[%d]", dl, i), repaired, dropped)
				if !ok {
					continue
				}
				if seen[fixed.ID] {
					fixed.ID = RandID("t")
					*repaired = append(*repaired, dl+"：重复任务 id 已重编号")
				}
				seen[fixed.ID] = true
				dayOut.Tasks = append(dayOut.Tasks, fixed)
			}
		}

		if disRaw, hasDis := ddObj["dismissedDaily"]; !hasDis || strings.TrimSpace(string(disRaw)) == "null" {
			*repaired = append(*repaired, dl+"：dismissedDaily 缺省，按空处理")
		} else if disObj, dok := decodeObject(disRaw); !dok {
			*dropped = append(*dropped, dl+"：dismissedDaily 必须是对象")
		} else {
			for dk, dv := range disObj {
				if b, _ := asBool(dv); b {
					dayOut.DismissedDaily[dk] = true
				}
			}
		}

		if target, exists := out.Days[nk]; exists {
			seen := map[string]bool{}
			for _, t := range target.Tasks {
				seen[t.ID] = true
			}
			for _, t := range dayOut.Tasks {
				if !seen[t.ID] {
					target.Tasks = append(target.Tasks, t)
					seen[t.ID] = true
				}
			}
			for dk := range dayOut.DismissedDaily {
				target.DismissedDaily[dk] = true
			}
		} else {
			out.Days[nk] = dayOut
		}
	}

	if len(*errs) > 0 {
		return nil
	}

	rawVD := ""
	if vdRaw, ok := m["viewDay"]; ok {
		_ = json.Unmarshal(vdRaw, &rawVD)
	}
	viewDay := dateutil.NormalizeKey(rawVD)
	if viewDay == "" {
		sorted := make([]string, 0, len(out.Days))
		for k := range out.Days {
			sorted = append(sorted, k)
		}
		slices.Sort(sorted)
		if len(sorted) > 0 {
			viewDay = sorted[len(sorted)-1]
		} else {
			viewDay = dateutil.TodayKey(time.Now())
		}
		*repaired = append(*repaired, label+"：viewDay 非法，已定为 "+viewDay)
	} else if !migrated && rawVD != "" && viewDay != rawVD {
		*repaired = append(*repaired, fmt.Sprintf("%s：viewDay %s 已补零", label, rawVD))
	}
	if out.Days[viewDay] == nil {
		out.Days[viewDay] = &DayBucket{Tasks: []Task{}, DismissedDaily: map[string]bool{}}
	}
	out.ViewDay = viewDay
	return out
}

func validateDailyConfig(raw json.RawMessage, errs, dropped *[]string) *DailyConfig {
	m, ok := decodeObject(raw)
	if !ok {
		*errs = append(*errs, KeyDaily+"：必须是对象")
		return nil
	}
	tr, hasTasks := m["tasks"]
	arr, aok := decodeArray(tr)
	if !hasTasks || !aok {
		*errs = append(*errs, KeyDaily+"：缺少 tasks 数组（必需字段）")
		return nil
	}
	out := &DailyConfig{Tasks: []DailyTemplate{}}
	for i, item := range arr {
		tl := fmt.Sprintf("%s.tasks[%d]", KeyDaily, i)
		tm, tok := decodeObject(item)
		if !tok {
			*dropped = append(*dropped, tl+"：必须是对象")
			continue
		}
		var title string
		if tRaw, ok := tm["title"]; ok {
			_ = json.Unmarshal(tRaw, &title)
		}
		title = strings.TrimSpace(title)
		if title == "" {
			*dropped = append(*dropped, tl+"：缺少 title（必需字段）")
			continue
		}
		var id string
		if idRaw, ok := tm["id"]; ok {
			_ = json.Unmarshal(idRaw, &id)
		}
		if id == "" {
			id = RandID("d")
		}
		var on dateutil.Repeat
		for name, field := range map[string]any{"weekdays": &on.Weekdays, "monthDay": &on.MonthDay, "from": &on.From} {
			if v, ok := tm[name]; ok {
				_ = json.Unmarshal(v, field)
			}
		}
		var alarm string
		if aRaw, ok := tm["alarm"]; !ok || json.Unmarshal(aRaw, &alarm) != nil || !dateutil.IsValidAlarm(alarm) {
			alarm = ""
		}
		out.Tasks = append(out.Tasks, DailyTemplate{ID: id, Title: firstRunes(title, MaxTitleLen), Repeat: on.Tidy(), Alarm: alarm})
	}
	return out
}

func validateTimerStats(raw json.RawMessage, errs, repaired *[]string) *TimerStats {
	m, ok := decodeObject(raw)
	if !ok {
		*errs = append(*errs, KeyTimerStats+"：必须是对象")
		return nil
	}
	var rawDay string
	if dRaw, ok := m["day"]; ok {
		_ = json.Unmarshal(dRaw, &rawDay)
	}
	day := dateutil.NormalizeKey(rawDay)
	if day == "" {
		*errs = append(*errs, KeyTimerStats+"：day 缺失或非法（必需字段）")
		return nil
	}
	if day != rawDay {
		*repaired = append(*repaired, fmt.Sprintf("%s：day %s 已补零为 %s", KeyTimerStats, rawDay, day))
	}
	rRaw, hasR := m["rounds"]
	roundsF, rOK := asFloat(rRaw)
	if !hasR || !rOK {
		*errs = append(*errs, KeyTimerStats+"：rounds 缺失或非数字（必需字段）")
		return nil
	}
	mRaw, hasM := m["minutes"]
	minsF, mOK := asFloat(mRaw)
	if !hasM || !mOK {
		*errs = append(*errs, KeyTimerStats+"：minutes 缺失或非数字（必需字段）")
		return nil
	}
	out := &TimerStats{
		Day:     day,
		Rounds:  max(0, int(roundsF+0.5)),
		Minutes: max(0, int(minsF+0.5)),
	}
	if uaRaw, ok := m["updatedAt"]; ok {
		var ua string
		if json.Unmarshal(uaRaw, &ua) == nil {
			out.UpdatedAt = ua
		}
	}
	return out
}

func validateTimerPrefs(raw json.RawMessage, errs, repaired *[]string) *TimerPrefs {
	m, ok := decodeObject(raw)
	if !ok {
		*errs = append(*errs, KeyTimerPrefs+"：必须是对象")
		return nil
	}
	out := &TimerPrefs{}
	setBool := func(k string, dst **bool) {
		vRaw, exists := m[k]
		if !exists || strings.TrimSpace(string(vRaw)) == "null" {
			return
		}
		if b, bok := asBool(vRaw); bok {
			*dst = &b
		} else {
			*repaired = append(*repaired, KeyTimerPrefs+"："+k+" 非布尔，已丢弃")
		}
	}
	setBool("sound", &out.Sound)
	setBool("notify", &out.Notify)
	setBool("tray", &out.Tray)
	setBool("closeToTray", &out.CloseToTray)
	setBool("highContrast", &out.HighContrast)
	setBool("showSeconds", &out.ShowSeconds)

	if mRaw, exists := m["motion"]; exists && strings.TrimSpace(string(mRaw)) != "null" {
		var s string
		if json.Unmarshal(mRaw, &s) == nil && slices.Contains(MotionSet, s) {
			out.Motion = s
		} else {
			*repaired = append(*repaired, KeyTimerPrefs+"：motion 非法值，已丢弃")
		}
	}
	if tRaw, exists := m["theme"]; exists && strings.TrimSpace(string(tRaw)) != "null" {
		var s string
		if json.Unmarshal(tRaw, &s) == nil && slices.Contains(ThemeSet, s) {
			out.Theme = s
		} else {
			*repaired = append(*repaired, KeyTimerPrefs+"：theme 非法值，已丢弃")
		}
	}
	if pRaw, exists := m["phases"]; exists && strings.TrimSpace(string(pRaw)) != "null" {
		pm, pok := decodeObject(pRaw)
		if !pok {
			*repaired = append(*repaired, KeyTimerPrefs+"：phases 必须是对象，已丢弃")
		}
		pd := &PhaseDurations{}
		for _, k := range PhaseSet {
			vRaw, ok := pm[k]
			if !ok || strings.TrimSpace(string(vRaw)) == "null" {
				continue
			}
			f, fok := asFloat(vRaw)
			if !fok {
				*repaired = append(*repaired, fmt.Sprintf("%s.phases.%s：非数字时长，已丢弃", KeyTimerPrefs, k))
				continue
			}
			n := ClampInt(int(f+0.5), 60, 180*60)
			if float64(n) != f {
				*repaired = append(*repaired, fmt.Sprintf("%s.phases.%s 已规范到 %d", KeyTimerPrefs, k, n))
			}
			switch k {
			case "focus":
				pd.Focus = n
			case "short":
				pd.Short = n
			case "long":
				pd.Long = n
			}
		}
		var extra []string
		for k := range pm {
			if !slices.Contains(PhaseSet, k) {
				extra = append(extra, k)
			}
		}
		if len(extra) > 0 {
			slices.Sort(extra)
			*repaired = append(*repaired, KeyTimerPrefs+"：忽略未知阶段 "+strings.Join(extra, ","))
		}
		out.Phases = pd
	}
	if pRaw, exists := m["plans"]; exists && strings.TrimSpace(string(pRaw)) != "null" {
		var plans []PlanDef
		if json.Unmarshal(pRaw, &plans) != nil {
			*repaired = append(*repaired, KeyTimerPrefs+"：plans 非法，已丢弃")
		}
		for _, d := range plans {
			if d, ok := d.Normalize(); ok {
				out.Plans = append(out.Plans, d)
			}
		}
	}
	return out
}

func validateTimerState(raw json.RawMessage, errs, repaired *[]string) *PersistedTimerState {
	m, ok := decodeObject(raw)
	if !ok {
		*errs = append(*errs, KeyTimerState+"：必须是对象")
		return nil
	}
	var phase string
	if pRaw, ok := m["phase"]; ok {
		_ = json.Unmarshal(pRaw, &phase)
	}
	if !slices.Contains(PhaseSet, phase) {
		*errs = append(*errs, KeyTimerState+"：phase 非法（需 focus/short/long）")
		return nil
	}
	totalSec := 0
	if tsRaw, ok := m["totalSec"]; ok {
		if f, fok := asFloat(tsRaw); fok {
			totalSec = ClampInt(int(f+0.5), 1, 180*60)
		}
	}
	if totalSec <= 0 {
		*errs = append(*errs, KeyTimerState+"：totalSec 缺失或非法（必需字段）")
		return nil
	}
	leftMs := int64(totalSec * 1000)
	if lmRaw, ok := m["leftMs"]; ok {
		if f, fok := asFloat(lmRaw); fok {
			v := int64(f + 0.5)
			if v < 0 {
				v = 0
			} else if v > int64(totalSec)*1000 {
				v = int64(totalSec) * 1000
			}
			leftMs = v
		}
	}
	running := false
	if rRaw, ok := m["running"]; ok {
		running, _ = asBool(rRaw)
	}
	var endAt int64
	if running {
		eaRaw, ok := m["endAt"]
		f, fok := asFloat(eaRaw)
		if !ok || !fok || f <= 0 {
			*errs = append(*errs, KeyTimerState+"：running=true 但缺少合法 endAt（必需字段）")
			return nil
		}
		endAt = int64(f + 0.5)
	}

	out := &PersistedTimerState{
		Phase:    phase,
		TotalSec: totalSec,
		LeftMs:   leftMs,
		Running:  running,
		EndAt:    endAt,
		Round:    1,
	}
	if saRaw, ok := m["startedAt"]; ok {
		var sa string
		if json.Unmarshal(saRaw, &sa) == nil {
			out.StartedAt = &sa
		}
	}
	if pcRaw, ok := m["pauseCount"]; ok {
		if f, fok := asFloat(pcRaw); fok {
			out.PauseCount = ClampInt(int(f+0.5), 0, 1_000_000)
		}
	}
	if pmRaw, ok := m["pausedMs"]; ok {
		if f, fok := asFloat(pmRaw); fok {
			v := int64(f + 0.5)
			if v > 0 {
				out.PausedMs = v
			}
		}
	}
	if psaRaw, ok := m["pauseStartedAt"]; ok {
		if f, fok := asFloat(psaRaw); fok && f > 0 {
			out.PauseStartedAt = int64(f + 0.5)
		}
	}
	if rdRaw, ok := m["round"]; ok {
		if f, fok := asFloat(rdRaw); fok {
			out.Round = ClampInt(int(f+0.5), 1, 1_000_000)
		}
	}
	if abRaw, ok := m["abandoned"]; ok {
		out.Abandoned, _ = asBool(abRaw)
	}
	if uaRaw, ok := m["updatedAt"]; ok {
		var ua string
		if json.Unmarshal(uaRaw, &ua) == nil {
			out.UpdatedAt = ua
		}
	}
	if tRaw, exists := m["task"]; exists && strings.TrimSpace(string(tRaw)) != "null" {
		tm, _ := decodeObject(tRaw)
		var id, day, title string
		var idOK, dayOK, titleOK bool
		if v, ok := tm["id"]; ok && json.Unmarshal(v, &id) == nil && id != "" && len(id) <= 128 {
			idOK = true
		}
		if v, ok := tm["day"]; ok && json.Unmarshal(v, &day) == nil {
			if nk := dateutil.NormalizeKey(day); nk != "" {
				day = nk
				dayOK = true
			}
		}
		if v, ok := tm["title"]; ok && json.Unmarshal(v, &title) == nil {
			titleOK = true
			title = firstRunes(title, MaxTitleLen)
		}
		if idOK && dayOK && titleOK {
			out.Task = &TaskRef{ID: id, Day: day, Title: title}
		} else {
			*repaired = append(*repaired, KeyTimerState+"：task 关联格式非法，已丢弃") // the round goes on without it
		}
	}
	if pRaw, exists := m["plan"]; exists && strings.TrimSpace(string(pRaw)) != "null" {
		out.Plan = checkPlan(pRaw, KeyTimerState, repaired)
	}
	if apRaw, ok := m["awaitPlan"]; ok {
		out.AwaitPlan, _ = asBool(apRaw)
	}
	return out
}

func checkPlan(raw json.RawMessage, label string, repaired *[]string) *PlanState {
	m, ok := decodeObject(raw)
	if !ok {
		*repaired = append(*repaired, label+"：plan 结构非法，已丢弃")
		return nil
	}
	var key, name string
	var stepsRaw []json.RawMessage
	keyOK := false
	if v, ok := m["key"]; ok && json.Unmarshal(v, &key) == nil && key != "" {
		keyOK = true
	}
	nameOK := false
	if v, ok := m["name"]; ok && json.Unmarshal(v, &name) == nil && len(name) <= 60 {
		nameOK = true
	}
	if v, ok := m["steps"]; ok {
		if arr, aok := decodeArray(v); aok && len(arr) > 0 && len(arr) <= 60 {
			stepsRaw = arr
		}
	}
	if !keyOK || !nameOK || stepsRaw == nil {
		*repaired = append(*repaired, label+"：plan 结构非法，已丢弃")
		return nil
	}
	steps := make([]PlanStep, 0, len(stepsRaw))
	for _, sr := range stepsRaw {
		sm, sok := decodeObject(sr)
		if !sok {
			*repaired = append(*repaired, label+"：plan.steps 含非法段，已丢弃")
			return nil
		}
		var ph string
		if v, ok := sm["phase"]; !ok || json.Unmarshal(v, &ph) != nil || !slices.Contains(PhaseSet, ph) {
			*repaired = append(*repaired, label+"：plan.steps 含非法段，已丢弃")
			return nil
		}
		secRaw, hasSec := sm["sec"]
		f, fok := asFloat(secRaw)
		if !hasSec || !fok {
			*repaired = append(*repaired, label+"：plan.steps 含非法段，已丢弃")
			return nil
		}
		steps = append(steps, PlanStep{Phase: ph, Sec: ClampInt(int(f+0.5), 60, 180*60)})
	}
	idx := 0
	if idxRaw, ok := m["index"]; ok {
		if f, fok := asFloat(idxRaw); fok {
			idx = ClampInt(int(f+0.5), 0, len(steps)-1)
		}
	}
	if len(key) > 40 {
		key = key[:40]
	}
	return &PlanState{Key: key, Name: name, Steps: steps, Index: idx}
}

func validateTimerHistory(key string, raw json.RawMessage, errs, repaired, dropped *[]string) []HistoryEntry {
	// Records the app wrote itself need no repair. Reading them in one go keeps a history of years
	// quick to check; anything unusual goes field by field below.
	var clean []HistoryEntry
	if json.Unmarshal(raw, &clean) == nil && clean != nil && !slices.ContainsFunc(clean, needsHistoryRepair) {
		return clean
	}
	arr, ok := decodeArray(raw)
	if !ok {
		*errs = append(*errs, key+"：必须是数组")
		return nil
	}
	out := make([]HistoryEntry, 0, len(arr))
	for i, item := range arr {
		hl := fmt.Sprintf("%s[%d]", key, i)
		hm, hok := decodeObject(item)
		if !hok {
			*dropped = append(*dropped, hl+"：历史条目必须是对象")
			continue
		}
		var rawDay string
		if v, ok := hm["day"]; ok {
			_ = json.Unmarshal(v, &rawDay)
		}
		day := dateutil.NormalizeKey(rawDay)
		if day == "" {
			*dropped = append(*dropped, hl+"：day 缺失或非法（必需字段）")
			continue
		}
		var phase string
		if v, ok := hm["phase"]; !ok || json.Unmarshal(v, &phase) != nil || !slices.Contains(PhaseSet, phase) {
			*dropped = append(*dropped, hl+"：phase 非法")
			continue
		}
		var result string
		if v, ok := hm["result"]; !ok || json.Unmarshal(v, &result) != nil || !slices.Contains(ResultSet, result) {
			*dropped = append(*dropped, hl+"：result 非法")
			continue
		}
		entry := HistoryEntry{Day: day, Phase: phase, Result: result}
		if v, ok := hm["startedAt"]; ok {
			_ = json.Unmarshal(v, &entry.StartedAt)
		}
		if v, ok := hm["finishedAt"]; ok {
			_ = json.Unmarshal(v, &entry.FinishedAt)
		}
		if v, ok := hm["plannedMinutes"]; ok {
			if f, fok := asFloat(v); fok {
				entry.PlannedMinutes = ClampInt(int(f+0.5), 0, 1_000_000)
			}
		}
		if v, ok := hm["actualMinutes"]; ok {
			if f, fok := asFloat(v); fok {
				entry.ActualMinutes = ClampInt(int(f+0.5), 0, 1_000_000)
			}
		}
		if v, ok := hm["pauseCount"]; ok {
			if f, fok := asFloat(v); fok {
				entry.PauseCount = ClampInt(int(f+0.5), 0, 1_000_000)
			}
		}
		if v, ok := hm["pausedMinutes"]; ok {
			if f, fok := asFloat(v); fok {
				entry.PausedMinutes = ClampInt(int(f+0.5), 0, 1_000_000)
			}
		}
		if v, ok := hm["taskId"]; ok {
			var tid string
			if json.Unmarshal(v, &tid) == nil && len(tid) <= 128 {
				entry.TaskID = tid
			}
		}
		if v, ok := hm["taskDay"]; ok {
			var td string
			if json.Unmarshal(v, &td) == nil {
				if nk := dateutil.NormalizeKey(td); nk != "" {
					entry.TaskDay = nk
				}
			}
		}
		if v, ok := hm["taskTitle"]; ok {
			var tt string
			if json.Unmarshal(v, &tt) == nil {
				entry.TaskTitle = firstRunes(tt, MaxTitleLen)
			}
		}
		out = append(out, entry)
	}
	*repaired = append(*repaired, key+"：专注记录已规范化")
	return out
}

// needsHistoryRepair reports whether validateTimerHistory would change or reject h.
func needsHistoryRepair(h HistoryEntry) bool {
	count := func(n int) bool { return n >= 0 && n <= 1_000_000 }
	return !h.storable() ||
		!count(h.PlannedMinutes) || !count(h.ActualMinutes) || !count(h.PauseCount) || !count(h.PausedMinutes) ||
		len(h.TaskID) > 128 || (h.TaskDay != "" && !dateutil.IsValidKey(h.TaskDay)) ||
		utf8.RuneCountInString(h.TaskTitle) > MaxTitleLen
}

func validateTimelineOverrides(raw json.RawMessage, errs, repaired *[]string) *TimelineOverrides {
	m, ok := decodeObject(raw)
	if !ok {
		*errs = append(*errs, KeyTimelineOverrides+"：必须是对象")
		return nil
	}
	out := &TimelineOverrides{Edits: []TimelineEdit{}, Manual: []ManualBlock{}}
	if eRaw, ok := m["edits"]; ok {
		if arr, aok := decodeArray(eRaw); aok {
			for i, item := range arr {
				el := fmt.Sprintf("%s.edits[%d]", KeyTimelineOverrides, i)
				em, eok := decodeObject(item)
				if !eok {
					*repaired = append(*repaired, el+"：非法，已丢弃")
					continue
				}
				var k string
				if v, ok := em["key"]; !ok || json.Unmarshal(v, &k) != nil || k == "" || len(k) > 200 {
					*repaired = append(*repaired, el+"：非法，已丢弃")
					continue
				}
				ed := TimelineEdit{Key: k}
				if v, ok := em["start"]; ok && strings.TrimSpace(string(v)) != "null" {
					var s string
					if json.Unmarshal(v, &s) == nil && dateutil.IsValidAlarm(s) {
						ed.Start = s
					} else {
						*repaired = append(*repaired, el+"：start 非 HH:MM，已丢弃")
					}
				}
				if v, ok := em["end"]; ok && strings.TrimSpace(string(v)) != "null" {
					var s string
					if json.Unmarshal(v, &s) == nil && dateutil.IsValidEnd(s) {
						ed.End = s
					} else {
						*repaired = append(*repaired, el+"：end 非 HH:MM，已丢弃")
					}
				}
				if v, ok := em["hidden"]; ok && strings.TrimSpace(string(v)) != "null" {
					b, _ := asBool(v)
					ed.Hidden = &b
				}
				if v, ok := em["until"]; ok && json.Unmarshal(v, &ed.Until) != nil || len(ed.Until) > 64 {
					ed.Until = ""
				}
				if ed.Start == "" && ed.End == "" && ed.Hidden == nil {
					*repaired = append(*repaired, el+"：无有效修改，已丢弃")
					continue
				}
				out.Edits = append(out.Edits, ed)
			}
		}
	}
	if mRaw, ok := m["manual"]; ok {
		if arr, aok := decodeArray(mRaw); aok {
			for i, item := range arr {
				ml := fmt.Sprintf("%s.manual[%d]", KeyTimelineOverrides, i)
				mm, mok := decodeObject(item)
				if !mok {
					*repaired = append(*repaired, ml+"：非法，已丢弃")
					continue
				}
				var dayRaw, st, en string
				if v, ok := mm["day"]; ok {
					_ = json.Unmarshal(v, &dayRaw)
				}
				day := dateutil.NormalizeKey(dayRaw)
				stOK := false
				if v, ok := mm["start"]; ok && json.Unmarshal(v, &st) == nil && dateutil.IsValidAlarm(st) {
					stOK = true
				}
				enOK := false
				if v, ok := mm["end"]; ok && json.Unmarshal(v, &en) == nil && dateutil.IsValidEnd(en) {
					enOK = true
				}
				if day == "" || !stOK || !enOK {
					*repaired = append(*repaired, ml+"：字段缺失/非法，已丢弃")
					continue
				}
				if en <= st {
					*repaired = append(*repaired, ml+"：结束不晚于开始，已丢弃")
					continue
				}
				var id, title string
				if v, ok := mm["id"]; ok {
					_ = json.Unmarshal(v, &id)
				}
				if id == "" {
					id = RandID("m")
				} else if len(id) > 64 {
					id = id[:64]
				}
				if v, ok := mm["title"]; ok {
					_ = json.Unmarshal(v, &title)
				}
				if len([]rune(title)) > 200 {
					title = string([]rune(title)[:200])
				}
				out.Manual = append(out.Manual, ManualBlock{ID: id, Day: day, Start: st, End: en, Title: title})
			}
		}
	}
	return out
}

func validateExportTemplate(raw json.RawMessage, errs, repaired *[]string) *ExportTemplate {
	m, ok := decodeObject(raw)
	if !ok {
		*errs = append(*errs, KeyExportTemplate+"：必须是对象")
		return nil
	}
	out := &ExportTemplate{Templates: map[string]NoteTemplateEntry{}}
	var src map[string]json.RawMessage
	if tRaw, ok := m["templates"]; ok {
		src, _ = decodeObject(tRaw)
	}
	for _, kind := range []string{"daily", "task", "weekly"} {
		tr, exists := src[kind]
		if !exists || strings.TrimSpace(string(tr)) == "null" {
			continue
		}
		tm, tok := decodeObject(tr)
		var text string
		if !tok || json.Unmarshal(tm["text"], &text) != nil {
			*repaired = append(*repaired, fmt.Sprintf("%s.%s：结构非法，已丢弃", KeyExportTemplate, kind))
			continue
		}
		if len(text) > MaxTemplateLen {
			*repaired = append(*repaired, fmt.Sprintf("%s.%s：超长，已截断", KeyExportTemplate, kind))
			text = strings.ToValidUTF8(text[:MaxTemplateLen], "")
		}
		name := kind
		if v, ok := tm["name"]; ok {
			var n string
			if json.Unmarshal(v, &n) == nil && n != "" {
				if len([]rune(n)) > 60 {
					n = string([]rune(n)[:60])
				}
				name = n
			}
		}
		out.Templates[kind] = NoteTemplateEntry{Name: name, Text: text}
	}
	return out
}

// KeyName says what key holds, for the user.
func KeyName(key string) string {
	switch key, _, _ = strings.Cut(key, "__corrupt_"); key {
	case KeyStateV2, KeyStateV1:
		return "任务"
	case KeyDaily:
		return "重复任务"
	case KeyTimerState, KeyTimerRun:
		return "进行中的专注"
	case KeyTimerStats:
		return "今天的专注统计"
	case KeyTimelineOverrides:
		return "补录与修改"
	case KeyExportTemplate:
		return "笔记模板"
	case KeySeaScene:
		return "海域设置"
	case KeyTimerPrefs, KeyTodoView, KeyApp:
		return "设置"
	}
	if isHistoryKey(key) {
		return "专注记录"
	}
	return "一部分数据"
}

// ValidateBundle validates an entire backup bundle before import.
func ValidateBundle(raw json.RawMessage) BundleValidation {
	res := BundleValidation{
		PerKey:  map[string]json.RawMessage{},
		Corrupt: map[string]json.RawMessage{},
	}
	root, ok := decodeObject(raw)
	if !ok {
		res.Errors = append(res.Errors, "这不是汐的备份文件")
		return res
	}
	dataRaw, hasData := root["data"]
	dataObj, dok := decodeObject(dataRaw)
	if !hasData || !dok {
		res.Errors = append(res.Errors, "这不是汐的备份文件")
		return res
	}
	keys := make([]string, 0, len(dataObj))
	for k := range dataObj {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	for _, k := range keys {
		if !IsValidStoreKey(k) {
			res.Dropped = append(res.Dropped, "非法键名："+fmt.Sprintf("%q", k))
			continue
		}
		if IsCorruptKey(k) {
			res.Corrupt[k] = dataObj[k]
			continue
		}
		vr := ValidateValue(k, dataObj[k])
		for _, r := range vr.Repaired {
			res.Repaired = append(res.Repaired, "导入修复："+r)
		}
		res.Dropped = append(res.Dropped, vr.Dropped...)
		if !vr.OK {
			res.Errors = append(res.Errors, "备份里的"+KeyName(k)+"读不懂，没有导入任何内容")
			res.Details = append(res.Details, vr.Errors...)
			continue
		}
		res.PerKey[k] = vr.Raw
	}
	if len(res.PerKey) == 0 && len(res.Corrupt) == 0 && len(res.Errors) == 0 {
		res.Errors = append(res.Errors, "这个备份是空的")
	}
	var meta ExportBundle
	_ = json.Unmarshal(raw, &meta)
	res.Summary = Summarize(res.PerKey, len(res.Corrupt), meta.ExportedAt, meta.App, meta.Schema)
	res.OK = len(res.Errors) == 0
	return res
}

// Summarize produces non-sensitive counts for UI and logs.
func Summarize(data map[string]json.RawMessage, recoveryCount int, exportedAt, appName string, schema int) *ImportSummary {
	s := &ImportSummary{
		ExportedAt:      exportedAt,
		App:             appName,
		Schema:          schema,
		Keys:            len(data) + recoveryCount,
		RecoveryEntries: recoveryCount,
	}
	var fs FocusState
	if r, ok := data[KeyStateV2]; ok && json.Unmarshal(r, &fs) == nil {
		s.Days = len(fs.Days)
		for _, b := range fs.Days {
			if b != nil {
				s.Tasks += len(b.Tasks)
			}
		}
	} else if r, ok := data[KeyStateV1]; ok && recoveryCount == 0 && json.Unmarshal(r, &fs) == nil {
		s.Days = len(fs.Days)
		for _, b := range fs.Days {
			if b != nil {
				s.Tasks += len(b.Tasks)
			}
		}
	}
	var dc DailyConfig
	if r, ok := data[KeyDaily]; ok && json.Unmarshal(r, &dc) == nil {
		s.DailyTemplates = len(dc.Tasks)
	}
	hist, _ := decodeHistory(data)
	for _, h := range hist {
		if h.Phase == "focus" && h.Result != "abandoned" {
			s.TimerRounds++
			s.TimerMinutes += max(0, h.PlannedMinutes)
		}
	}
	return s
}
