package store

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	MaxBackups    = 10
	FlushDebounce = 250 * time.Millisecond
	flushRetry    = 5 * time.Second // after a failed write
)

// readRetryDelays are the pauses between attempts to read a data file that is there but can't be
// read. What holds it, usually an antivirus scan or a sync client, tends to let go within a moment.
var readRetryDelays = []time.Duration{50 * time.Millisecond, 100 * time.Millisecond, 250 * time.Millisecond, 400 * time.Millisecond, 700 * time.Millisecond}

// backupFileRe matches the names RollingBackup and Backup give, with the tag.
var backupFileRe = regexp.MustCompile(`^sisy-store-\d{8}(?:-\d{6}(?:-\d+)?(?:-([A-Za-z0-9_-]+))?)?\.json$`)

// FS abstracts filesystem operations for fault-injection testing.
type FS interface {
	MkdirAll(path string, perm os.FileMode) error
	ReadFile(path string) ([]byte, error)
	WriteFile(path string, data []byte, perm os.FileMode) error
	Rename(oldpath, newpath string) error
	Remove(path string) error
	ReadDir(path string) ([]os.DirEntry, error)
	Stat(path string) (os.FileInfo, error)
	CopyFile(src, dst string) error
}

type osFS struct{}

func (osFS) MkdirAll(p string, perm os.FileMode) error { return os.MkdirAll(p, perm) }
func (osFS) ReadFile(p string) ([]byte, error)         { return os.ReadFile(p) }

// WriteFile returns once the disk has the content. A file that takes the place of a good one right
// after could otherwise be empty when the power fails.
func (osFS) WriteFile(p string, d []byte, perm os.FileMode) error {
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	_, err = f.Write(d)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}
func (osFS) Rename(a, b string) error                 { return os.Rename(a, b) }
func (osFS) Remove(p string) error                    { return os.Remove(p) }
func (osFS) ReadDir(p string) ([]os.DirEntry, error)  { return os.ReadDir(p) }
func (osFS) Stat(p string) (os.FileInfo, error)       { return os.Stat(p) }
func (osFS) CopyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

// dataFile is the name of the data file in the user's data folder.
const dataFile = "sisy-store.json"

type LoadResult struct {
	Loaded    bool
	Recovered string
	Backup    string
	Corrupt   bool
	Schema    int
	Migrated  []string
	// Damaged names the parts of the data, in the user's words, of which something couldn't be read. It
	// is out of sight now, and still in the file.
	Damaged []string
	// Err is set when the data file is there but can't be read, or its folder can't be reached, which is
	// ErrAway. Nothing was loaded then, and the store won't write until a later Load succeeds or OpenBackup
	// has moved the file out of the way.
	Err error
}

// ErrAway is the error for a folder of the data that can't be reached: on a drive or a server that is not
// connected, or closed to the user.
var ErrAway = errors.New("数据文件夹打不开")

type SetResult struct {
	OK    bool
	Error string
}

type ImportResult struct {
	OK       bool
	Skipped  int // records nothing could be made of
	Mode     string
	Backup   string
	Summary  *ImportSummary
	Repaired []string
	Verified bool
	Error    string
	Errors   []string
}

type ClearResult struct {
	OK        bool
	Removed   int
	PreBackup string
	Error     string
}

type BackupResult struct {
	OK    bool
	Path  string
	Error string
}

type RecoveryInfo struct {
	Corrupt []string `json:"corrupt"`
	Temp    []string `json:"temp"`
	Backups []string `json:"backups"`
}

// Store is the single-writer authoritative data store backed by <dir>/sisy-store.json.
type Store struct {
	// writeMu is held while files are written, mu while the fields below are used. Take writeMu first.
	writeMu           sync.Mutex
	mu                sync.Mutex
	dir               string
	file              string
	backupDir         string
	fs                FS
	log               *Logger
	data              map[string]json.RawMessage
	tasks             *FocusState // see tasks.go
	dirty             bool
	flushTimer        *time.Timer
	loadErr           error // see LoadResult.Err
	saveErr           error // see SaveError
	onSave            func()
	damaged           []string // see LoadResult.Damaged
	appliedMigrations []string

	// The focus history decoded from data, see history.go. hist is nil until it is needed. It can be
	// read without mu, so that drawing a page never waits for a write to the disk.
	hist      atomic.Pointer[[]HistoryEntry]
	histParts map[string][]HistoryEntry
}

