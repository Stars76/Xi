package dateutil

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Phrase is what a task says that was typed in one line, "明天下午3点交周报": what to do, and when.
type Phrase struct {
	Title  string
	Day    string  // the day it is for, or "" if it names none
	Repeat *Repeat // when it comes back, or nil
	Alarm  string  // the time to remind of it, HH:MM, or ""
}

// Words says whether the line had anything about a time.
func (p Phrase) Words() bool { return p.Day != "" || p.Repeat != nil || p.Alarm != "" }

const (
	number  = `(\d{1,2}|[一二两三四五六七八九十]{1,3})`
	week    = `(?:周|星期|礼拜)`
	weekday = `[一二三四五六日天]`
	dayPart = `(凌晨|清晨|早上|早晨|上午|中午|下午|傍晚|晚上|夜里)`
	minutes = `(半钟?|一刻|三刻|整|钟|\d{2}分?|零[\d一二三四五六七八九]分?|[\d一二三四五六七八九]分|[一二三四五]?十[一二三四五六七八九]?分?)`
	after   = `(?:之后|以后|后)`
)

// What a line can say about a time. A line says each kind of thing once.
const (
	aDay = iota
	aRepeat
	aTime
)

// saying is one way to say when. It stands before what there is to do, or after it.
type saying struct {
	kind        int
	first, last *regexp.Regexp
	apart       bool   // only with a space beside it: it can be the beginning of a word
	not         string // it means something else before one of these
	read        func(r *phraseReader, m []string) bool
}

func say(kind int, pattern, not string, read func(r *phraseReader, m []string) bool) saying {
	return saying{kind, regexp.MustCompile(`^(?:` + pattern + `)`), regexp.MustCompile(`\s(?:` + pattern + `)$`), false, not, read}
}

func (s saying) spaced() saying { s.apart = true; return s }

// closeBy is for what cannot be taken for a part of the title, even without a space before it.
func (s saying) closeBy() saying {
	s.last = regexp.MustCompile(strings.TrimPrefix(s.last.String(), `\s`))
	return s
}

const (
	notDay  = "的前之以到至~-—–和与及、/起"
	notTime = "的前后之以左多到至~～-—–/:0123456789钟"
	counted = "次遍回趟篇本个封章节场顿件条张部集首幅页题份只项天小" // 每周三次 is not on Wednesdays
)

func inDays(n int) func(*phraseReader, []string) bool {
	return func(r *phraseReader, _ []string) bool { return r.day(ShiftDay(r.today, n)) }
}

