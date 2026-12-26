package uiapp

import (
	"fmt"
	"strings"
	"time"

	"github.com/Stars76/Xi/internal/store"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/Stars76/Xi/internal/weather"
	"github.com/egoist/mygo/ui"
)

var builtInFlowPresets = []store.FlowPreset{
	{Name: "晴海", Theme: "light", WeatherMode: "clear", FocusMin: 25, AmbientOn: true, AmbientVolume: 0.42},
	{Name: "雨夜", Theme: "dark", WeatherMode: "rain", FocusMin: 45, AmbientOn: true, AmbientVolume: 0.48},
	{Name: "雷暴", Theme: "dark", WeatherMode: "storm", FocusMin: 45, AmbientOn: true, AmbientVolume: 0.52},
}

const (
	myPreset     = "我的预设"
	weatherStale = 3 * time.Hour // how old the live weather can be before the app says so
	previewTime  = 5 * time.Second
)

func ambientSoundLabel(w string) string {
	switch w {
	case "rain":
		return "细雨"
	case "storm":
		return "雷雨"
	case "snow", "fog":
		return "微风"
	default:
		return "海浪"
	}
}

// presetWords lists what a preset changes: all of it at once, of which its name says little.
func presetWords(pr store.FlowPreset) string {
	words := []string{map[string]string{"light": "浅色", "dark": "深色", "system": "跟随系统"}[pr.Theme], weather.WeatherLabel(pr.WeatherMode)}
	if pr.WeatherMode == "live" {
		words[1] = "实况天气"
	}
	if pr.FocusMin > 0 {
		words = append(words, fmt.Sprintf("专注 %d 分钟", pr.FocusMin))
	}
	if pr.AmbientOn {
		words = append(words, "环境音开")
	} else {
		words = append(words, "环境音关")
	}
	return strings.Trim(strings.Join(words, " · "), " ·")
}

// currentPreset is what the app is set to now, as a preset.
func (a *App) currentPreset(name string) store.FlowPreset {
	sc, snap := a.seaSceneSnapshot(), a.Timer.Snapshot()
	return store.FlowPreset{
		Name: name, Theme: snap.Prefs.Theme, WeatherMode: sc.WeatherMode, FocusMin: max(1, (snap.Phases.Focus+30)/60),
		AmbientOn: sc.AmbientOn, AmbientVolume: sc.AmbientVolume,
	}
}

// applyFlowPreset sets the app to a preset. The length of the focus stays while a round is in progress.
func (a *App) applyFlowPreset(pr store.FlowPreset) {
	if pr.Theme != "" {
		a.Timer.SetPrefs(timer.PrefsPatch{Theme: &pr.Theme})
	}
	if pr.FocusMin >= 1 && pr.FocusMin <= store.MaxPhaseMin && a.Timer.Snapshot().Timer.Idle {
		a.Timer.Command("setDuration", timer.CmdPayload{Sec: pr.FocusMin * 60})
	}
	a.updateSeaScene(func(sc *store.SeaSceneConfig) {
		if pr.WeatherMode != "" {
			sc.WeatherMode = pr.WeatherMode
		}
		sc.AmbientOn = pr.AmbientOn
		if pr.AmbientVolume > 0 && pr.AmbientVolume <= 1 {
			sc.AmbientVolume = pr.AmbientVolume
		}
	})
}

// liveWeather says what the weather in the user's city is, and how old that is when it is no longer new.
// The name is that of the weather itself: the sea has a scene for some kinds only.
func liveWeather(sc store.SeaSceneConfig, now time.Time) string {
	if sc.LiveWeather == "" {
		return ""
	}
	text := weather.WeatherLabel(sc.LiveWeather)
	if weather.MapWMOCode(sc.LiveCode) == sc.LiveWeather {
		text = weather.Sky(sc.LiveCode)
	}
	if sc.LiveTempC != nil {
		text += " " + formatTemp(*sc.LiveTempC)
	}
	if at, err := time.Parse(time.RFC3339, sc.LiveUpdatedAt); err == nil && now.Sub(at) >= weatherStale {
		if hours := int(now.Sub(at).Hours()); hours < 48 {
			text += fmt.Sprintf("（%d 小时前）", hours)
		} else {
			text += fmt.Sprintf("（%d 天前）", hours/24)
		}
	}
	return text
}