func NewStore(dir string, logger *Logger, customFS ...FS) *Store {
	var fsys FS = osFS{}
	if len(customFS) > 0 && customFS[0] != nil {
		fsys = customFS[0]
	}
	return &Store{
		dir:       dir,
		file:      filepath.Join(dir, dataFile),
		backupDir: filepath.Join(dir, "backups"),
		fs:        fsys,
		log:       logger,
		data:      map[string]json.RawMessage{},
	}
}

func (s *Store) Dir() string       { return s.dir }
func (s *Store) File() string      { return s.file }
func (s *Store) BackupDir() string { return s.backupDir }

// SaveError is why the last write failed, nil if it didn't. What is new is only in memory then, and
// written as soon as that works again.
func (s *Store) SaveError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveErr
}

// OnSaveState has fn called, on some goroutine, when writes begin to fail and when they work again.
func (s *Store) OnSaveState(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onSave = fn
}

func (s *Store) MigrationLog() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.appliedMigrations)
}

func storeShapeOk(raw []byte) bool {
	m, ok := decodeObject(json.RawMessage(raw))
	if !ok {
		return false
	}
	if dRaw, hasData := m["data"]; hasData {
		_, dok := decodeObject(dRaw)
		return dok
	}
	for k := range m {
		if k != "schema" && k != "updatedAt" && !strings.HasPrefix(k, "sisy-") {
			return false
		}
	}
	return true
}

func candidateSemanticallyValid(raw []byte) bool {
	if !storeShapeOk(raw) {
		return false
	}
	m, _ := decodeObject(json.RawMessage(raw))
	dataObj := m
	if dRaw, hasData := m["data"]; hasData {
		dataObj, _ = decodeObject(dRaw)
	}
	if dataObj == nil {
		return false
	}
	for k, v := range dataObj {
		if !IsValidStoreKey(k) {
			return false
		}
		if IsCorruptKey(k) {
			continue
		}
		vr := ValidateValue(k, v)
		if !vr.OK {
			return false
		}
	}
	return true
}

func (s *Store) sanitizeKnownKeysLocked() bool {
	changed := false
	for _, known := range slices.Sorted(maps.Keys(s.data)) {
		if !IsKnownKey(known) {
			continue
		}
		if known == KeyStateV2 {
			changed = s.decodeTasksLocked() || changed
			continue
		}
		val := s.data[known]
		vr := ValidateValue(known, val)
		if !vr.OK {
			s.quarantineKeyLocked(known, val, strings.Join(vr.Errors, "; "))
			changed = true
			continue
		}
		if len(vr.Dropped) > 0 {
			s.keepDamagedLocked(known, val, strings.Join(vr.Dropped, "; "))
		}
		if len(vr.Repaired) > 0 || len(vr.Dropped) > 0 {
			if s.log != nil && len(vr.Repaired) > 0 {
				s.log.Info("加载修复：", strings.Join(vr.Repaired, " | "))
			}
			s.data[known] = vr.Raw
			changed = true
		}
	}
	return changed
}

// quarantineKeyLocked puts val, of which nothing can be made, aside.
func (s *Store) quarantineKeyLocked(key string, val json.RawMessage, why string) {
	s.keepDamagedLocked(key, val, why)
	delete(s.data, key)
}

// keepDamagedLocked keeps val, the damaged value of key, under a name of its own.
func (s *Store) keepDamagedLocked(key string, val json.RawMessage, why string) {
	why = firstRunes(why, 200)
	stamp := strings.NewReplacer(":", "-", ".", "-").Replace(time.Now().UTC().Format(time.RFC3339Nano))
	side := key + "__corrupt_" + stamp
	s.data[side] = mustMarshal(map[string]any{
		"raw":         string(val),
		"recoveredAt": time.Now().UTC().Format(time.RFC3339),
		"reason":      why,
	})
	if name := KeyName(key); !slices.Contains(s.damaged, name) {
		s.damaged = append(s.damaged, name)
	}
	if s.log != nil {
		s.log.Warn("键", key, "数据非法（"+why+"），已另存为", side)
	}
}

// forgetLocked drops what was decoded from key, which has a new value.
func (s *Store) forgetLocked(key string) {
	if key == KeyStateV2 {
		s.tasks = nil
	} else if isHistoryKey(key) {
		s.hist.Store(nil)
	}
}

