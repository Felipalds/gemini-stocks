package services

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.uber.org/zap"
)

// Default keyless RSS endpoints. Overridable via env (GOOGLE_NEWS_RSS_BASE_URL /
// YAHOO_NEWS_RSS_BASE_URL) — only the host/path base; query params are built below.
const (
	defaultGoogleNewsRSSBaseURL = "https://news.google.com/rss/search"
	defaultYahooNewsRSSBaseURL  = "https://feeds.finance.yahoo.com/rss/2.0/headline"
)

// NewsService fetches stock/market headlines from keyless RSS feeds (Google News
// + Yahoo Finance), matching the project's no-API-key philosophy. Routing mirrors
// buildYahooSymbol: BRL (.SA) stocks use Google News pt-BR (Yahoo's per-ticker feed
// is weak/English for Brazil); USD stocks and crypto use Yahoo's per-ticker feed
// plus Google News en-US.
type NewsService struct {
	Logger        *zap.SugaredLogger
	client        *http.Client
	googleBaseURL string
	yahooBaseURL  string
}

func NewNewsService(logger *zap.SugaredLogger) *NewsService {
	return &NewsService{
		Logger:        logger,
		client:        &http.Client{Timeout: 12 * time.Second},
		googleBaseURL: envOr("GOOGLE_NEWS_RSS_BASE_URL", defaultGoogleNewsRSSBaseURL),
		yahooBaseURL:  envOr("YAHOO_NEWS_RSS_BASE_URL", defaultYahooNewsRSSBaseURL),
	}
}

// NewsItem is a single headline. Symbol is the owned ticker it was fetched for,
// or "" for the general market feed.
type NewsItem struct {
	Title     string    `json:"title"`
	Link      string    `json:"link"`
	Source    string    `json:"source"`
	SourceURL string    `json:"source_url"` // publisher site, for favicon lookup
	Summary   string    `json:"summary"`
	Symbol    string    `json:"symbol"`
	PubDate   time.Time `json:"pub_date"`
}

// rssFeed/rssItem capture the subset of RSS 2.0 we use. Google News items carry a
// <source url="...">Publisher</source>; Yahoo items do not (we label those Yahoo).
type rssFeed struct {
	Channel struct {
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	PubDate     string `xml:"pubDate"`
	Description string `xml:"description"`
	Source      struct {
		Name string `xml:",chardata"`
		URL  string `xml:"url,attr"`
	} `xml:"source"`
}

// fetchRSS GETs an RSS URL (with the browser UA Yahoo/Google expect) and parses it.
func (s *NewsService) fetchRSS(feedURL string) ([]rssItem, error) {
	req, err := http.NewRequest(http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("feed returned status %d", resp.StatusCode)
	}

	var feed rssFeed
	if err := xml.NewDecoder(resp.Body).Decode(&feed); err != nil {
		return nil, err
	}
	return feed.Channel.Items, nil
}

// googleNews fetches a Google News RSS search in the given locale.
func (s *NewsService) googleNews(query, hl, gl, ceid string) ([]NewsItem, error) {
	u := fmt.Sprintf(
		"%s?q=%s&hl=%s&gl=%s&ceid=%s",
		s.googleBaseURL, url.QueryEscape(query), hl, gl, url.QueryEscape(ceid),
	)
	items, err := s.fetchRSS(u)
	if err != nil {
		return nil, err
	}
	out := make([]NewsItem, 0, len(items))
	for _, it := range items {
		src := strings.TrimSpace(it.Source.Name)
		if src == "" {
			src = "Google News"
		}
		out = append(out, NewsItem{
			Title:     strings.TrimSpace(it.Title),
			Link:      strings.TrimSpace(it.Link),
			Source:    src,
			SourceURL: strings.TrimSpace(it.Source.URL),
			Summary:   stripHTML(it.Description),
			PubDate:   parsePubDate(it.PubDate),
		})
	}
	return out, nil
}

// yahooNews fetches Yahoo Finance's per-ticker headline feed (English).
func (s *NewsService) yahooNews(yahooSymbol string) ([]NewsItem, error) {
	u := fmt.Sprintf(
		"%s?s=%s&region=US&lang=en-US",
		s.yahooBaseURL, url.QueryEscape(yahooSymbol),
	)
	items, err := s.fetchRSS(u)
	if err != nil {
		return nil, err
	}
	out := make([]NewsItem, 0, len(items))
	for _, it := range items {
		title := strings.TrimSpace(it.Title)
		// Yahoo prefixes a feed-header item ("Yahoo! Finance: X News") — skip it.
		if title == "" || strings.HasPrefix(title, "Yahoo! Finance:") {
			continue
		}
		out = append(out, NewsItem{
			Title:     title,
			Link:      strings.TrimSpace(it.Link),
			Source:    "Yahoo Finance",
			SourceURL: "https://finance.yahoo.com",
			Summary:   stripHTML(it.Description),
			PubDate:   parsePubDate(it.PubDate),
		})
	}
	return out, nil
}

// FetchForSymbol returns up to `limit` recent headlines for one owned symbol,
// routed by its currency. Errors on an individual feed are logged and skipped so
// one bad feed never fails the whole symbol.
func (s *NewsService) FetchForSymbol(symbol, currency string, limit int) []NewsItem {
	var items []NewsItem

	switch {
	case strings.Contains(symbol, "/"):
		// Crypto (e.g. BTC/USD): Yahoo pair feed + Google en-US on the base asset.
		base := strings.SplitN(symbol, "/", 2)[0]
		if y, err := s.yahooNews(buildYahooSymbol(symbol, currency)); err != nil {
			s.Logger.Warnf("Yahoo news failed for %s: %v", symbol, err)
		} else {
			items = append(items, y...)
		}
		if g, err := s.googleNews(base+" crypto", "en-US", "US", "US:en"); err != nil {
			s.Logger.Warnf("Google news failed for %s: %v", symbol, err)
		} else {
			items = append(items, g...)
		}

	case strings.EqualFold(currency, "BRL") || strings.HasSuffix(symbol, ".SA"):
		// Brazilian stocks: Google News pt-BR (Yahoo's .SA feed is English/weak).
		query := strings.TrimSuffix(symbol, ".SA")
		if g, err := s.googleNews(query, "pt-BR", "BR", "BR:pt-419"); err != nil {
			s.Logger.Warnf("Google news failed for %s: %v", symbol, err)
		} else {
			items = append(items, g...)
		}

	default:
		// US stocks: Yahoo per-ticker feed + Google en-US.
		if y, err := s.yahooNews(buildYahooSymbol(symbol, currency)); err != nil {
			s.Logger.Warnf("Yahoo news failed for %s: %v", symbol, err)
		} else {
			items = append(items, y...)
		}
		if g, err := s.googleNews(symbol+" stock", "en-US", "US", "US:en"); err != nil {
			s.Logger.Warnf("Google news failed for %s: %v", symbol, err)
		} else {
			items = append(items, g...)
		}
	}

	for i := range items {
		items[i].Symbol = symbol
	}
	// Dedupe within the symbol before capping (Yahoo+Google can overlap).
	return sortAndCap(DedupeNews(items), limit)
}

// FetchMarket returns up to `limit` general market/finance headlines (pt-BR).
func (s *NewsService) FetchMarket(limit int) []NewsItem {
	g, err := s.googleNews("mercado financeiro ações", "pt-BR", "BR", "BR:pt-419")
	if err != nil {
		s.Logger.Warnf("Google market news failed: %v", err)
		return nil
	}
	return sortAndCap(g, limit)
}