// sceneBadge is the weather on the button that opens the dialog of the scene.
func sceneBadge(sc store.SeaSceneConfig, now time.Time) string {
	if sc.WeatherMode != "live" {
		return weather.WeatherLabel(sc.WeatherMode)
	}
	if text := liveWeather(sc, now); text != "" {
		return text
	}
	return "实况"
}

// renderSeaSceneModal is the dialog of the scene: presets, the weather, the sound, the light, and the album
// of what has come by.
func (a *App) renderSeaSceneModal(c *ui.Context, p Palette) {
	if !a.sceneModalOpen {
		return
	}
	sc := a.seaSceneSnapshot()
	dialog(c, "海域场景", &a.sceneModalOpen, false, p, func(panel ui.Element) {
		_, winH := c.Size()
		panel.Width(540).MaxHeight(min(700, winH-32)).Padding(16, 18)
		dialogTitle(c, "海域场景", p, func() { a.sceneModalOpen = false })
		ui.Scroll(c.Key("sea-scene-scroll")).Shrink(1).MinHeight(0).Gap(12).Padding(0, 10, 0, 0).Children(func() {
			for i, part := range []func(*ui.Context, store.SeaSceneConfig, Palette){
				a.renderScenePresets, a.renderSceneWeather, a.renderSceneSound, a.renderSceneSwitches, a.renderSceneAlbum} {
				if i > 0 {
					hairline(c, p.Line).FillWidth()
				}
				ui.Column(c).FillWidth().Gap(7).Children(func() { part(c, sc, p) })
			}
		})
		ui.Row(c).FillWidth().Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
			random := ui.Button(c, "随机召唤").Height(32).Padding(0, 14).Radius(9).FontSize(12).Disabled(a.seaIsStill(c))
			if random.Clicked() {
				a.summonEncounter("")
				a.sceneModalOpen = false
			}
			ui.Spacer(c)
			if primaryBtn(c, "完成", 13, p).Padding(0, 18).Clicked() {
				a.sceneModalOpen = false
			}
		})
	})
}

// seaIsStill reports whether nothing comes by on the sea, as its motion is off or it is drawn for contrast.
func (a *App) seaIsStill(c *ui.Context) bool {
	return a.Timer.Prefs().Motion == "off" || c.Preferences().ReduceMotion || a.highContrast(c)
}

func (a *App) renderScenePresets(c *ui.Context, sc store.SeaSceneConfig, p Palette) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, "场景预设").FontSize(13).FontWeight(700).TextColor(p.Navy).Grow(1)
		if outlineBtn(c, "保存当前", 11, p).Height(24).Padding(0, 9).Radius(999).Label("保存当前为我的预设").Clicked() {
			before, now := sc.CustomPreset, a.currentPreset(myPreset)
			a.updateSeaScene(func(sc *store.SeaSceneConfig) { sc.CustomPreset = &now })
			msg := "已保存「" + myPreset + "」"
			if before != nil {
				msg = "已更新「" + myPreset + "」"
			}
			a.undoable(c, msg, func() {
				a.updateSeaScene(func(sc *store.SeaSceneConfig) { sc.CustomPreset = before })
			})
		}
	})

	presets := builtInFlowPresets
	if sc.CustomPreset != nil {
		presets = append(presets[:len(presets):len(presets)], *sc.CustomPreset)
	}
	ui.Grid(c).Columns(len(presets)).Gap(6).FillWidth().Children(func() {
		for i, pr := range presets {
			label := weather.WeatherLabel(pr.WeatherMode)
			if pr.WeatherMode == "live" {
				label = "实况"
			}
			b := ui.ButtonBase(c.Key(fmt.Sprintf("preset-%d-%s", i, pr.Name))).Padding(7, 8).Radius(10).
				Background(p.Surface).Border(1, p.Line).Transition(colorFadeFast).
				Label("预设 " + pr.Name).Tooltip(presetWords(pr))
			if b.Hovered() {
				b.Background(p.AccentSoft).Border(1, p.Blue)
			}
			b.Children(func() {
				ui.Column(c).Center().Gap(2).Children(func() {
					ui.Text(c, pr.Name).FontSize(13).FontWeight(700).TextColor(p.Navy).SingleLine()
					ui.Textf(c, "%s · %d 分", label, pr.FocusMin).FontSize(11).TextColor(p.Ink3).SingleLine()
				})
			})
			if b.Clicked() {
				before := a.currentPreset("")
				a.applyFlowPreset(pr)
				a.undoable(c, "已换成「"+pr.Name+"」："+presetWords(a.currentPreset("")), func() { a.applyFlowPreset(before) })
			}
		}
	})
}

