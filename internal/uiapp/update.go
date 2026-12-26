package uiapp

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/Stars76/Xi/internal/assets"
	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/release"
	"github.com/Stars76/Xi/internal/store"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// updateEvery is how often the app looks for a new version, if the user has turned that on, and
// updateRetry how long it waits after that didn't work.
const (
	updateEvery = 7 * 24 * time.Hour
	updateRetry = 3 * time.Hour
)

// newVersion is the version found that is newer than this one, or "".
func (a *App) newVersion() string {
	if v := a.appPrefsSnapshot().NewVersion; release.Newer(v, AppVersion) {
		return v
	}
	return ""
}

// checkForUpdate asks GitHub for the newest version. Only someone who asked for it hears that there is
// none, or that it didn't work.
func (a *App) checkForUpdate(asked bool) {
	a.mu.Lock()
	if a.updateBusy {
		a.mu.Unlock()
		return
	}
	a.updateBusy = true
	a.mu.Unlock()
	a.InvalidateAll()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		rel, err := a.Releases.Latest(ctx)
		a.mu.Lock()
		a.updateBusy = false
		a.mu.Unlock()

		if err != nil && !errors.Is(err, release.ErrNoRelease) {
			a.Log.Warn("检查更新失败", err)
			a.mu.Lock()
			a.updateDue = a.now().Add(updateRetry)
			a.mu.Unlock()
			if asked {
				a.SetPendingAction("没有连上 GitHub，可以在浏览器里看看", "打开下载页", a.openDownloadPage)
			}
			a.InvalidateAll()
			return
		}
		found := ""
		if release.Newer(rel.Version, AppVersion) {
			found = rel.Version
		}
		a.updateAppPrefs(func(ap *store.AppPrefs) {
			ap.CheckedAt = a.now().UTC().Format(time.RFC3339)
			ap.NewVersion = found
		})
		if asked && found == "" {
			a.SetPendingToast("已经是最新版", nil)
		}
	}()
}

// checkForUpdateIfDue is the weekly check.
func (a *App) checkForUpdateIfDue() {
	a.mu.Lock()
	ap, wait := a.appPrefs, a.now().Before(a.updateDue)
	a.mu.Unlock()
	if !ap.CheckUpdates || wait {
		return
	}
	last, err := time.Parse(time.RFC3339, ap.CheckedAt)
	if since := a.now().Sub(last); err == nil && since >= 0 && since < updateEvery {
		return
	}
	a.checkForUpdate(false)
}

// renderAbout is the settings page's section about the program itself.
func (a *App) renderAbout(c *ui.Context, p Palette) {
	ap := a.appPrefsSnapshot()
	a.mu.Lock()
	busy := a.updateBusy
	a.mu.Unlock()
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Text(c, "关于汐").FontSize(16).FontWeight(700).TextColor(p.Navy)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			state := "版本 " + AppVersion
			found := a.newVersion()
			if found != "" {
				state += "，有新版本 " + found
			} else if at, err := time.Parse(time.RFC3339, ap.CheckedAt); err == nil {
				state += "，" + dateutil.DayLabel(dateutil.TodayKey(at.Local()), a.now().Year()) + "检查时是最新版"
			}
			ui.Text(c, state).FontSize(14).TextColor(p.Ink2).Grow(1)
			switch {
			case found != "":
				if outlineBtn(c, "去下载", 13, p).Clicked() {
					a.openDownloadPage()
				}
			case busy:
				outlineBtn(c, "正在检查…", 13, p).Disabled(true)
			default:
				if outlineBtn(c, "检查更新", 13, p).Clicked() {
					a.checkForUpdate(true)
				}
			}
		})
		ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, "每周自动检查更新").FontSize(14).TextColor(p.Ink2)
				ui.Text(c, "只向 GitHub 查询最新的版本号，不发送你的任何数据，也不会自动下载。").FontSize(12).TextColor(p.Ink3)
			})
			weekly := ap.CheckUpdates
			if ui.Switch(c.Key("weekly-check"), &weekly).Label("每周自动检查更新").Changed() {
				a.updateAppPrefs(func(ap *store.AppPrefs) { ap.CheckUpdates = weekly })
				a.checkForUpdateIfDue()
			}
		})
		ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, "开源许可").FontSize(14).TextColor(p.Ink2)
				ui.Text(c, "汐以 MIT 许可证开源，也用到了其他开源软件。").FontSize(12).TextColor(p.Ink3)
			})
			if outlineBtn(c, "查看", 13, p).Label("查看开源许可").Clicked() {
				a.licensesOpen = true
			}
		})
	})
	a.renderLicenses(c, p)
}

// licenses are the parts of assets.Licenses: whose, and the text.
var licenses = sync.OnceValue(func() [][2]string {
	var parts [][2]string
	for _, part := range strings.Split("\n"+strings.ReplaceAll(assets.Licenses, "\r", ""), "\n=== ")[1:] {
		names, text, _ := strings.Cut(part, "\n")
		parts = append(parts, [2]string{names, strings.TrimSpace(text)})
	}
	return parts
})

func (a *App) renderLicenses(c *ui.Context, p Palette) {
	dialog(c, "开源许可", &a.licensesOpen, false, p, func(panel ui.Element) {
		panel.Width(620)
		dialogTitle(c, "开源许可", p, func() { a.licensesOpen = false })
		// The keyboard is on the text, to scroll it.
		ui.Scroll(c.Key("licenses")).Label("许可证原文").TabStop(true).AutoFocus().
			Shrink(1).MinHeight(0).Gap(20).Padding(2, 10, 4, 0).Children(func() {
			for _, l := range licenses() {
				ui.Column(c.Key(l[0])).FillWidth().Gap(6).Children(func() {
					ui.Text(c, l[0]).FontSize(13).FontWeight(700).TextColor(p.Navy)
					ui.Text(c, l[1]).FontSize(12).TextColor(p.Ink2).Selectable()
				})
			}
		})
	})
}

func (a *App) openDownloadPage() { a.openPage(release.Page) }

func (a *App) openPage(url string) {
	if err := mygo.Shell.OpenExternal(url); err != nil {
		a.Log.Warn("浏览器没有打开", err)
		a.SetPendingToast("浏览器没有打开，网址是 "+url, nil)
	}
}