// replaceDataLocked has the store hold data and nothing else.
func (s *Store) replaceDataLocked(data map[string]json.RawMessage) {
	s.data = data
	s.tasks = nil
	s.hist.Store(nil)
}

func (s *Store) adoptParsedLocked(raw []byte) {
	env := MigrateEnvelope(json.RawMessage(raw))
	for _, n := range env.Notes {
		if s.log != nil {
			s.log.Info("迁移：", n)
		}
	}
	s.appliedMigrations = append(s.appliedMigrations, env.Notes...)
	s.replaceDataLocked(env.Data)
	sanitized := s.sanitizeKnownKeysLocked()
	if len(env.Notes) > 0 || sanitized {
		s.dirty = true
	}
}

func (s *Store) findRestorableBackupLocked() (string, []byte) {
	for _, b := range s.backups() {
		raw, err := s.fs.ReadFile(b.Path)
		if err != nil {
			continue
		}
		if candidateSemanticallyValid(raw) {
			return b.Path, raw
		}
	}
	return "", nil
}

func (s *Store) adoptFromCandidatesLocked(mainCorrupt bool) *LoadResult {
	tmpPath := s.file + ".tmp"
	if tmpRaw, err := s.fs.ReadFile(tmpPath); err == nil {
		if candidateSemanticallyValid(tmpRaw) {
			s.adoptParsedLocked(tmpRaw)
			s.dirty = true
			s.scheduleFlushLocked(0)
			if s.log != nil {
				s.log.Info("已从 .tmp 恢复（主文件缺失/损坏）")
			}
			return &LoadResult{Loaded: true, Recovered: "tmp", Corrupt: mainCorrupt, Damaged: s.damaged}
		}
		side := strings.TrimSuffix(s.file, ".json") + fmt.Sprintf(".tmp-invalid-%d.json", time.Now().UnixMilli())
		_ = s.fs.WriteFile(side, tmpRaw, 0o644)
		if s.log != nil {
			s.log.Warn("tmp 文件无效，已另存", filepath.Base(side), "，尝试备份")
		}
	}
	if bakPath, bakRaw := s.findRestorableBackupLocked(); bakPath != "" {
		s.adoptParsedLocked(bakRaw)
		s.dirty = true
		s.scheduleFlushLocked(0)
		if s.log != nil {
			s.log.Info("已从备份恢复：", filepath.Base(bakPath))
		}
		return &LoadResult{Loaded: true, Recovered: "backup", Backup: bakPath, Corrupt: mainCorrupt, Damaged: s.damaged}
	}
	return nil
}

// recoverLocked opens the newest usable copy of the data, or starts empty when there is none.
func (s *Store) recoverLocked(mainCorrupt bool) LoadResult {
	if rec := s.adoptFromCandidatesLocked(mainCorrupt); rec != nil {
		return *rec
	}
	if mainCorrupt && s.log != nil {
		s.log.Warn("没有可用备份，按空数据启动（损坏现场已保留）")
	}
	s.replaceDataLocked(map[string]json.RawMessage{})
	s.dirty = true
	s.scheduleFlushLocked(0)
	return LoadResult{Corrupt: mainCorrupt}
}

// reachLocked makes sure of the folder of the data.
func (s *Store) reachLocked() error {
	if err := s.fs.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("%w：%w", ErrAway, err)
	}
	return nil
}

// Load reads sisy-store.json. When the file is missing or corrupt it recovers from .tmp or a backup;
// when the file is there but can't be read it changes nothing and reports LoadResult.Err.
func (s *Store) Load() LoadResult {
	defer s.lockFiles()()
	s.damaged = nil
	// A folder on a drive or a server that is away looks as if the file had never been there.
	err := s.reachLocked()
	var raw []byte
	missing := false
	if err == nil {
		raw, err = s.fs.ReadFile(s.file)
		for _, pause := range readRetryDelays {
			if err == nil || errors.Is(err, os.ErrNotExist) {
				break
			}
			time.Sleep(pause)
			raw, err = s.fs.ReadFile(s.file)
		}
		missing = errors.Is(err, os.ErrNotExist)
	}
	if err != nil && !missing {
		s.loadErr = err
		if s.log != nil {
			s.log.Warn("数据文件读取失败，未做任何改动", err)
		}
		return LoadResult{Err: err}
	}
	s.loadErr = nil
	if err != nil {
		return s.recoverLocked(false)
	}
	if !storeShapeOk(raw) {
		side := strings.TrimSuffix(s.file, ".json") + fmt.Sprintf(".corrupt-%d.json", time.Now().UnixMilli())
		if werr := s.fs.WriteFile(side, raw, 0o644); werr != nil && s.log != nil {
			s.log.Warn("损坏现场另存失败", werr)
		}
		if s.log != nil {
			s.log.Warn("存储文件损坏，已另存为", filepath.Base(side), "，尝试恢复")
		}
		return s.recoverLocked(true)
	}
	s.adoptParsedLocked(raw)
	if len(s.appliedMigrations) > 0 {
		s.dirty = true
	}
	s.scheduleFlushLocked(0)
	return LoadResult{Loaded: true, Schema: SchemaVersion, Migrated: slices.Clone(s.appliedMigrations), Damaged: s.damaged}
}