func (a *App) renderSceneWeather(c *ui.Context, sc store.SeaSceneConfig, p Palette) {
	ui.Text(c, "天气").FontSize(13).FontWeight(700).TextColor(p.Navy)
	ui.Grid(c).Columns(6).Gap(5).FillWidth().Children(func() {
		for _, mode := range []string{"clear", "rain", "snow", "storm", "fog", "live"} {
			label := weather.WeatherLabel(mode)
			if mode == "live" {
				label = "实况"
			}
			on := sc.WeatherMode == mode
			b := ui.ButtonBase(c.Key("wopt-"+mode)).Height(30).Radius(8).Center().
				Background(p.Surface).Border(1, p.Line).Transition(colorFadeFast).Label("天气 " + label).Checked(on)
			ink, weight := p.Ink2, 600
			if on {
				b.Background(p.AccentSoft).Border(1.5, p.Blue)
				ink, weight = p.BlueDeep, 700
			} else if b.Hovered() {
				b.Border(1, p.Blue)
			}
			b.Children(func() {
				ui.Text(c, label).FontSize(12).FontWeight(weight).TextColor(ink).SingleLine()
			})
			if b.Clicked() {
				a.updateSeaScene(func(sc *store.SeaSceneConfig) { sc.WeatherMode = mode })
				if mode == "live" && strings.TrimSpace(a.sceneCityDraft) != "" {
					a.syncLiveWeatherAsync(a.sceneCityDraft, false, false)
				}
			}
		}
	})
	if sc.WeatherMode != "live" {
		return
	}

	a.mu.Lock()
	busy, failed := a.sceneSyncBusy, a.sceneSyncErr
	a.mu.Unlock()
	ui.Column(c).FillWidth().Padding(9, 11).Radius(10).Background(p.Surface).Border(1, p.LineSoft).Gap(6).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			in := ui.TextInput(c.Key("scene-city-in"), &a.sceneCityDraft).
				Height(30).FontSize(13).Placeholder("输入城市名（如：杭州、北京）").Grow(1).Label("天气城市")
			label := "同步"
			if busy {
				label = "同步中…"
			}
			sync := primaryBtn(c, label, 12, p).Height(30).Padding(0, 12).Disabled(busy)
			if in.Submitted() || sync.Clicked() {
				a.syncLiveWeatherAsync(a.sceneCityDraft, true, false)
			}
		})
		switch now := liveWeather(sc, a.now()); {
		case failed != "":
			ui.Text(c, failed).FontSize(11).TextColor(p.Danger)
		case sc.ResolvedCity != "" && now != "":
			ui.Text(c, sc.ResolvedCity+" · "+now).FontSize(12).FontWeight(600).TextColor(p.BlueDeep)
		default:
			ui.Text(c, "同步会把城市名发给 Open-Meteo 查询天气，之后每 45 分钟更新一次。").FontSize(11).TextColor(p.Ink3)
		}
	})
}

func (a *App) renderSceneSound(c *ui.Context, sc store.SeaSceneConfig, p Palette) {
	sky := a.effectiveWeather()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "环境音").FontSize(13).FontWeight(700).TextColor(p.Navy)
				badgeChip(c, ambientSoundLabel(sky), p.AccentSoft, p.BlueDeep, ui.Transparent)
			})
			ui.Text(c, "专注计时中自动播放").FontSize(11).TextColor(p.Ink3)
		})
		on := sc.AmbientOn
		if ui.Switch(c.Key("sc-ambient-on"), &on).Label("环境音").Changed() {
			a.updateSeaScene(func(sc *store.SeaSceneConfig) { sc.AmbientOn = on })
			// Without a round nothing would be heard yet: play it for a moment.
			if on && a.Ambient != nil && !a.Timer.Snapshot().Timer.Running {
				a.Ambient.Preview(sky, sc.AmbientVolume, previewTime)
			} else if !on && a.Ambient != nil {
				a.Ambient.StopPreview()
			}
		}
	})
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "音量").FontSize(12).TextColor(p.Ink3)
		vol := sc.AmbientVolume
		if ui.Slider(c.Key("sc-ambient-vol"), &vol, 0.1, 1.0).Grow(1).Label("环境音量").Changed() {
			a.updateSeaScene(func(sc *store.SeaSceneConfig) { sc.AmbientVolume = vol })
		}
		ui.Textf(c, "%d%%", int(vol*100+0.5)).Font(FontMono).FontSize(11).TextColor(p.Ink3).Width(34)
		playing, label := a.Ambient != nil && a.Ambient.IsPreviewing(), "试听"
		if playing {
			label = "停止试听"
			c.After(250 * time.Millisecond) // it ends by itself
		}
		if ui.Button(c, label).Height(26).Padding(0, 10).Radius(7).FontSize(12).Clicked() && a.Ambient != nil {
			if playing {
				a.Ambient.StopPreview()
			} else {
				a.Ambient.Preview(sky, sc.AmbientVolume, previewTime)
			}
		}
	})
}

