package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Felipalds/gemini-stocks/internal/models"
	"github.com/Felipalds/gemini-stocks/internal/services"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Throttle lazy history syncs so repeated page loads don't hammer Yahoo.
var (
	historySyncMu sync.Mutex
	historySyncAt = map[string]time.Time{}
)

const lazyHistoryTTL = 6 * time.Hour

type VariationHandler struct {
	DB      *gorm.DB
	Logger  *zap.SugaredLogger
	Finance *services.FinanceService
}

func NewVariationHandler(db *gorm.DB, logger *zap.SugaredLogger, finance *services.FinanceService) *VariationHandler {
	return &VariationHandler{DB: db, Logger: logger, Finance: finance}
}

// Variation is the price movement of one owned ticker over three horizons.
// Monthly/Yearly are pointers so "no history" serializes as null (not 0%).
type Variation struct {
	Symbol   string   `json:"symbol"`
	Price    float64  `json:"price"`
	Currency string   `json:"currency"`
	Daily    float64  `json:"daily"`   // day change %, from the price cache
	Monthly  *float64 `json:"monthly"` // % vs ~1 month ago, from stored history
	Yearly   *float64 `json:"yearly"`  // % vs ~12 months ago, from stored history
}

// monthKey returns the "YYYY-MM" period `offset` months from t.
func monthKey(t time.Time, offset int) string {
	d := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, offset, 0)
	return d.Format("2006-01")
}

// closeOnOrBefore returns the close of the latest history row whose period is <=
// target (rows must be ascending by period). Handles gaps (holidays/missing months).
func closeOnOrBefore(rows []models.TickerHistory, target string) (float64, bool) {
	val, ok := 0.0, false
	for _, r := range rows {
		if r.Period <= target && r.Close > 0 {
			val, ok = r.Close, true
		}
	}
	return val, ok
}

func pctChange(now, old float64) *float64 {
	if old <= 0 {
		return nil
	}
	v := (now - old) / old * 100
	return &v
}

// GetVariations handles GET /tickers/variations — for every owned symbol, the
// daily (from the price cache), monthly and yearly (from stored history) price
// moves. DB-only; no Yahoo calls (the sparkline is fetched separately).
func (h *VariationHandler) GetVariations(w http.ResponseWriter, r *http.Request) {
	type ownedRow struct {
		Symbol string
		Net    float64
	}
	var owned []ownedRow
	if err := h.DB.Model(&models.Transaction{}).
		Select("symbol, SUM(CASE WHEN type = 'BUY' THEN quantity ELSE -quantity END) as net").
		Group("symbol").
		Having("net > 0").
		Scan(&owned).Error; err != nil {
		h.Logger.Error("Failed to compute owned symbols", zap.Error(err))
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	now := time.Now().UTC()
	// Currency per symbol from transactions (reliable), not the ticker cache.
	currByTx := txCurrencyBySymbol(h.DB)
	out := make([]Variation, 0, len(owned))
	for _, o := range owned {
		if models.IsLegacyFixedSymbol(o.Symbol) {
			continue
		}

		currency := currByTx[o.Symbol]
		if currency == "" {
			currency = "USD"
		}
		v := Variation{Symbol: o.Symbol, Currency: currency}

		var ticker models.Ticker
		if err := h.DB.First(&ticker, "symbol = ?", o.Symbol).Error; err == nil {
			v.Price = ticker.Price
			v.Daily = ticker.DayChangePercent
		}

		var hist []models.TickerHistory
		h.DB.Where("symbol = ?", o.Symbol).Order("period asc").Find(&hist)
		if v.Price > 0 && len(hist) > 0 {
			if c, ok := closeOnOrBefore(hist, monthKey(now, -1)); ok {
				v.Monthly = pctChange(v.Price, c)
			}
			if c, ok := closeOnOrBefore(hist, monthKey(now, -12)); ok {
				v.Yearly = pctChange(v.Price, c)
			}
		}

		// Keep history fresh automatically (replaces the manual sync button):
		// fire a throttled background sync so new/stale symbols fill in on view.
		h.maybeSyncHistory(o.Symbol)

		out = append(out, v)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}

// maybeSyncHistory kicks a background monthly-history sync for a symbol at most
// once per lazyHistoryTTL, so visiting the News page keeps history current
// without a manual sync button.
func (h *VariationHandler) maybeSyncHistory(symbol string) {
	historySyncMu.Lock()
	if last, ok := historySyncAt[symbol]; ok && time.Since(last) < lazyHistoryTTL {
		historySyncMu.Unlock()
		return
	}
	historySyncAt[symbol] = time.Now()
	historySyncMu.Unlock()

	go func() {
		if _, _, err := SyncSymbolHistory(h.DB, h.Finance, h.Logger, symbol, false); err != nil {
			h.Logger.Warnf("Lazy history sync failed for %s: %v", symbol, err)
		}
	}()
}

// GetIntraday handles GET /tickers/intraday?symbol=X[&tf=daily|monthly|yearly] —
// the price series backing a News-page sparkline, scoped to the requested
// timeframe (default daily). Live Yahoo fetch, not stored.
func (h *VariationHandler) GetIntraday(w http.ResponseWriter, r *http.Request) {
	symbol := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("symbol")))
	if symbol == "" {
		http.Error(w, "Symbol is required (query param: symbol)", http.StatusBadRequest)
		return
	}
	if models.IsLegacyFixedSymbol(symbol) {
		http.Error(w, "Fixed balances have no market history", http.StatusBadRequest)
		return
	}

	// Map the UI timeframe to a Yahoo interval/range so the sparkline matches the
	// selected period (not always today's intraday).
	interval, rng := "5m", "1d"
	switch r.URL.Query().Get("tf") {
	case "monthly":
		interval, rng = "1d", "1mo"
	case "yearly":
		interval, rng = "1wk", "1y"
	}

	// Route by the transaction currency (reliable) — not the ticker cache, which
	// can be stale and yield bad symbols like AAPL.SA for a US stock.
	currency := txCurrencyForSymbol(h.DB, symbol)

	points, quoteCurrency, err := h.Finance.FetchIntraday(symbol, currency, interval, rng)
	if err != nil {
		h.Logger.Warnf("Failed to fetch intraday for %s: %v", symbol, err)
		http.Error(w, "Failed to fetch intraday data", http.StatusBadGateway)
		return
	}
	if quoteCurrency != "" {
		currency = quoteCurrency
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"symbol":   symbol,
		"currency": currency,
		"points":   points,
	})
}
