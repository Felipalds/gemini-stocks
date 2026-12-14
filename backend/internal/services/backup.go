package services

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Felipalds/gemini-stocks/internal/models"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// backupPrefix / backupExt bracket the timestamped backup filenames so the
// service can recognise (and prune) only files it created, never the live DB or
// unrelated files that happen to share the directory.
const (
	backupPrefix = "stocks-auto-"
	backupExt    = ".db"
	// backupTimeLayout keeps filenames lexicographically sortable == chronological.
	backupTimeLayout = "20060102-150405"
	// settingsID mirrors handlers.settingsID; the singleton settings row key.
	settingsID = 1
	// tickEvery is how often the scheduler wakes to check whether a backup is due.
	// It is intentionally finer-grained than any sane interval so a freshly-saved
	// shorter interval (or a just-enabled toggle) takes effect promptly.
	tickEvery = 15 * time.Minute
)

// BackupInfo describes one backup file on disk, for the API/UI.
type BackupInfo struct {
	Name      string    `json:"name"`
	SizeBytes int64     `json:"size_bytes"`
	CreatedAt time.Time `json:"created_at"`
}

// BackupService takes consistent snapshots of the SQLite database using
// "VACUUM INTO", which copies the DB inside a single transaction — safe to run
// while the app is serving requests (unlike a raw file copy, which can tear).
type BackupService struct {
	db     *gorm.DB
	logger *zap.SugaredLogger
	dir    string
}

// NewBackupService resolves the backup directory (BACKUP_DIR env, default
// "backups") and ensures it exists.
func NewBackupService(db *gorm.DB, logger *zap.SugaredLogger) *BackupService {
	dir := os.Getenv("BACKUP_DIR")
	if dir == "" {
		dir = "backups"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		logger.Errorw("backup: failed to create backup dir", "dir", dir, "err", err)
	}
	return &BackupService{db: db, logger: logger, dir: dir}
}

// Dir is the directory backups are written to (absolute if possible).
func (s *BackupService) Dir() string {
	if abs, err := filepath.Abs(s.dir); err == nil {
		return abs
	}
	return s.dir
}

// RunBackup writes a new consistent snapshot and prunes old ones to the current
// retention setting. It returns the created file's info.
func (s *BackupService) RunBackup() (BackupInfo, error) {
	name := backupPrefix + time.Now().Format(backupTimeLayout) + backupExt
	dest := filepath.Join(s.dir, name)

	// VACUUM INTO requires the destination not to exist; the timestamped name
	// avoids collisions except for sub-second double-triggers, which we skip.
	if _, err := os.Stat(dest); err == nil {
		return BackupInfo{}, fmt.Errorf("backup %q already exists", name)
	}

	// VACUUM INTO takes a string literal, not a bound parameter, so we embed the
	// path with single quotes escaped. The path is app-controlled (our dir +
	// timestamp), so there is no external input here.
	escaped := strings.ReplaceAll(dest, "'", "''")
	if err := s.db.Exec("VACUUM INTO '" + escaped + "'").Error; err != nil {
		return BackupInfo{}, fmt.Errorf("vacuum into: %w", err)
	}

	fi, err := os.Stat(dest)
	if err != nil {
		return BackupInfo{}, fmt.Errorf("stat backup: %w", err)
	}

	now := time.Now()
	s.db.Model(&models.Setting{}).Where("id = ?", settingsID).Update("backup_last_run", now)

	s.logger.Infow("backup: snapshot written", "file", name, "bytes", fi.Size())
	s.prune()

	return BackupInfo{Name: name, SizeBytes: fi.Size(), CreatedAt: fi.ModTime()}, nil
}

// List returns existing backups, newest first.
func (s *BackupService) List() ([]BackupInfo, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []BackupInfo{}, nil
		}
		return nil, err
	}
	var out []BackupInfo
	for _, e := range entries {
		if e.IsDir() || !s.isBackupName(e.Name()) {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, BackupInfo{Name: e.Name(), SizeBytes: fi.Size(), CreatedAt: fi.ModTime()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

// Path returns the absolute path for a named backup, or an error if the name is
// not a valid backup filename (guards against path traversal in the download
// endpoint).
func (s *BackupService) Path(name string) (string, error) {
	if name != filepath.Base(name) || !s.isBackupName(name) {
		return "", fmt.Errorf("invalid backup name %q", name)
	}
	return filepath.Join(s.dir, name), nil
}

func (s *BackupService) isBackupName(name string) bool {
	return strings.HasPrefix(name, backupPrefix) && strings.HasSuffix(name, backupExt)
}

// prune deletes the oldest backups beyond the retention count. Retention <= 0
// means "keep everything" (never prune).
func (s *BackupService) prune() {
	var st models.Setting
	if err := s.db.First(&st, settingsID).Error; err != nil {
		return
	}
	if st.BackupRetention <= 0 {
		return
	}
	backups, err := s.List()
	if err != nil {
		s.logger.Warnw("backup: prune list failed", "err", err)
		return
	}
	// List is newest-first; delete everything past the retention count.
	for _, b := range backups[min(len(backups), st.BackupRetention):] {
		if err := os.Remove(filepath.Join(s.dir, b.Name)); err != nil {
			s.logger.Warnw("backup: failed to prune", "file", b.Name, "err", err)
			continue
		}
		s.logger.Infow("backup: pruned old snapshot", "file", b.Name)
	}
}

// Start launches the scheduler goroutine. It wakes periodically, and whenever
// backups are enabled and the configured interval has elapsed since the last
// run, it takes a snapshot. Settings are re-read every tick so toggling the
// feature or changing the interval from the UI takes effect without a restart.
func (s *BackupService) Start() {
	go func() {
		s.maybeBackup() // run an initial due-check shortly after boot
		ticker := time.NewTicker(tickEvery)
		defer ticker.Stop()
		for range ticker.C {
			s.maybeBackup()
		}
	}()
}

func (s *BackupService) maybeBackup() {
	var st models.Setting
	if err := s.db.First(&st, settingsID).Error; err != nil {
		return // no settings row yet; nothing to do
	}
	if !st.BackupEnabled {
		return
	}
	interval := time.Duration(st.BackupIntervalHours) * time.Hour
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	if st.BackupLastRun != nil && time.Since(*st.BackupLastRun) < interval {
		return // not due yet
	}
	if _, err := s.RunBackup(); err != nil {
		s.logger.Errorw("backup: scheduled snapshot failed", "err", err)
	}
}