var sayings = []saying{
	say(aRepeat, `每天(?:都要?)?`, "的", func(r *phraseReader, _ []string) bool { return r.repeat(Repeat{}) }),
	say(aRepeat, `每日`, "", func(r *phraseReader, _ []string) bool { return r.repeat(Repeat{}) }).spaced(),
	say(aRepeat, `每个?工作日`, "的", func(r *phraseReader, _ []string) bool { return r.repeat(Repeat{Weekdays: []int{1, 2, 3, 4, 5}}) }),
	say(aRepeat, `工作日`, "", func(r *phraseReader, _ []string) bool { return r.repeat(Repeat{Weekdays: []int{1, 2, 3, 4, 5}}) }).spaced(),
	say(aRepeat, `每个?周末`, "的", func(r *phraseReader, _ []string) bool { return r.repeat(Repeat{Weekdays: []int{6, 7}}) }),
	say(aRepeat, `每个?`+week+`(`+weekday+`)(?:到|至|-|~|—|–)`+week+`?(`+weekday+`)`, "的", func(r *phraseReader, m []string) bool {
		var days []int
		from, to := weekdayOf(m[1]), weekdayOf(m[2])
		if to < from {
			to += 7 // over the weekend
		}
		for d := from; d <= to; d++ {
			days = append(days, (d-1)%7+1)
		}
		return len(days) > 1 && r.repeat(Repeat{Weekdays: days})
	}),
	say(aRepeat, `每个?`+week+`(`+weekday+`(?:[、,，和及/]?`+week+weekday+`|[、,，和及/]?[一二三四五六日])*)`, "的"+counted, func(r *phraseReader, m []string) bool {
		var days []int
		for _, w := range m[1] {
			if d := weekdayOf(string(w)); d > 0 {
				days = append(days, d)
			}
		}
		return r.repeat(Repeat{Weekdays: days})
	}),
	say(aRepeat, `每个?`+week+`一次`, "的", func(r *phraseReader, _ []string) bool { return r.repeat(Repeat{Weekdays: []int{Weekday(r.today)}}) }),
	say(aRepeat, `每个?月(?:底|末|最后一天)`, "的", func(r *phraseReader, _ []string) bool { return r.repeat(Repeat{MonthDay: 31}) }),
	say(aRepeat, `每个?月的?`+number+`[日号]`, notDay, func(r *phraseReader, m []string) bool {
		n := numeral(m[1])
		return n >= 1 && n <= 31 && r.repeat(Repeat{MonthDay: n})
	}),

	say(aDay, `今[天日]`, notDay, inDays(0)),
	say(aDay, `明[天日]`, notDay, inDays(1)),
	say(aDay, `大后天`, notDay, inDays(3)),
	say(aDay, `后天`, notDay, inDays(2)),
	say(aDay, `(?:以后(?:再说)?|有空(?:再)?|改天)`, "", func(r *phraseReader, _ []string) bool { return r.day(Someday) }).spaced(),
	say(aDay, number+`\s?天`+after, "的", func(r *phraseReader, m []string) bool { return r.day(ShiftDay(r.today, numeral(m[1]))) }),
	say(aDay, number+`\s?(?:周|个?星期|个?礼拜)`+after, "的", func(r *phraseReader, m []string) bool { return r.day(ShiftDay(r.today, 7*numeral(m[1]))) }),
	say(aDay, `半个月`+after, "的", inDays(15)),
	say(aDay, number+`\s?个月`+after, "的", func(r *phraseReader, m []string) bool {
		t, _ := ParseKey(r.today)
		first := time.Date(t.Year(), t.Month()+time.Month(numeral(m[1])), 1, 12, 0, 0, 0, time.UTC)
		return r.date(first.Year(), int(first.Month()), min(t.Day(), daysIn(first.Year(), first.Month())))
	}),
	say(aDay, `([这本])?个?`+week+`(`+weekday+`)`, notDay+"周星礼", func(r *phraseReader, m []string) bool {
		ahead := weekdayOf(m[2]) - Weekday(r.today)
		if ahead < 0 && m[1] == "" {
			ahead += 7
		}
		return ahead >= 0 && r.day(ShiftDay(r.today, ahead))
	}),
	say(aDay, `下个?`+week+`(`+weekday+`)?`, notDay+"末周星礼", func(r *phraseReader, m []string) bool {
		return r.day(ShiftDay(r.today, 7+max(1, weekdayOf(m[1]))-Weekday(r.today)))
	}),
	say(aDay, `([这本下])?个?周末`, notDay, func(r *phraseReader, m []string) bool {
		ahead := max(0, 6-Weekday(r.today)) // on a Sunday that is today
		if m[1] == "下" {
			ahead = 13 - Weekday(r.today)
		}
		return r.day(ShiftDay(r.today, ahead))
	}),
	say(aDay, `(?:本|这个?)?月[底末]`, notDay, func(r *phraseReader, _ []string) bool { return r.day(Repeat{MonthDay: 31}.Next(r.today)) }),
	say(aDay, `下个?月(\d{1,2})[日号]`, notDay, func(r *phraseReader, m []string) bool {
		t, _ := ParseKey(r.today)
		next := time.Date(t.Year(), t.Month()+1, 1, 12, 0, 0, 0, time.UTC)
		return r.date(next.Year(), int(next.Month()), atoi(m[1]))
	}),
	say(aDay, `(\d{4})(?:年|-|/|\.)(\d{1,2})(?:月|-|/|\.)(\d{1,2})[日号]?`, notDay+"0123456789", func(r *phraseReader, m []string) bool {
		return r.date(atoi(m[1]), atoi(m[2]), atoi(m[3]))
	}),
	say(aDay, `(\d{1,2})月(\d{1,2})[日号]?`, notDay+"0123456789", func(r *phraseReader, m []string) bool { return r.monthDay(atoi(m[1]), atoi(m[2])) }),
	say(aDay, `(\d{1,2})[日号]`, "", func(r *phraseReader, m []string) bool {
		n := atoi(m[1])
		return n >= 1 && n <= 31 && r.day(Repeat{MonthDay: n}.Next(r.today))
	}).spaced(),

	say(aTime, dayPart+`?\s?(\d{1,2}):(\d{2})`, notTime, func(r *phraseReader, m []string) bool { return r.time(m[1], atoi(m[2]), atoi(m[3]), false) }).closeBy(),
	say(aTime, dayPart+`\s?`+number+`点`+minutes+`?`, notTime, func(r *phraseReader, m []string) bool {
		return r.time(m[1], numeral(m[2]), minuteOf(m[3]), true)
	}).closeBy(),
	say(aTime, number+`点`+minutes+`?`, notTime, func(r *phraseReader, m []string) bool {
		if m[2] == "" && m[1][0] > '9' && !r.said[aDay] && !r.said[aRepeat] {
			return false // 三点 can be three points
		}
		return r.time("", numeral(m[1]), minuteOf(m[2]), true)
	}),
}

