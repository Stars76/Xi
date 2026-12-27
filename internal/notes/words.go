package notes

import (
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
)

// Word is something that a template of a kind can have filled in: a value, or lines that come once for each
// round or task.
type Word struct {
	What string // it is
	Text string // to put into the template for it
}

func value(name, what string) Word { return Word{what, "{{" + name + "}}"} }

func each(list, what, line string) Word {
	return Word{what, "{{#" + list + "}}" + line + "\n{{/" + list + "}}"}
}

// Words returns what a template of kind can use.
func Words(kind string) []Word {
	switch kind {
	case "daily":
		return []Word{
			value("date_cn", "日期"), value("date", "日期（数字）"), value("weekday", "星期"),
			value("focus_minutes", "专注分钟"), value("focus_rounds", "专注轮数"),
			value("tasks_done_count", "完成任务数"), value("tasks_total_count", "全部任务数"),
			each("timeline", "每段时间", "- `{{start}}–{{end}}` {{title}}（{{minutes}} 分钟）"),
			each("tasks_done", "每件完成的任务", "- [x] {{title}}（{{minutes}} 分钟）"),
		}
	case "task":
		return []Word{
			value("task_title", "任务标题"), value("date_cn", "日期"), value("date", "日期（数字）"),
			value("task_minutes", "累计专注分钟"), value("focus_minutes", "当天专注分钟"), value("focus_rounds", "当天专注轮数"),
			each("timeline", "每段时间", "- `{{start}}–{{end}}` {{minutes}} 分钟"),
		}
	case "weekly":
		return []Word{
			value("week_since", "从哪天"), value("week_until", "到哪天"),
			value("focus_minutes", "专注分钟"), value("focus_rounds", "专注轮数"), value("tasks_done_count", "完成任务数"),
			value("streak", "连续天数"), value("peak_range", "最常专注的时段"),
			each("tasks_done", "每件完成的任务", "- [x] {{title}}（{{minutes}} 分钟）"),
		}
	}
	return nil
}

// Preview is what a template of kind makes of today, of the task focused on last, or of the week.
func Preview(st *store.Store, kind, text string, now time.Time) string {
	if text == "" {
		return ""
	}
	req := BuildRequest{Kind: kind, Day: dateutil.TodayKey(now), TemplateText: text}
	if kind == "task" {
		history := st.History()
		for i := len(history) - 1; i >= 0 && req.TaskID == ""; i-- {
			if h := history[i]; h.Phase == "focus" && h.Result != "abandoned" && h.TaskTitle != "" {
				req.TaskID, req.TaskDay = h.TaskID, h.Day
			}
		}
	}
	if res := BuildNote(st, req, now); res.OK {
		return res.Text
	}
	return Render(text, RenderData{ // no task has been focused on yet
		Vars: map[string]string{"task_title": "示例任务", "date": req.Day, "date_cn": dateutil.DayLabel(req.Day, now.Year()),
			"task_minutes": "50", "focus_minutes": "50", "focus_rounds": "2"},
		Lists: map[string][]map[string]string{"timeline": {
			{"start": "09:00", "end": "09:25", "title": "示例任务", "minutes": "25"},
			{"start": "09:30", "end": "09:55", "title": "示例任务", "minutes": "25"},
		}},
	})
}
