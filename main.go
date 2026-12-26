package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/Stars76/Xi/internal/store"
	"github.com/Stars76/Xi/internal/uiapp"
	// The framework's own texts, such as the menu of a text field and the calendar, follow the app's.
	_ "github.com/Stars76/Xi/locales"
	"github.com/egoist/mygo"
)

// appDirName is the app's ASCII name: its data directory and executable are called this.
// The name people see is 汐.
const appDirName = "Xi"

// legacyAppDirNames are the data directories of the app's earlier names, newest first.
var legacyAppDirNames = []string{"526Hz", "Sisyphus"}

func resolveUserDataDir(overrideData, configDir, defaultAppDir string) string {
	if overrideData != "" {
		if abs, err := filepath.Abs(overrideData); err == nil {
			return abs
		}
		return overrideData
	}
	if defaultAppDir == "" && configDir != "" {
		defaultAppDir = filepath.Join(configDir, appDirName)
	}
	// The app has been renamed twice (Sisyphus, then 526Hz, now 汐 / Xi). The first start under the
	// current name takes over the data of the newest earlier one, so nobody's data is left behind. It
	// takes a copy: two versions of the app that write one file would undo each other's changes.
	if configDir != "" && defaultAppDir != "" && !store.HasData(defaultAppDir) {
		for _, name := range legacyAppDirNames {
			legacyDir := filepath.Join(configDir, name)
			if !store.HasData(legacyDir) {
				continue
			}
			if store.Adopt(legacyDir, defaultAppDir) != nil {
				return legacyDir // the next start tries again
			}
			break
		}
	}
	return defaultAppDir
}

func main() {
	launch := uiapp.ParseLaunch(os.Args[1:])

	mygo.App.SetName(appDirName)
	mygo.App.SetVersion(uiapp.AppVersion)

	cfgDir, _ := os.UserConfigDir()
	defaultDir, _ := mygo.App.Path(mygo.PathUserData)
	userDataDir := resolveUserDataDir(launch.UserData, cfgDir, defaultDir)
	if userDataDir != "" {
		mygo.App.SetPath(mygo.PathUserData, userDataDir)
	}

	uiapp.TakeOver(uiapp.AppVersion)
	for !mygo.App.RequestSingleInstanceLock() {
		if !uiapp.OldStillRuns() {
			return
		}
	}
	uiapp.Announce(uiapp.AppVersion)

	lastCrash := uiapp.WatchCrashes(filepath.Join(userDataDir, "logs"))
	application := uiapp.NewApp(uiapp.AppConfig{
		UserDataDir:  userDataDir,
		OnUnreadable: uiapp.AskUnreadable,
		Launch:       launch,
		LastCrash:    lastCrash,
	})
	if application == nil {
		return
	}
	log.SetFlags(0)
	log.SetOutput(application.Log)

	mygo.App.OnSecondInstance(func(args []string, _ string) {
		application.Relaunch(uiapp.ParseLaunch(args))
	})
	mygo.App.WhenReady(application.StartDesktop)

	if err := mygo.App.Run(); err != nil {
		application.Log.Error("启动失败", err)
		uiapp.ShowFatal("汐没能启动。你的数据没有被改动。\n\n" + err.Error() + "\n\n日志：" + application.Log.Path())
		os.Exit(1)
	}
}