// OpenBackup is the way on when Load can't read the data file: it renames that file, so that nothing
// writes over it, and opens the newest usable backup.
func (s *Store) OpenBackup() LoadResult {
	defer s.lockFiles()()
	s.damaged = nil
	if err := s.reachLocked(); err != nil {
		return LoadResult{Err: err} // there is no way on without the folder
	}
	side := strings.TrimSuffix(s.file, ".json") + fmt.Sprintf(".unreadable-%d.json", time.Now().UnixMilli())
	if err := s.fs.Rename(s.file, side); err != nil && !errors.Is(err, os.ErrNotExist) {
		if s.log != nil {
			s.log.Warn("读不出的数据文件没能改名保留，未做任何改动", err)
		}
		return LoadResult{Err: err}
	}
	if s.log != nil {
		s.log.Warn("读不出的数据文件已改名保留：", filepath.Base(side))
	}
	s.loadErr = nil
	return s.recoverLocked(false)
}

// RollingBackup creates one backup a day (up to MaxBackups files kept).
func (s *Store) RollingBackup() string {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if _, err := s.fs.Stat(s.file); err != nil {
		return ""
	}
	if err := s.fs.MkdirAll(s.backupDir, 0o755); err != nil {
		return ""
	}
	name := "sisy-store-" + time.Now().Format("20060102") + ".json"
	dest := filepath.Join(s.backupDir, name)
	if _, err := s.fs.Stat(dest); err == nil {
		return dest
	}
	tmp := dest + ".tmp" // a copy that stopped halfway must not pass for the backup of the day
	err := s.fs.CopyFile(s.file, tmp)
	if err == nil {
		err = s.fs.Rename(tmp, dest)
	}
	if err != nil {
		_ = s.fs.Remove(tmp)
		if s.log != nil {
			s.log.Warn("每日备份失败", err)
		}
		return ""
	}
	s.pruneBackups()
	if s.log != nil {
		s.log.Info("已生成每日备份", name)
	}
	return dest
}

// Backup is a copy of the data in the backup folder.
type Backup struct {
	Path string
	Time time.Time
	Tag  string // why it was made: "" for the one of each day, "pre-import", "pre-clear", "manual"
}

// Backups returns the copies in the backup folder, newest first.
func (s *Store) Backups() []Backup { return s.backups() }

func (s *Store) backups() []Backup {
	entries, err := s.fs.ReadDir(s.backupDir)
	if err != nil {
		return nil
	}
	var list []Backup
	for _, ent := range entries {
		m := backupFileRe.FindStringSubmatch(ent.Name())
		if ent.IsDir() || m == nil {
			continue
		}
		info, err := ent.Info()
		if err != nil {
			continue
		}
		list = append(list, Backup{Path: filepath.Join(s.backupDir, ent.Name()), Time: info.ModTime(), Tag: m[1]})
	}
	slices.SortFunc(list, func(a, b Backup) int {
		return cmp.Or(b.Time.Compare(a.Time), strings.Compare(b.Path, a.Path))
	})
	return list
}

// pruneBackups keeps the newest MaxBackups of the daily copies, and as many of the others: trying out
// one backup after the other makes a copy each time, which must not cost the older days.
func (s *Store) pruneBackups() {
	daily, others := 0, 0
	for _, b := range s.backups() {
		n := &daily
		if b.Tag != "" {
			n = &others
		}
		if *n++; *n > MaxBackups {
			_ = s.fs.Remove(b.Path)
		}
	}
}

