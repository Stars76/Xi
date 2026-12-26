package uiapp

import (
	"fmt"

	"github.com/Stars76/Xi/internal/store"
	"github.com/Stars76/Xi/internal/timer"
)

// The goal of the day: how many minutes of focus it is meant to have, if the user has set one.

// goal returns it, 0 for none.
func (a *App) goal() int { return a.appPrefsSnapshot().GoalMin }

func (a *App) setGoal(minutes int) {
	a.updateAppPrefs(func(ap *store.AppPrefs) { ap.GoalMin = minutes })
}

// ofGoal is that many minutes of a day, next to its goal if it has one.
func (a *App) ofGoal(minutes int) string {
	if goal := a.goal(); goal > 0 {
		return fmt.Sprintf("%d / %d 分钟", minutes, goal)
	}
	return fmt.Sprintf("%d 分钟", minutes)
}

// goalNews is what a round that has just ended means for the goal of the day, "" if nothing. reached tells that
// it was this round that did it.
func (a *App) goalNews(ev *timer.Event) (text string, reached bool) {
	goal := a.goal()
	if goal == 0 || ev.Phase != "focus" || ev.Day != "" && ev.Day != a.Todo.TodayKey() {
		return "", false
	}
	switch before := ev.MinutesToday - ev.Minutes; {
	case ev.MinutesToday < goal:
		return fmt.Sprintf("离今天的目标还差 %d 分钟", goal-ev.MinutesToday), false
	case before < goal:
		return fmt.Sprintf("今天的目标 %d 分钟达成了", goal), true
	}
	return "", false
}