// shortDays are the words for a day that take the part of it along. They mean the two said one by one.
var shortDays = regexp.MustCompile(`(^|\s)([明每])([早晚])上?`)

// tonight is said of today only where a time follows. Without one it is a part of the title.
var tonight = regexp.MustCompile(`(^|\s)今([早晚])上?(\s?(?:\d{1,2}:\d{2}|` + number + `点))`)

type phraseReader struct {
	now   time.Time
	today string
	list  string // the day it is for if it names none, or ""
	out   Phrase
	said  [3]bool
	// The time as it was said. What it means can depend on the day, which may come later in the line.
	part         string
	hour, minute int
	spoken       bool // "3点", and not "3:00"
}

// ReadPhrase takes the words for the day, for how it comes back and for the time off the beginning and the
// end of a task as it was typed. The title is as it was where there are none, or where nothing else is.
// The task is for day if it names none itself, or for no day in particular if that is "".
func ReadPhrase(typed, day string, now time.Time) Phrase {
	typed = strings.TrimSpace(typed)
	plain := Phrase{Title: typed}
	r := &phraseReader{now: now, today: TodayKey(now), list: day}

	// The words are looked for in half, which is rest rune for rune, with the digits as they should be.
	rest := tonight.ReplaceAllString(shortDays.ReplaceAllString(typed, "${1}${2}天${3}上"), "${1}今天${2}上${3}")
	half := strings.ReplaceAll(halfWidth.Replace(rest), "　", " ")
	for {
		n, first := r.next(half)
		if n == 0 {
			break
		}
		runes, halves := []rune(rest), []rune(half)
		from, to := n, len(runes)
		if !first {
			from, to = 0, len(runes)-n
		}
		for from < to && between(halves[from]) {
			from++
		}
		for from < to && between(halves[to-1]) {
			to--
		}
		if from == to {
			return plain
		}
		rest, half = string(runes[from:to]), string(halves[from:to])
	}
	if !r.said[aDay] && !r.said[aRepeat] && !r.said[aTime] || r.said[aTime] && !r.settle() {
		return plain
	}
	r.out.Title = rest
	return r.out
}

// ReadTime reads a time of day however it is typed: "16:30", "930", "下午四点半". It is for a task of day, or of
// no day in particular for "".
func ReadTime(typed, day string, now time.Time) (hhmm string, ok bool) {
	if hhmm, ok := NormalizeAlarm(typed); ok {
		return hhmm, true
	}
	const title = "事"
	p := ReadPhrase(title+" "+typed, day, now)
	return p.Alarm, p.Alarm != "" && p.Title == title && p.Day == "" && p.Repeat == nil
}

// between reports whether r can stand between the words for a time and the title.
func between(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(",，、;；", r) }

// pointing is what 点 can begin after a weekday where it does not end an hour: 每周一三点名.
var pointing = regexp.MustCompile(`^点(?:[名餐菜货灯香赞]|外卖|奶茶|咖啡)`)

// begins looks for the saying at the beginning of s. Of the days of the week the last is left to the time if it
// is the hour: 每周五五点, 每周一、三点.
func (w saying) begins(s string) []string {
	m := w.first.FindStringSubmatch(s)
	if m == nil || w.kind != aRepeat || !strings.HasPrefix(s[len(m[0]):], "点") || pointing.MatchString(s[len(m[0]):]) {
		return m
	}
	_, hour := utf8.DecodeLastRuneInString(m[0])
	if days := w.first.FindStringSubmatch(strings.TrimRight(m[0][:len(m[0])-hour], "、,，和及/")); days != nil {
		return days
	}
	return m
}

