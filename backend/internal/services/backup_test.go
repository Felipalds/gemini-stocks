package services

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Felipalds/gemini-stocks/internal/models"
	"go.uber.org/zap"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newTestService(t *testing.T) (*BackupService, *gorm.DB) {
	t.Helper()
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "test.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&models.Setting{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	// Seed the singleton so RunBackup can stamp backup_last_run and prune.
	db.Create(&models.Setting{ID: settingsID, BackupRetention: 2})

	svc := &BackupService{db: db, logger: zap.NewNop().Sugar(), dir: filepath.Join(tmp, "backups")}
	if err := os.MkdirAll(svc.dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	return svc, db
}

func TestRunBackupWritesConsistentSnapshot(t *testing.T) {
	svc, db := newTestService(t)

	info, err := svc.RunBackup()
	if err != nil {
		t.Fatalf("RunBackup: %v", err)
	}
	if info.SizeBytes <= 0 {
		t.Fatalf("expected non-empty backup, got %d bytes", info.SizeBytes)
	}

	// The snapshot must be a valid SQLite DB with the migrated schema.
	backupPath := filepath.Join(svc.dir, info.Name)
	bdb, err := gorm.Open(sqlite.Open(backupPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	if !bdb.Migrator().HasTable(&models.Setting{}) {
		t.Fatalf("backup missing settings table")
	}

	// backup_last_run should be stamped.
	var st models.Setting
	db.First(&st, settingsID)
	if st.BackupLastRun == nil {
		t.Fatalf("expected backup_last_run to be set")
	}
}

func TestPruneKeepsRetentionNewest(t *testing.T) {
	svc, _ := newTestService(t) // retention = 2

	// Create 4 backups with distinct, increasing timestamps.
	for i := 0; i < 4; i++ {
		name := backupPrefix + time.Now().Add(time.Duration(i)*time.Hour).Format(backupTimeLayout) + backupExt
		if err := os.WriteFile(filepath.Join(svc.dir, name), []byte("x"), 0o644); err != nil {
			t.Fatalf("seed backup: %v", err)
		}
	}
	// Also drop an unrelated file that must never be pruned or listed.
	if err := os.WriteFile(filepath.Join(svc.dir, "keepme.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	svc.prune()

	list, err := svc.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 backups after prune, got %d", len(list))
	}
	if _, err := os.Stat(filepath.Join(svc.dir, "keepme.txt")); err != nil {
		t.Fatalf("unrelated file was removed: %v", err)
	}
}

func TestPathRejectsTraversal(t *testing.T) {
	svc, _ := newTestService(t)
	bad := []string{"../secret.db", "stocks-auto-x/../../etc/passwd", "notabackup.txt", "/etc/passwd"}
	for _, name := range bad {
		if _, err := svc.Path(name); err == nil {
			t.Fatalf("expected Path(%q) to be rejected", name)
		}
	}
	good := backupPrefix + "20200101-000000" + backupExt
	if _, err := svc.Path(good); err != nil {
		t.Fatalf("expected Path(%q) to be accepted: %v", good, err)
	}
}
