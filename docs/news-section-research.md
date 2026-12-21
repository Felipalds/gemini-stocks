# News Section — Research & Implementation Plan

> Status: **news feed IMPLEMENTED** (2026-12-14). Created 2026-11-17.
> Decisions locked in with the project owner:
> - **Source approach:** Keyless hybrid RSS (Google News + Yahoo), no API key.
> - **Scope:** Per-owned-stock headlines **and** a general market/finance feed.
>
> **Shipped:** `services/news.go` (RSS fetch/parse + routing), `handlers/news.go`
> (`GET /news`, 20-min whole-response cache, bounded fan-out, dedupe/sort/cap),
> route wired in `main.go`; frontend feed in `News.tsx` (`NewsItem` type,
> `formatRelativeTime`). Per-item **ticker chip filters** the feed. Tests in
> `services/news_test.go`. **Still a placeholder:** the "Next dividends" card.
>
> **2026-12-14 source re-check:** Google News still returns ~100 items/query
> (pt-BR and en-US). Yahoo per-ticker now returns items for `PETR4.SA` too (~19)
> but in **English** — so BR routing stays on Google News pt-BR for language/quality.

---

## 1. Goal

Fill in the two placeholder cards on the News page (`frontend/src/pages/News.tsx`,
currently "coming soon"): a **News** feed about the stocks you own plus the broader
market, staying true to the project's keyless, Yahoo-based data philosophy (no API
keys, no signup).

---

## 2. Source options researched

### Option A — Yahoo per-ticker RSS (keyless)
`https://feeds.finance.yahoo.com/rss/2.0/headline?s=<SYMBOL>&region=US&lang=en-US`

- ✅ Live and working — `AAPL` returned **17 items** (tags: `title`, `link`,
  `pubDate`, `description`, `guid`).
- ✅ No API key; same philosophy as the existing price/chart integration.
- ❌ **Empty for Brazilian `.SA` tickers** — `PETR4.SA` returned **0 items**.
  Dealbreaker on its own because the portfolio holds BRL stocks.
- ⚠️ Yahoo's *site-wide* news RSS (`/news/rssindex`, `/rss/topstories`) now 404s;
  only the per-ticker headline feed survives. Licensed "non-commercial use only."

### Option B — Google News RSS (keyless)
`https://news.google.com/rss/search?q=<query>&hl=pt-BR&gl=BR&ceid=BR:pt-419`

- ✅ Live and working — `PETR4 Petrobras` returned **55+ items** from Estadão,
  InfoMoney, Valor Investe.
- ✅ No API key; covers US **and** BR; each item has a `<source>` publisher name
  (tags: `title`, `link`, `guid`, `pubDate`, `description`, `source url=...`).
- ✅ Works for a general-market query too (any free-text search).
- ⚠️ Links go through a Google redirect URL (resolve fine in a browser). Relevance
  depends on query terms (symbol vs. company name).

### Option C — Keyed APIs (Finnhub / Marketaux) — NOT chosen
- Finnhub: free 60 req/min, but company-news is North-America-focused → weak Brazil
  coverage.
- Marketaux: free tier, 80+ markets incl. Brazil, entity-level **sentiment** in JSON.
- ❌ Both require an API key + signup; free tiers have daily caps. Rejected to keep
  the project keyless. (Revisit only if structured sentiment becomes a requirement.)

---

## 3. Chosen approach — keyless hybrid RSS

| Ticker kind              | Source(s)                                             |
| ------------------------ | ----------------------------------------------------- |
| BRL (`.SA`)              | Google News RSS `hl=pt-BR&gl=BR` (Yahoo RSS is empty) |
| USD / crypto             | Yahoo per-ticker RSS **+** Google News `en-US`        |
| General market section   | Google News query (e.g. "mercado financeiro" / "stock market") |

Routing reuses the existing currency / `buildYahooSymbol` distinction in
`backend/internal/services/finance.go` (BRL → `.SA`, crypto → `BTC-USD`, else USD).

---

## 4. Relevant code facts (grounding)

- **Owned symbols** are already resolved by this query (used by `GetVariations` and
  `SyncAllOwnedHistory`), which `/news` will reuse, skipping `IsLegacyFixedSymbol`:
  ```sql
  SELECT symbol, SUM(CASE WHEN type='BUY' THEN quantity ELSE -quantity END) AS net
  FROM transactions GROUP BY symbol HAVING net > 0
  ```
- The `Ticker` model (`models/ticker.go`) has **no company-name field** (only
  `Symbol`, `Price`, `DayChangePercent`, `Tags`, `Category`, `Currency`,
  `UpdatedAt`). Symbol-only Google queries are slightly noisier but worked in
  testing (`PETR4`). Optional future `Name` column would sharpen queries.
- There is an existing throttle/cache pattern to mirror for news
  (`historySyncMu` + TTL in `handlers/variation.go`; `lazyHistoryTTL = 6h`).
- All outbound Yahoo calls set a `Mozilla/5.0` User-Agent (required or Yahoo 403s);
  news fetches will do the same.

---

## 5. Implementation plan

### Backend
1. **`services/news.go`** — RSS fetch + parse with Go's `encoding/xml`:
   - `fetchGoogleNews(query, hl, gl) ([]NewsItem, error)`
   - `fetchYahooNews(symbol, currency) ([]NewsItem, error)` (US tickers only)
   - `NewsItem{ Title, Link, Source, PubDate (time.Time), Symbol, Summary }`
2. **`handlers/news.go`** — `GET /news`:
   - Resolve owned symbols (query above) + one general-market query.
   - Fan out per ticker to the routed source(s).
   - **Dedupe** (by link/title), **sort newest-first**, **cap** (~5/ticker, ~40 total).
   - **In-memory cache** with ~20 min TTL (mirror `variation.go` pattern) to avoid
     rate-limits and repeated-page-load hammering.
   - Graceful per-feed error skipping (log + continue, like history sync).
3. **`main.go`** — wire the `/news` route. (Optional later: background prefetch
   mirroring `SyncAllOwnedHistory`.)

### Frontend
1. **`types/index.ts`** — add `NewsItem` interface.
2. **`News.tsx`** — replace the two "coming soon" cards:
   - Main column: headline list — source badge · relative time · ticker chip ·
     title (opens in a new tab via the Google redirect).
   - Per-ticker filter; loading / empty states.
3. **`lib/format.ts`** — small relative-time helper ("2h ago").

### Robustness / tradeoffs
- No built-in sentiment (consequence of the keyless choice).
- Google links are redirect URLs (fine in-browser, open in new tab).
- Symbol-only queries until/unless a `Name` column is added.

---

## 6. Suggested build order
1. Backend `services/news.go` + `handlers/news.go` + route.
2. Verify with `curl` against the running server (owner runs the backend; do not
   start another instance on port 8080).
3. Wire up the frontend News page.

---

## 7. Sources
- Yahoo per-ticker RSS still works; site-wide feeds 404 — https://feeder.co/knowledge-base/rss-content/yahoo-news-rss-feeds/
- Yahoo Finance API guide / search endpoint — https://scrapfly.io/blog/posts/guide-to-yahoo-finance-api
- Finnhub market-news API — https://finnhub.io/docs/api/market-news
- Marketaux free finance news API — https://www.marketaux.com/
- Best free stock news APIs compared (2026) — https://newsdata.io/blog/best-stock-news-api/
