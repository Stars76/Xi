package store

import (
	"os"
	"path/filepath"
	"strconv"
)

// Adopt copies the data and the backups that an earlier version of the app kept in one folder to another,
// which has none yet, and leaves them where they were: that version may still be in use. The data file
// comes last, so that the new folder has none until everything is there.
func Adopt(from, to string) error {
	backups := filepath.Join(to, "backups")
	if err := os.MkdirAll(backups, 0o755); err != nil {
		return err
	}
	old, err := os.ReadDir(filepath.Join(from, "backups"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, f := range old {
		if !f.Type().IsRegular() || !backupFileRe.MatchString(f.Name()) {
			continue
		}
		if err := copyWhole(filepath.Join(from, "backups", f.Name()), filepath.Join(backups, f.Name())); err != nil {
			return err
		}
	}
	return copyWhole(filepath.Join(from, dataFile), filepath.Join(to, dataFile))
}

// HasData reports whether a folder holds the app's data. One that can't be looked into may.
func HasData(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, dataFile))
	return !os.IsNotExist(err)
}

// copyWhole copies a file, with its time, which tells how old a backup is: all of it or nothing.
func copyWhole(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	tmp := dst + "." + strconv.Itoa(os.Getpid()) + ".tmp"
	defer os.Remove(tmp)
	if err := (osFS{}).WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	if err := os.Chtimes(tmp, info.ModTime(), info.ModTime()); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}
