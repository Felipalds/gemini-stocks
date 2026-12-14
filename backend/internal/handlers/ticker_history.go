package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/Felipalds/gemini-stocks/internal/models"
	"github.com/Felipalds/gemini-stocks/internal/services"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type TickerHistoryHandler struct {
	DB      *gorm.DB
	Logger  *zap.SugaredLogger
	Finance *services.FinanceService
}

func NewTickerHistoryHandler(db *gorm.DB, logger *zap.SugaredLogger, finance *services.FinanceService) *TickerHistoryHandler {
	return &TickerHistoryHandler{DB: db, Logger: logger, Finance: finance}
}

// GetHistory handles GET /tickers/history?symbol=BTC/USD
// Returns the stored monthly series ascending by date — always from our DB,
// never calling Yahoo. Symbol is a query param (not a path segment) so pairs
// like BTC/USD survive — Chi leaves %2F undecoded in path params.
func (h *TickerHistoryHandler) GetHistory(w http.ResponseWriter, r *http.Request) {
	symbol := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("symbol")))
	if symbol == "" {
		http.Error(w, "Symbol is required (query param: symbol)", http.StatusBadRequest)
		return
	}

	var rows []models.TickerHistory
	if err := h.DB.Where("symbol = ?", symbol).Order("date asc").Find(&rows).Error; err != nil {
		h.Logger.Error("Failed to fetch ticker history", zap.Error(err))
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	if rows == nil {
		rows = []models.TickerHistory{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(rows)
}

// SyncHistory handles POST /tickers/history/sync?symbol=BTC/USD[&force=1].
// Kept for manual/force use; day-to-day freshness is handled automatically by the
// background job and the lazy sync in GetVariations.
func (h *TickerHistoryHandler) SyncHistory(w http.ResponseWriter, r *http.Request) {
	symbol := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("symbol")))
	if symbol == "" {
		http.Error(w, "Symbol is required (query param: symbol)", http.StatusBadRequest)
		return
	}
	if models.IsLegacyFixedSymbol(symbol) {
		http.Error(w, "Fixed balances have no market history", http.StatusBadRequest)
		return
	}
	force := r.URL.Query().Get("force") == "1"

	synced, skipped, err := SyncSymbolHistory(h.DB, h.Finance, h.Logger, symbol, force)
	if err != nil {
		http.Error(w, "Failed to fetch history from Yahoo Finance", http.StatusBadGateway)
		return
	}
	h.respondSync(w, symbol, synced, skipped)
}

// SyncSymbolHistory fetches the full monthly series from Yahoo and upserts the
// diff (periods at/after the latest stored). It skips the Yahoo call when the
// current month is already stored unless force is set. Shared by the HTTP handler
// and the background sync job so there is no duplicated logic.
func SyncSymbolHistory(db *gorm.DB, finance *services.FinanceService, logger *zap.SugaredLogger, symbol string, force bool) (synced int, skipped bool, err error) {
	// Use the cached ticker's currency to build the right Yahoo symbol (.SA etc.).
	currency := "USD"
	var ticker models.Ticker
	if e := db.First(&ticker, "symbol = ?", symbol).Error; e == nil && ticker.Currency != "" {
		currency = ticker.Currency
	}

	currentPeriod := time.Now().UTC().Format("2006-01")

	latestStored := ""
	var latest models.TickerHistory
	if e := db.Where("symbol = ?", symbol).Order("period desc").First(&latest).Error; e == nil {
		latestStored = latest.Period
	}

	// Skip-guard: already hold the current (still-forming) month → nothing new.
	if !force && latestStored >= currentPeriod {
		return 0, true, nil
	}

	history, err := finance.FetchMonthlyHistory(symbol, currency)
	if err != nil {
		logger.Warnf("Failed to fetch history for %s: %v", symbol, err)
		return 0, false, err
	}

	for _, row := range history {
		if row.Period < latestStored {
			continue
		}
		row.Symbol = symbol
		if e := db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "symbol"}, {Name: "period"}},
			DoUpdates: clause.AssignmentColumns([]string{"date", "close", "currency"}),
		}).Create(&row).Error; e != nil {
			logger.Warnf("Failed to upsert history row %s %s: %v", symbol, row.Period, e)
			continue
		}
		synced++
	}

	logger.Infof("History sync for %s: upserted %d period(s) (series length %d)", symbol, synced, len(history))
	return synced, false, nil
}

// SyncAllOwnedHistory syncs monthly history for every currently owned symbol.
// Called on startup and periodically by the background job.
func SyncAllOwnedHistory(db *gorm.DB, finance *services.FinanceService, logger *zap.SugaredLogger) {
	type ownedRow struct {
		Symbol string
		Net    float64
	}
	var owned []ownedRow
	if err := db.Model(&models.Transaction{}).
		Select("symbol, SUM(CASE WHEN type = 'BUY' THEN quantity ELSE -quantity END) as net").
		Group("symbol").Having("net > 0").Scan(&owned).Error; err != nil {
		logger.Warnf("Background history sync: failed to list owned symbols: %v", err)
		return
	}
	for _, o := range owned {
		if models.IsLegacyFixedSymbol(o.Symbol) {
			continue
		}
		if _, _, err := SyncSymbolHistory(db, finance, logger, o.Symbol, false); err != nil {
			logger.Warnf("Background history sync failed for %s: %v", o.Symbol, err)
		}
		time.Sleep(500 * time.Millisecond) // be gentle with Yahoo
	}
}

func (h *TickerHistoryHandler) respondSync(w http.ResponseWriter, symbol string, synced int, skipped bool) {
	var total int64
	h.DB.Model(&models.TickerHistory{}).Where("symbol = ?", symbol).Count(&total)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"symbol":  symbol,
		"synced":  synced,
		"skipped": skipped,
		"total":   total,
	})
}
