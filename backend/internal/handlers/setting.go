package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/Felipalds/gemini-stocks/internal/models"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// settingsID is the fixed primary key of the singleton settings row.
const settingsID = 1

type SettingHandler struct {
	DB     *gorm.DB
	Logger *zap.SugaredLogger
}

func NewSettingHandler(db *gorm.DB, logger *zap.SugaredLogger) *SettingHandler {
	return &SettingHandler{DB: db, Logger: logger}
}

// GetSettings returns the singleton settings row, creating it with zero defaults
// on first access. It never returns an error to callers — a missing/broken row
// falls back to a zero-value Setting (IOF 0), which is a safe no-op.
func GetSettings(db *gorm.DB) models.Setting {
	var s models.Setting
	if err := db.First(&s, settingsID).Error; err != nil {
		s = models.Setting{ID: settingsID, UpdatedAt: time.Now()}
		db.Create(&s)
	}
	return s
}

// IOFFor returns the IOF fraction that applies to a transaction of the given type.
func IOFFor(s models.Setting, txType models.TransactionType) float64 {
	if txType == models.Sell {
		return s.IOFSellRate
	}
	return s.IOFBuyRate
}

// EffectiveRate applies the type's IOF to a market rate, giving the all-in rate
// stored on a transaction. Pure function so it is unit-testable.
func EffectiveRate(market float64, s models.Setting, txType models.TransactionType) float64 {
	return market * (1 + IOFFor(s, txType))
}

// Get handles GET /settings
func (h *SettingHandler) Get(w http.ResponseWriter, r *http.Request) {
	s := GetSettings(h.DB)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s)
}

// Update handles PUT /settings
func (h *SettingHandler) Update(w http.ResponseWriter, r *http.Request) {
	// Pointer fields so this is a PARTIAL update: the Settings page saves each
	// section (IOF, backups, …) independently, so only the fields present in the
	// request body are touched — omitted ones keep their stored value.
	var body struct {
		IOFBuyRate          *float64 `json:"iof_buy_rate"`
		IOFSellRate         *float64 `json:"iof_sell_rate"`
		BackupEnabled       *bool    `json:"backup_enabled"`
		BackupIntervalHours *int     `json:"backup_interval_hours"`
		BackupRetention     *int     `json:"backup_retention"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.Logger.Error("Failed to decode settings body", zap.Error(err))
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	s := GetSettings(h.DB)
	if body.IOFBuyRate != nil {
		s.IOFBuyRate = *body.IOFBuyRate
	}
	if body.IOFSellRate != nil {
		s.IOFSellRate = *body.IOFSellRate
	}
	if body.BackupEnabled != nil {
		s.BackupEnabled = *body.BackupEnabled
	}
	if body.BackupIntervalHours != nil {
		s.BackupIntervalHours = *body.BackupIntervalHours
	}
	if body.BackupRetention != nil {
		s.BackupRetention = *body.BackupRetention
	}
	s.UpdatedAt = time.Now()

	if err := h.DB.Save(&s).Error; err != nil {
		h.Logger.Error("Failed to save settings", zap.Error(err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s)
}