func (a *App) renderSceneSwitches(c *ui.Context, sc store.SeaSceneConfig, p Palette) {
	_, period := DayPeriod(a.now())
	card := func(label, detail string, on bool, set func(bool)) {
		ui.Row(c).Grow(1).Padding(8, 10).Radius(9).Background(p.Surface).Border(1, p.LineSoft).
			AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, label).FontSize(13).FontWeight(700).TextColor(p.Navy)
				ui.Text(c, detail).FontSize(11).TextColor(p.Ink3)
			})
			if ui.Switch(c.Key("sc-"+label), &on).Label(label).Changed() {
				set(on)
			}
		})
	}
	ui.Row(c).FillWidth().Gap(10).Children(func() {
		card("天色光线", "跟随时间，现在是"+period, sc.TimeLighting, func(on bool) {
			a.updateSeaScene(func(sc *store.SeaSceneConfig) { sc.TimeLighting = on })
		})
		card("海面彩蛋", "随机出现", sc.EncountersOn, func(on bool) {
			a.updateSeaScene(func(sc *store.SeaSceneConfig) { sc.EncountersOn = on })
			if !on {
				a.stageSea.ClearEncounter()
			}
		})
	})
}

func (a *App) renderSceneAlbum(c *ui.Context, sc store.SeaSceneConfig, p Palette) {
	seen := 0
	for _, m := range AllEncounters {
		if sc.Sightings[m.Kind] > 0 {
			seen++
		}
	}
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "图鉴").FontSize(13).FontWeight(700).TextColor(p.Navy).Grow(1)
		badgeChip(c, fmt.Sprintf("%d / %d", seen, len(AllEncounters)), p.AccentSoft, p.BlueDeep, ui.Transparent)
	})
	still := a.seaIsStill(c)
	if still {
		ui.Text(c, "动画关闭或高对比度时，海面保持平静，它们不会出现。").FontSize(12).TextColor(p.Ink3)
	}
	ui.Grid(c).Columns(2).Gap(7).FillWidth().Children(func() {
		for _, m := range AllEncounters {
			count, here := sc.Sightings[m.Kind], a.stageSea.ActiveEncounterKind(a.now()) == m.Kind
			bg, border := p.Surface, p.LineSoft
			if here {
				bg, border = p.AccentSoft, p.Blue
			}
			ui.Column(c.Key("atlas-"+m.Kind)).FillWidth().Padding(8, 10).Radius(10).Background(bg).Border(1, border).Gap(5).Children(func() {
				ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Text(c, m.Name).FontSize(13).FontWeight(700).TextColor(p.Navy).Grow(1).SingleLine()
					if here {
						badgeChip(c, "出现中", p.SuccessSoft, p.Success, p.SuccessLine)
					} else if count > 0 {
						badgeChip(c, fmt.Sprintf("%d次", count), p.Paper, p.BlueDeep, p.Line)
					}
				})
				ui.Text(c, m.Preview).Font(FontMono).FontSize(11).TextColor(p.BlueDeep).SingleLine()
				ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Text(c, m.Hint).FontSize(11).TextColor(p.Ink4).Grow(1).SingleLine()
					summon := outlineBtn(c.Key("summon-"+m.Kind), "召唤", 11, p).Height(24).Padding(0, 9).Radius(6).
						Label("召唤 " + m.Name).Disabled(still)
					if summon.Clicked() {
						a.summonEncounter(m.Kind)
						a.sceneModalOpen = false
					}
				})
			})
		}
	})
}
