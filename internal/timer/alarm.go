package timer

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
)

const (
	AlarmScanInterval = 15 * time.Second
	// alarmLate is how long after its time an alarm is reported as missed instead of as due.
	alarmLate = 2 * time.Minute
)

// AlarmScheduler notifies about the HH:MM alarms of unfinished tasks. It looks at everything that came
// due since it last looked, so an alarm that passed while the computer slept is reported on waking.
type AlarmScheduler struct {
	mu      sync.Mutex
	store   *store.Store
	log     *store.Logger
	now     func() time.Time
	notify  func(title, body string)
	fired   map[string]bool // day/alarm/task
	scanned time.Time       // when Tick last looked, zero before the first time
	ticker  *time.Ticker
	stopCh  chan struct{}
}

func NewAlarmScheduler(st *store.Store, logger *store.Logger, notify func(title, body string), nowFn ...func() time.Time) *AlarmScheduler {
	nf := time.Now
	if len(nowFn) > 0 && nowFn[0] != nil {
		nf = nowFn[0]
	}
	return &AlarmScheduler{
		store:  st,
		log:    logger,
		now:    nf,
		notify: notify,
		fired:  map[string]bool{},
	}
}

func (a *AlarmScheduler) Start() {
	a.mu.Lock()
	if a.ticker != nil {
		a.mu.Unlock()
		return
	}
	a.scanned = time.Time{}
	a.fired = map[string]bool{}
	a.ticker = time.NewTicker(AlarmScanInterval)
	a.stopCh = make(chan struct{})
	t := a.ticker
	stop := a.stopCh
	a.mu.Unlock()

	a.Tick()
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				a.Tick()
			}
		}
	}()
}

func (a *AlarmScheduler) Stop() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stopCh != nil {
		close(a.stopCh)
		a.stopCh = nil
	}
	if a.ticker != nil {
		a.ticker.Stop()
		a.ticker = nil
	}
}

// dueAlarm is an alarm that has to be reported, with the time it was set for.
type dueAlarm struct {
	task store.Task
	at   time.Time
}

func (a *AlarmScheduler) Tick() {
	a.mu.Lock()
	now := a.now().Local().Round(0) // alarms go by the wall clock, which may be set back
	due := a.dueLocked(now)
	a.mu.Unlock()

	var late []dueAlarm
	for _, d := range due {
		if a.log != nil {
			a.log.Info("闹钟触发", d.task.ID, d.at.Format("2006-01-02 15:04"))
		}
		if now.Sub(d.at) >= alarmLate {
			late = append(late, d)
		} else if title := alarmTitle(d.task); a.notify != nil {
			a.notify("⏰ 闹钟："+title, "到点了，该做「"+title+"」了")
		}
	}
	if len(late) > 0 && a.notify != nil {
		a.notify(missedAlarms(late, now))
	}
}

// dueLocked returns the alarms that came due since the last call, in the order of their times. The
// first call, and one after the clock was set back, looks at the current minute only.
func (a *AlarmScheduler) dueLocked(now time.Time) []dueAlarm {
	from := a.scanned
	if from.IsZero() || now.Before(from) {
		from = now
	}
	from = from.Truncate(time.Minute)
	a.scanned = now

	today := dateutil.TodayKey(now)
	yesterday := dateutil.ShiftDay(today, -1)
	maps.DeleteFunc(a.fired, func(key string, _ bool) bool {
		day := key[:len(today)]
		return day < yesterday || day > today // ahead of today once the clock is set back
	})

	days := a.store.Tasks().Days
	var carried func(t store.Task, day string) bool // worked out when a task asks for it
	staysBehind := func(t store.Task, day string) bool {
		if t.DailyID == "" {
			return false
		}
		if carried == nil {
			var repeats store.DailyConfig
			a.store.GetJSON(store.KeyDaily, &repeats)
			carried = store.CarryOver(days, repeats.Tasks, today)
		}
		return !carried(t, day)
	}

	var due []dueAlarm
	for bucketDay, bucket := range days {
		if bucket == nil || bucketDay > today {
			continue
		}
		// Unfinished tasks of earlier days count for today: they move there once the new day begins.
		old := bucketDay < today
		for _, t := range bucket.Tasks {
			if t.ID == "" || t.Alarm == "" || t.Done || (old && staysBehind(t, bucketDay)) {
				continue
			}
			day := today
			at, ok := alarmTime(day, t.Alarm)
			if ok && at.After(now) && (old || t.RolledFrom != "") {
				// Still to come today, but the task was there yesterday too.
				day = yesterday
				at, ok = alarmTime(day, t.Alarm)
			}
			key := day + "/" + t.Alarm + "/" + t.ID
			if !ok || at.Before(from) || at.After(now) || a.fired[key] {
				continue
			}
			a.fired[key] = true
			due = append(due, dueAlarm{task: t, at: at})
		}
	}
	slices.SortFunc(due, func(x, y dueAlarm) int { return x.at.Compare(y.at) })
	return due
}

func alarmTime(day, hhmm string) (time.Time, bool) {
	at, err := time.ParseInLocation("2006-01-02 15:04", day+" "+hhmm, time.Local)
	return at, err == nil
}

func alarmTitle(t store.Task) string {
	if t.Title == "" {
		return "这件事"
	}
	return t.Title
}

// missedAlarms words the one notification for alarms whose time has passed.
func missedAlarms(late []dueAlarm, now time.Time) (title, body string) {
	yesterday := func(d dueAlarm) bool { return dateutil.TodayKey(d.at) != dateutil.TodayKey(now) }
	if len(late) == 1 {
		layout := "原定 15:04"
		if yesterday(late[0]) {
			layout = "原定昨天 15:04"
		}
		name := alarmTitle(late[0].task)
		return "⏰ 错过的闹钟：" + name, late[0].at.Format(layout) + "，该做「" + name + "」了"
	}
	const show = 3
	var lines []string
	for i, d := range late {
		if i == show {
			lines = append(lines, fmt.Sprintf("还有 %d 个", len(late)-show))
			break
		}
		layout := "15:04 "
		if yesterday(d) {
			layout = "昨天 15:04 "
		}
		lines = append(lines, d.at.Format(layout)+alarmTitle(d.task))
	}
	return fmt.Sprintf("⏰ 错过了 %d 个闹钟", len(late)), strings.Join(lines, "\n")
}
