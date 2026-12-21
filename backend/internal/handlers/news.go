package handlers

import (
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/Felipalds/gemini-stocks/internal/models"
	"github.com/Felipalds/gemini-stocks/internal/services"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Per-feed and overall caps keep the response focused and bound outbound requests.
const (
	newsPerSymbol   = 5
	newsMarketItems = 10
	newsTotal       = 40
	newsTTL         = 20 * time.Minute
	newsConcurrency = 6
)

// Whole-response cache so repeated page loads don't re-hit Google/Yahoo (and risk
// rate limits) within the TTL. Guarded by newsMu.
var (
	newsMu      sync.Mutex
	newsCache   []services.NewsItem
	newsCacheAt time.Time
)

type NewsHandler struct {
	DB     *gorm.DB
	Logger *zap.SugaredLogger
	News   *services.NewsService
}

func NewNewsHandler(db *gorm.DB, logger *zap.SugaredLogger, news *services.NewsService) *NewsHandler {
	return &NewsHandler{DB: db, Logger: logger, News: news}
}

// GetNews handles GET /news — headlines for every owned stock plus a general
// market feed, deduped and sorted newest-first. Served from cache within newsTTL.
func (h *NewsHandler) GetNews(w http.ResponseWriter, r *http.Request) {
	newsMu.Lock()
	if newsCache != nil && time.Since(newsCacheAt) < newsTTL {
		cached := newsCache
		newsMu.Unlock()
		writeJSON(w, cached)
		return
	}
	newsMu.Unlock()

	items := h.build()
	storeNewsCache(items)
	writeJSON(w, items)
}

// RefreshNews handles POST /news/refresh — force a rebuild from the feeds,
// bypassing the TTL (the "Refresh" button on the News page). Updates the cache so
// subsequent GETs serve the fresh set.
func (h *NewsHandler) RefreshNews(w http.ResponseWriter, r *http.Request) {
	items := h.build()
	storeNewsCache(items)
	writeJSON(w, items)
}

// storeNewsCache caches a non-empty result. A transient total failure returns []
// and is NOT cached, so the next request retries instead of serving empty for the
// whole TTL.
func storeNewsCache(items []services.NewsItem) {
	if len(items) == 0 {
		return
	}
	newsMu.Lock()
	newsCache = items
	newsCacheAt = time.Now()
	newsMu.Unlock()
}

// build fetches and assembles the full news set from scratch (cache miss).
func (h *NewsHandler) build() []services.NewsItem {
	symbols := h.ownedSymbols()

	var (
		mu      sync.Mutex
		all     []services.NewsItem
		wg      sync.WaitGroup
		sem     = make(chan struct{}, newsConcurrency)
		currMap = txCurrencyBySymbol(h.DB)
	)

	for _, sym := range symbols {
		wg.Add(1)
		sem <- struct{}{}
		go func(symbol string) {
			defer wg.Done()
			defer func() { <-sem }()
			items := h.News.FetchForSymbol(symbol, currMap[symbol], newsPerSymbol)
			mu.Lock()
			all = append(all, items...)
			mu.Unlock()
		}(sym)
	}

	// General market feed runs alongside the per-symbol fetches.
	wg.Add(1)
	go func() {
		defer wg.Done()
		market := h.News.FetchMarket(newsMarketItems)
		mu.Lock()
		all = append(all, market...)
		mu.Unlock()
	}()

	wg.Wait()

	all = services.DedupeNews(all)
	sort.SliceStable(all, func(i, j int) bool {
		return all[i].PubDate.After(all[j].PubDate)
	})
	if len(all) > newsTotal {
		all = all[:newsTotal]
	}
	if all == nil {
		all = []services.NewsItem{}
	}
	return all
}

// ownedSymbols returns symbols with a positive net position, excluding legacy
// fixed-balance rows (same query as GetVariations).
func (h *NewsHandler) ownedSymbols() []string {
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
		h.Logger.Error("Failed to compute owned symbols for news", zap.Error(err))
		return nil
	}
	out := make([]string, 0, len(owned))
	for _, o := range owned {
		if models.IsLegacyFixedSymbol(o.Symbol) {
			continue
		}
		out = append(out, o.Symbol)
	}
	return out
}
