package uiapp

import (
	"cmp"
	"slices"

	"github.com/Stars76/Xi/internal/store"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Global shortcuts work while another app is in front. Windows gives each to whoever asks first, so none
// is on until the user picks one, and the lists have no keys in common.
const noKeys = "不使用"

var (
	toggleKeyChoices = []string{noKeys, "Ctrl+Alt+F", "Ctrl+Alt+J", "Ctrl+Alt+Space", "Ctrl+Shift+F9"}
	showKeyChoices   = []string{noKeys, "Ctrl+Alt+X", "Ctrl+Alt+H", "Ctrl+Alt+Home", "Ctrl+Shift+F10"}
	newKeyChoices    = []string{noKeys, "Ctrl+Alt+N", "Ctrl+Alt+T", "Ctrl+Alt+Insert", "Ctrl+Shift+F11"}
)

// Tests have no desktop to take keys from.
var (
	registerKeys   = func(keys string, fn func()) error { return mygo.GlobalShortcut.Register(keys, fn) }
	unregisterKeys = func(keys string) { mygo.GlobalShortcut.Unregister(keys) }
)

// globalKey is one of the app's global shortcuts.
type globalKey struct {
	keys  string // registered now, "" if none
	taken bool   // the chosen ones belong to another program
}

// set moves the shortcut to keys, or drops it with "". It stays as it was when another program has them.
func (g *globalKey) set(keys string, fn func()) error {
	if keys == g.keys {
		return nil
	}
	if keys != "" {
		if err := registerKeys(keys, fn); err != nil {
			return err
		}
	}
	if g.keys != "" {
		unregisterKeys(g.keys)
	}
	g.keys = keys
	return nil
}

func (a *App) appPrefsSnapshot() store.AppPrefs {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.appPrefs
}

func (a *App) updateAppPrefs(fn func(*store.AppPrefs)) {
	a.mu.Lock()
	fn(&a.appPrefs)
	cp := a.appPrefs
	a.mu.Unlock()
	a.Store.SetJSON(store.KeyApp, cp)
	a.InvalidateAll()
}

// loadAppPrefs reads the settings of the program itself, at the start and after an import. It returns the
// version of the app that used the data before, "" for one that didn't write it down.
func (a *App) loadAppPrefs() (before string) {
	var ap store.AppPrefs
	a.Store.GetJSON(store.KeyApp, &ap)
	// Only keys the settings page offers: anything else would take, say, Ctrl+C from every program.
	if !slices.Contains(toggleKeyChoices, ap.ToggleKeys) {
		ap.ToggleKeys = ""
	}
	if !slices.Contains(showKeyChoices, ap.ShowKeys) {
		ap.ShowKeys = ""
	}
	if !slices.Contains(newKeyChoices, ap.NewKeys) {
		ap.NewKeys = ""
	}
	before = ap.Version
	ap.Version = AppVersion
	a.mu.Lock()
	a.appPrefs = ap
	a.mu.Unlock()
	if before != AppVersion {
		a.Store.SetJSON(store.KeyApp, ap)
	}
	if a.desktop {
		a.takeGlobalKeys()
	}
	return before
}

// takeGlobalKeys registers the chosen shortcuts. One that is taken stays chosen: the other program may
// be gone the next time.
func (a *App) takeGlobalKeys() {
	ap := a.appPrefsSnapshot()
	for _, k := range []struct {
		key  *globalKey
		keys string
		fn   func()
	}{{&a.toggleKey, ap.ToggleKeys, a.toggleFromOutside}, {&a.showKey, ap.ShowKeys, a.toggleMainWindow}, {&a.newKey, ap.NewKeys, a.openNewTask}} {
		err := k.key.set(k.keys, k.fn)
		if err != nil {
			a.Log.Warn("全局快捷键没有注册上", k.keys, err)
		}
		k.key.taken = err != nil
	}
}

// renderGlobalKeys are the rows of the settings page that choose the global shortcuts.
func (a *App) renderGlobalKeys(c *ui.Context, p Palette) {
	ap := a.appPrefsSnapshot()
	row := func(label, chosen string, choices []string, key *globalKey, fn func(), save func(*store.AppPrefs, string)) {
		ui.Row(c.Key("global-" + label)).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(14).TextColor(p.Ink2).Grow(1)
			if key.taken {
				ui.Text(c, "被别的程序占用").FontSize(12).TextColor(p.WarnInk)
			}
			keys := cmp.Or(chosen, noKeys)
			if !ui.Select(c, &keys, choices).Label(label).Width(160).Changed() || keys == cmp.Or(chosen, noKeys) {
				return
			}
			if keys == noKeys {
				keys = ""
			}
			if err := key.set(keys, fn); err != nil {
				a.Log.Warn("全局快捷键没有注册上", keys, err)
				c.Toast(keys + " 已被别的程序占用，换一个试试")
				return
			}
			key.taken = false
			a.updateAppPrefs(func(ap *store.AppPrefs) { save(ap, keys) })
		})
	}
	row("开始 / 暂停专注", ap.ToggleKeys, toggleKeyChoices, &a.toggleKey, a.toggleFromOutside,
		func(ap *store.AppPrefs, keys string) { ap.ToggleKeys = keys })
	row("记一件事", ap.NewKeys, newKeyChoices, &a.newKey, a.openNewTask,
		func(ap *store.AppPrefs, keys string) { ap.NewKeys = keys })
	row("显示 / 隐藏主窗口", ap.ShowKeys, showKeyChoices, &a.showKey, a.toggleMainWindow,
		func(ap *store.AppPrefs, keys string) { ap.ShowKeys = keys })
}

// toggleMainWindow brings the main window to the front, or puts it away if it is there already.
func (a *App) toggleMainWindow() {
	w := a.MainWin
	if w == nil || w.IsDestroyed() || !w.IsVisible() || w.IsMinimized() || !w.IsFocused() {
		a.OpenMainWindow()
		return
	}
	if a.Timer.Prefs().CloseToTray && a.Tray != nil && a.Tray.Exists() {
		w.Hide()
	} else {
		w.Minimize()
	}
}
