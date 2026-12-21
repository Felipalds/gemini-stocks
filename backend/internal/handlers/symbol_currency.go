package handlers

import (
	"github.com/Felipalds/gemini-stocks/internal/models"
	"gorm.io/gorm"
)

// The transaction currency is the reliable source for Yahoo symbol routing (the
// `.SA` suffix) and display — the ticker cache's `currency` can be stale/wrong
// (e.g. a US stock left tagged BRL), which produces bad symbols like `AAPL.SA`.

// txCurrencyBySymbol maps each transacted symbol to the currency of its most
// recent transaction (newer rows overwrite older); empty codes default to USD.
func txCurrencyBySymbol(db *gorm.DB) map[string]string {
	type row struct {
		Symbol   string
		Currency string
	}
	var rows []row
	db.Model(&models.Transaction{}).
		Select("symbol, currency").
		Order("date asc").
		Scan(&rows)

	m := make(map[string]string, len(rows))
	for _, r := range rows {
		m[r.Symbol] = normalizeCurrency(r.Currency) // ascending → newest wins
	}
	return m
}

// txCurrencyForSymbol returns the currency of a symbol's most recent transaction,
// defaulting to USD when there is none.
func txCurrencyForSymbol(db *gorm.DB, symbol string) string {
	var tx models.Transaction
	if err := db.Where("symbol = ?", symbol).Order("date desc").First(&tx).Error; err == nil {
		return normalizeCurrency(tx.Currency)
	}
	return "USD"
}
