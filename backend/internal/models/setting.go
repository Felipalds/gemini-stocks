package models

import "time"

// Setting is a singleton (ID = 1) holding app-wide configuration the owner can
// edit from the Settings page. It is deliberately a single row (not one row per
// key) so it can grow typed fields (profile, preferences, …) over time.
type Setting struct {
	ID uint `gorm:"primaryKey" json:"id"`
	// IOF rates as fractions, e.g. 0.0038 = 0.38%. Buy and sell differ and change
	// when the government changes them; editing here only affects FUTURE
	// transactions because the effective rate is snapshotted onto each one.
	IOFBuyRate  float64 `json:"iof_buy_rate" gorm:"default:0"`
	IOFSellRate float64 `json:"iof_sell_rate" gorm:"default:0"`

	// Automatic SQLite backups. When BackupEnabled is true a background scheduler
	// takes a consistent snapshot (via "VACUUM INTO") every BackupIntervalHours and
	// keeps the newest BackupRetention files, pruning older ones. BackupLastRun is
	// the timestamp of the last successful snapshot (nil until the first run) and is
	// what the scheduler uses to decide when the next one is due.
	BackupEnabled       bool       `json:"backup_enabled" gorm:"default:false"`
	BackupIntervalHours int        `json:"backup_interval_hours" gorm:"default:24"`
	BackupRetention     int        `json:"backup_retention" gorm:"default:7"`
	BackupLastRun       *time.Time `json:"backup_last_run"`

	UpdatedAt time.Time `json:"updated_at"`
}
