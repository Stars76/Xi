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
	notify  func(title, body string, due []DueAlarm)
	fired   map[string]bool // day/alarm/task, or repeating task
	scanned time.Time       // when Tick last looked, zero before the first time
	ticker  *time.Ticker
	stopCh  chan struct{}
}

func NewAlarmScheduler(st *store.Store, logger *store.Logger, notify func(title, body string, due []DueAlarm), nowFn ...func() time.Time) *AlarmScheduler {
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

// DueAlarm is an alarm that has to be reported, with the time it was set for. On a day that has not begun in
// the app yet, a repeating task isn't there: Task has the ID of its template then.
type DueAlarm struct {
	Task store.Task
	At   time.Time
}

func (a *AlarmScheduler) Tick() {
	a.mu.Lock()
	now := a.now().Local().Round(0) // alarms go by the wall clock, which may be set back
	due := a.dueLocked(now)
	a.mu.Unlock()

	var ringing, late []DueAlarm
	for _, d := range due {
		if a.log != nil {
			a.log.Info("闹钟触发", d.Task.ID, d.At.Format(dateutil.MinuteLayout))
		}
		if now.Sub(d.At) >= alarmLate {
			late = append(late, d)
		} else {
			ringing = append(ringing, d)
		}
	}
	if a.notify == nil {
		return
	}
	if len(late) > 0 {
		title, body := missedAlarms(late, now)
		a.notify(title, body, late)
	}
	if len(ringing) == 1 {
		title := alarmTitle(ringing[0].Task)
		a.notify("⏰ 闹钟："+title, "到点了，该做「"+title+"」了。点开可以稍后再提醒", ringing)
	} else if len(ringing) > 1 {
		a.notify(fmt.Sprintf("⏰ %d 个闹钟到点了", len(ringing)), listAlarms(ringing, now), ringing)
	}
}

// dueLocked returns the alarms that came due since the last call, in the order of their times, and of one
// task the last. The first call, and one after the clock was set back, looks at the current minute only.
func (a *AlarmScheduler) dueLocked(now time.Time) []DueAlarm {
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
	var repeats store.DailyConfig
	a.store.GetJSON(store.KeyDaily, &repeats)
	var carried func(t store.Task, day string) bool // worked out when a task asks for it
	staysBehind := func(t store.Task, day string) bool {
		if t.DailyID == "" {
			return false
		}
		if carried == nil {
			carried = store.CarryOver(days, repeats.Tasks, today)
		}
		return !carried(t, day)
	}

	var due []DueAlarm
	add := func(t store.Task, day, alarm string, at time.Time) {
		id := t.ID
		if t.DailyID != "" {
			id = t.DailyID // of which a day has one task only, and before the day begins none yet
		}
		if key := day + "/" + alarm + "/" + id; !a.fired[key] {
			a.fired[key] = true
			due = append(due, DueAlarm{Task: t, At: at})
		}
	}
	// The repeating tasks of today aren't there yet when the computer wakes up on a new day.
	for _, dt := range repeats.Tasks {
		at, ok := alarmTime(today, dt.Alarm)
		if !ok || at.Before(from) || at.After(now) || !dt.On(today) {
			continue
		}
		b := days[today]
		if b == nil || !b.DismissedDaily[dt.ID] && !slices.ContainsFunc(b.Tasks, func(t store.Task) bool { return t.DailyID == dt.ID }) {
			add(store.Task{ID: dt.ID, DailyID: dt.ID, Title: dt.Title, Alarm: dt.Alarm}, today, dt.Alarm, at)
		}
	}
	for bucketDay, bucket := range days {
		if bucket == nil || bucketDay > today {
			continue
		}
		// Unfinished tasks of earlier days count for today: they move there once the new day begins.
		old := bucketDay < today
		for _, t := range bucket.Tasks {
			if t.ID == "" || t.Alarm == "" || t.Done {
				continue
			}
			if day, clock, ok := strings.Cut(t.Snooze, " "); ok {
				if at, ok := alarmTime(day, clock); ok && !at.Before(from) && !at.After(now) {
					add(t, day, clock, at)
				}
			}
			if old && staysBehind(t, bucketDay) {
				continue
			}
			day := today
			at, ok := alarmTime(day, t.Alarm)
			if ok && at.After(now) && (old || t.RolledFrom != "") {
				// Still to come today, but the task was there yesterday too.
				day = yesterday
				at, ok = alarmTime(day, t.Alarm)
			}
			if ok && !at.Before(from) && !at.After(now) {
				add(t, day, t.Alarm, at)
			}
		}
	}
	slices.SortStableFunc(due, func(x, y DueAlarm) int { return x.At.Compare(y.At) })
	var last []DueAlarm
	for i, d := range due {
		if !slices.ContainsFunc(due[i+1:], func(later DueAlarm) bool { return later.Task.ID == d.Task.ID }) {
			last = append(last, d)
		}
	}
	return last
}

func alarmTime(day, hhmm string) (time.Time, bool) {
	at, err := time.ParseInLocation(dateutil.MinuteLayout, day+" "+hhmm, time.Local)
	return at, err == nil
}

func alarmTitle(t store.Task) string {
	if t.Title == "" {
		return "这件事"
	}
	return t.Title
}

// alarmClock is the time an alarm was set for, with the day if that is not today.
func alarmClock(d DueAlarm, now time.Time) string {
	if dateutil.TodayKey(d.At) != dateutil.TodayKey(now) {
		return "昨天 " + d.At.Format("15:04")
	}
	return d.At.Format("15:04")
}

// listAlarms has a line for each of the first alarms.
func listAlarms(due []DueAlarm, now time.Time) string {
	const show = 3
	var lines []string
	for i, d := range due {
		if i == show {
			lines = append(lines, fmt.Sprintf("还有 %d 个", len(due)-show))
			break
		}
		lines = append(lines, alarmClock(d, now)+" "+alarmTitle(d.Task))
	}
	return strings.Join(lines, "\n")
}

// missedAlarms words the one notification for alarms whose time has passed.
func missedAlarms(late []DueAlarm, now time.Time) (title, body string) {
	if len(late) == 1 {
		name, when := alarmTitle(late[0].Task), alarmClock(late[0], now)
		if !strings.HasPrefix(when, "昨天") {
			when = " " + when
		}
		return "⏰ 错过的闹钟：" + name, "原定" + when + "，该做「" + name + "」了"
	}
	return fmt.Sprintf("⏰ 错过了 %d 个闹钟", len(late)), listAlarms(late, now)
}