func serialize(data map[string]json.RawMessage) ([]byte, error) {
	return json.Marshal(Envelope{
		Schema:    SchemaVersion,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Data:      data,
	})
}

// writeFile writes data to the data file, all of it or nothing.
func (s *Store) writeFile(data map[string]json.RawMessage) error {
	if err := s.fs.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("目录不可写：%w", err)
	}
	payload, err := serialize(data)
	if err != nil {
		return err
	}
	tmp := s.file + ".tmp"
	if err := s.fs.WriteFile(tmp, payload, 0o644); err != nil {
		if s.log != nil {
			s.log.Warn("写入存储失败", err)
		}
		_ = s.fs.Remove(tmp)
		return err
	}
	if err := s.fs.Rename(tmp, s.file); err != nil {
		if s.log != nil {
			s.log.Warn("原子替换存储失败", err)
		}
		_ = s.fs.Remove(tmp)
		return err
	}
	return nil
}

// writeLocked writes what changed since the last time. Both locks are held; with yield, mu is free
// while the disk is at work.
func (s *Store) writeLocked(yield bool) error {
	if s.flushTimer != nil {
		s.flushTimer.Stop()
		s.flushTimer = nil
	}
	if !s.dirty {
		return nil
	}
	if s.loadErr != nil {
		return s.loadErr
	}
	s.dirty = false
	data, tasks := maps.Clone(s.data), s.tasks // values are replaced, never changed
	if yield {
		s.mu.Unlock()
	}
	encodeTasks(data, tasks)
	err := s.writeFile(data)
	if yield {
		s.mu.Lock()
	}
	if s.onSave != nil && (err == nil) != (s.saveErr == nil) {
		go s.onSave()
	}
	s.saveErr = err
	if err != nil {
		s.dirty = true
	}
	return err
}

// Flush writes what changed since the last time. That takes longer the more there is, so nobody has to
// wait for it to read or change data: drawing a page does so many times.
func (s *Store) Flush() error {
	defer s.lockFiles()()
	return s.writeLocked(true)
}

// lockFiles takes both locks and returns what lets them go.
func (s *Store) lockFiles() (unlock func()) {
	s.writeMu.Lock()
	s.mu.Lock()
	return func() {
		s.mu.Unlock()
		s.writeMu.Unlock()
	}
}

func (s *Store) scheduleFlushLocked(delay time.Duration) {
	if s.flushTimer != nil {
		return
	}
	s.flushTimer = time.AfterFunc(delay, func() {
		if s.Flush() != nil {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.scheduleFlushLocked(flushRetry) // the next change may be hours away
		}
	})
}

func (s *Store) verifyOnDiskLocked() bool {
	raw, err := s.fs.ReadFile(s.file)
	if err != nil {
		return false
	}
	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil || env.Data == nil {
		return false
	}
	a, err1 := canonicalJSON(env.Data)
	b, err2 := canonicalJSON(s.wholeLocked())
	return err1 == nil && err2 == nil && bytes.Equal(a, b)
}

func canonicalJSON(data map[string]json.RawMessage) ([]byte, error) {
	norm := map[string]any{}
	for k, v := range data {
		var obj any
		if err := json.Unmarshal(v, &obj); err != nil {
			return nil, err
		}
		norm[k] = obj
	}
	return json.Marshal(norm)
}