// next finds something said about a time at the beginning of s, or else at its end, and returns how many
// runes that is.
func (r *phraseReader) next(s string) (n int, first bool) {
	for _, w := range sayings {
		if r.said[w.kind] || w.kind != aTime && (r.said[aDay] || r.said[aRepeat]) {
			continue
		}
		if m := w.begins(s); m != nil {
			after, _ := utf8.DecodeRuneInString(s[len(m[0]):])
			tail, _ := utf8.DecodeRuneInString(strings.TrimSpace(s[len(m[0]):]))
			if !(w.apart && !unicode.IsSpace(after)) && !strings.ContainsRune(w.not, tail) && w.read(r, m) {
				r.said[w.kind] = true
				return utf8.RuneCountInString(m[0]), true
			}
		}
		if m := w.last.FindStringSubmatch(s); m != nil {
			before, _ := utf8.DecodeLastRuneInString(strings.TrimSpace(s[:len(s)-len(m[0])]))
			if !strings.ContainsRune("到至~～-—–和与及、/从:0123456789", before) && w.read(r, m) {
				r.said[w.kind] = true
				return utf8.RuneCountInString(m[0]), false
			}
		}
	}
	return 0, false
}

func (r *phraseReader) day(key string) bool {
	r.out.Day = key
	return true
}

func (r *phraseReader) date(y, m, d int) bool {
	key := NormalizeKey(fmt.Sprintf("%04d-%d-%d", y, m, d))
	return key >= r.today && r.day(key)
}

// monthDay is for a date without the year: this year's, or the next one's when that has gone by.
func (r *phraseReader) monthDay(m, d int) bool {
	t, _ := ParseKey(r.today)
	return r.date(t.Year(), m, d) || r.date(t.Year()+1, m, d)
}

func (r *phraseReader) repeat(on Repeat) bool {
	on = on.Tidy()
	r.out.Repeat = &on
	return true
}

func (r *phraseReader) time(part string, hour, minute int, spoken bool) bool {
	if hour > 23 || minute > 59 {
		return false
	}
	r.part, r.hour, r.minute, r.spoken = part, hour, minute, spoken
	return true
}

// settle works out the time of day that was said.
func (r *phraseReader) settle() bool {
	h := r.hour
	switch r.part {
	case "中午":
		if h < 11 {
			h += 12
		}
	case "下午", "傍晚":
		if h < 12 {
			h += 12
		}
	case "晚上", "夜里":
		if h < 5 || h == 12 {
			return false // of the next day, by the calendar
		}
		if h < 12 {
			h += 12
		}
	case "":
		// People say the hours of the day by twelve: four is in the afternoon, and nine in the evening if that
		// is still to come today while nine in the morning has gone by.
		today := cmp.Or(r.out.Day, r.list) == r.today && r.out.Repeat == nil
		now := r.now.Hour()*60 + r.now.Minute() - r.minute
		if r.spoken && h >= 1 && (h <= 4 || h < 12 && today && h*60 <= now && now < (h+12)*60) {
			h += 12
		}
	}
	if h > 23 {
		return false
	}
	r.out.Alarm = fmt.Sprintf("%02d:%02d", h, r.minute)
	return true
}

func weekdayOf(s string) int {
	if s == "天" {
		return 7
	}
	i := strings.Index("一二三四五六日", s)
	if s == "" || i < 0 {
		return 0
	}
	return i/len("一") + 1
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// numeral reads a number up to 99 in digits or as it is written in Chinese.
func numeral(s string) int {
	if s == "" || s[0] <= '9' {
		return atoi(s)
	}
	n := 0
	for _, r := range s {
		switch d := strings.Index("一二三四五六七八九", string(r)); {
		case r == '十':
			n = max(n, 1) * 10
		case r == '两':
			n += 2
		default:
			n += d/len("一") + 1
		}
	}
	return n
}

func minuteOf(s string) int {
	switch s {
	case "", "整", "钟":
		return 0
	case "半", "半钟":
		return 30
	case "一刻":
		return 15
	case "三刻":
		return 45
	}
	return numeral(strings.TrimPrefix(strings.TrimSuffix(s, "分"), "零"))
}