func (s *Store) GetRaw(key string) (json.RawMessage, bool) {
	if !IsValidStoreKey(key) {
		return nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.rawLocked(key)
	if !ok {
		return nil, false
	}
	return bytes.Clone(v), true
}

func (s *Store) GetJSON(key string, dst any) bool {
	raw, ok := s.GetRaw(key)
	if !ok {
		return false
	}
	return json.Unmarshal(raw, dst) == nil
}

func (s *Store) SetRaw(key string, val json.RawMessage) SetResult {
	if !IsValidStoreKey(key) {
		return SetResult{Error: "非法键名"}
	}
	if len(val) == 0 {
		return SetResult{Error: "值不能为空"}
	}
	if IsKnownKey(key) {
		vr := ValidateValue(key, val)
		if bad := append(vr.Errors, vr.Dropped...); len(bad) > 0 {
			return SetResult{Error: "值不符合结构要求：" + strings.Join(bad[:min(3, len(bad))], "；")}
		}
		if len(vr.Repaired) > 0 {
			val = vr.Raw
		}
	}
	if len(val) > MaxValueBytes {
		return SetResult{Error: "值超过 5MB 上限，拒绝写入"}
	}
	var chk any
	if err := json.Unmarshal(val, &chk); err != nil {
		return SetResult{Error: "值无法序列化: " + err.Error()}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[key] = bytes.Clone(val)
	s.forgetLocked(key)
	s.dirty = true
	s.scheduleFlushLocked(FlushDebounce)
	return SetResult{OK: true}
}

func (s *Store) SetJSON(key string, v any) SetResult {
	b, err := json.Marshal(v)
	if err != nil {
		return SetResult{Error: "值无法序列化: " + err.Error()}
	}
	return s.SetRaw(key, b)
}

func (s *Store) Remove(key string) SetResult {
	if !IsValidStoreKey(key) {
		return SetResult{Error: "非法键名"}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.rawLocked(key); ok {
		delete(s.data, key)
		s.forgetLocked(key)
		s.dirty = true
		s.scheduleFlushLocked(FlushDebounce)
	}
	return SetResult{OK: true}
}

// Empty reports whether nothing is stored, as when the app starts for the first time.
func (s *Store) Empty() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.data) == 0 && (s.tasks == nil || len(s.tasks.Days) == 0)
}

func (s *Store) Keys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var keys []string
	for k := range s.wholeLocked() {
		if IsValidStoreKey(k) {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return keys
}

func (s *Store) ExportAll() ExportBundle {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := make(map[string]json.RawMessage, len(s.data))
	for k, v := range s.wholeLocked() {
		snap[k] = bytes.Clone(v)
	}
	return ExportBundle{
		App:        "sisyphus",
		Schema:     SchemaVersion,
		ExportedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Backend:    "main",
		Data:       snap,
	}
}

var tagRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

func (s *Store) Backup(tag string) BackupResult {
	defer s.lockFiles()()
	return s.backupLocked(tag)
}

func (s *Store) backupLocked(tag string) BackupResult {
	if s.loadErr != nil {
		return BackupResult{Error: s.loadErr.Error()} // there is nothing in memory worth keeping
	}
	if tag != "" && !tagRe.MatchString(tag) {
		tag = "manual"
	}
	if err := s.fs.MkdirAll(s.backupDir, 0o755); err != nil {
		return BackupResult{Error: "备份目录不可写"}
	}
	_ = s.writeLocked(false)
	stamp := time.Now().Format("20060102-150405")
	dest := ""
	for n := 1; ; n++ {
		name := stamp
		if n > 1 {
			name += fmt.Sprintf("-%d", n) // another one in the same second
		}
		dest = filepath.Join(s.backupDir, fmt.Sprintf("sisy-store-%s-%s.json", name, cmp.Or(tag, "manual")))
		if _, err := s.fs.Stat(dest); err != nil {
			break
		}
	}
	payload, err := serialize(s.wholeLocked())
	if err != nil {
		return BackupResult{Error: err.Error()}
	}
	if err := s.fs.WriteFile(dest, payload, 0o644); err != nil {
		return BackupResult{Error: err.Error()}
	}
	s.pruneBackups()
	return BackupResult{OK: true, Path: dest}
}

// ImportAll validates, backs up once, writes, and verifies on disk with rollback on error.
func (s *Store) ImportAll(raw []byte, mode string) ImportResult {
	if mode == "" {
		mode = "merge"
	}
	if mode != "merge" && mode != "replace" {
		return ImportResult{Error: "非法导入模式：" + mode}
	}
	if len(raw) > MaxBundleBytes {
		return ImportResult{Error: "文件过大"}
	}
	val := ValidateBundle(json.RawMessage(raw))
	if !val.OK {
		if s.log != nil {
			s.log.Warn("导入校验失败（未做任何改动）：", firstRunes(strings.Join(append(val.Errors, val.Details...), "；"), 500))
		}
		return ImportResult{Error: val.Errors[0], Errors: val.Errors}
	}

	defer s.lockFiles()()

	pre := s.backupLocked("pre-import")
	if !pre.OK {
		if s.log != nil {
			s.log.Warn("导入前备份失败，中止导入（数据未动）", pre.Error)
		}
		return ImportResult{Error: "导入前备份失败，已中止：" + pre.Error}
	}

	prev := maps.Clone(s.wholeLocked())
	changes := MigrateData(val.PerKey)
	s.appliedMigrations = append(s.appliedMigrations, changes...)
	next := map[string]json.RawMessage{}
	var hist []HistoryEntry
	if mode == "merge" {
		next, hist = mergeData(prev, val.PerKey)
	} else {
		maps.Copy(next, val.PerKey)
		for k, v := range prev {
			if IsCorruptKey(k) {
				next[k] = v
			}
		}
		hist, _ = decodeHistory(val.PerKey)
	}
	maps.Copy(next, val.Corrupt)
	s.replaceDataLocked(next)
	s.setHistoryLocked(hist)
	s.dirty = true
	if err := s.writeLocked(false); err != nil {
		s.replaceDataLocked(prev)
		s.dirty = true
		_ = s.writeLocked(false)
		if s.log != nil {
			s.log.Warn("导入落盘失败，已回滚：", err)
		}
		return ImportResult{Error: "写入失败已回滚：" + err.Error(), Backup: pre.Path}
	}
	if !s.verifyOnDiskLocked() {
		_ = s.fs.CopyFile(pre.Path, s.file)
		if backRaw, rerr := s.fs.ReadFile(s.file); rerr == nil && storeShapeOk(backRaw) {
			s.adoptParsedLocked(backRaw)
		} else {
			s.replaceDataLocked(prev)
		}
		if s.log != nil {
			s.log.Warn("导入后验证失败，已从导入前备份回滚")
		}
		return ImportResult{Error: "导入后验证失败，已从备份回滚", Backup: pre.Path}
	}
	if s.log != nil {
		s.log.Info(fmt.Sprintf("导入完成 mode=%s", mode))
		if len(val.Dropped) > 0 {
			s.log.Warn("导入时跳过：", firstRunes(strings.Join(val.Dropped, "；"), 2000))
		}
	}
	return ImportResult{
		OK:       true,
		Skipped:  len(val.Dropped),
		Mode:     mode,
		Backup:   pre.Path,
		Summary:  val.Summary,
		Repaired: val.Repaired,
		Verified: true,
	}
}

// Clear removes keys resolved from scopes (nil = all business keys) after a pre-clear backup.
func (s *Store) Clear(scopes []string) ClearResult {
	req := ResolveClearScopes(scopes)
	if len(req.Bad) > 0 {
		return ClearResult{Error: "包含非法分区或键名：" + strings.Join(req.Bad, ", ")}
	}
	defer s.lockFiles()()

	pre := s.backupLocked("pre-clear")
	if !pre.OK {
		return ClearResult{Error: "清空前备份失败：" + pre.Error}
	}
	prev := maps.Clone(s.wholeLocked())
	next := maps.Clone(prev)
	var target []string
	if req.All || len(req.Keys) == 0 {
		for k := range next {
			if IsValidStoreKey(k) {
				target = append(target, k)
			}
		}
	} else {
		target = req.Keys
		if slices.Contains(target, KeyTimerHistory) {
			for k := range next {
				if isHistoryKey(k) && k != KeyTimerHistory {
					target = append(target, k)
				}
			}
		}
	}
	removed := 0
	for _, k := range target {
		if _, exists := next[k]; exists {
			delete(next, k)
			removed++
		}
	}
	s.replaceDataLocked(next)
	s.dirty = true
	if err := s.writeLocked(false); err != nil {
		s.replaceDataLocked(prev)
		s.dirty = true
		_ = s.writeLocked(false)
		return ClearResult{Error: "清空失败已回滚：" + err.Error()}
	}
	return ClearResult{OK: true, Removed: removed, PreBackup: pre.Path}
}

func (s *Store) ListRecovery() RecoveryInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := RecoveryInfo{Corrupt: []string{}, Temp: []string{}, Backups: []string{}}
	if entries, err := s.fs.ReadDir(s.dir); err == nil {
		for _, ent := range entries {
			name := ent.Name()
			if strings.Contains(name, ".corrupt-") {
				out.Corrupt = append(out.Corrupt, name)
			}
			if strings.Contains(name, ".tmp") {
				out.Temp = append(out.Temp, name)
			}
		}
		slices.Sort(out.Corrupt)
		slices.Sort(out.Temp)
	}
	for _, b := range s.backups() {
		out.Backups = append(out.Backups, filepath.Base(b.Path))
	}
	return out
}
