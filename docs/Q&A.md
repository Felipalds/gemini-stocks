# Q&A — Project Design Decisions & Memory

> **Purpose:** This is a *living document*. It records the questions asked during
> development, the decisions made, and the current real state of the project.
> It exists mainly so that (1) an LLM assistant can quickly load the "why" behind
> the design, and (2) the project owner can remember past decisions.
>
> **⚠️ KEEP THIS UPDATED AT ALL TIMES.** Whenever a design decision is made,
> a question is answered, or a fact about how the system works is discovered,
> add/update an entry here in the same change.

_Last updated: 2026-12-14 (News feed implemented — keyless hybrid RSS)._

---

## Topic: Automatic SQLite backups

### Goal
Protect the single-file SQLite database against accidental loss/corruption with
scheduled, consistent snapshots the owner controls from the Settings page — plus
on-demand backup and download.

### Q: How are snapshots taken safely while the app is running?
**A: `VACUUM INTO`.** The backend runs `VACUUM INTO '<file>'`, which copies the
whole database inside a single transaction. Unlike a raw file copy (`cp`), it can
never produce a torn/half-written file, so it is safe to run concurrently with
normal request traffic. Implemented in `internal/services/backup.go`.

### Q: Where do backups live and how are they named?
**A:** Directory from `BACKUP_DIR` env, default `backups/` (relative to the backend
working dir). Files are `stocks-auto-<YYYYMMDD-HHMMSS>.db`. The timestamp makes the
filename both unique and lexicographically == chronologically sortable. Only files
matching that prefix/suffix are ever listed or pruned, so the live `stocks.db`,
manual copies, and unrelated files are never touched.

### Q: What settings control it, and where are they stored?
**A:** Three new fields on the singleton `Setting` row (not env, editable from the
UI): `backup_enabled` (bool), `backup_interval_hours` (int, default 24),
`backup_retention` (int, default 7 — number of newest files to keep; `0` = keep
forever). `backup_last_run` (nullable time) records the last successful snapshot and
drives the scheduler's "is it due?" check. `PUT /settings` is a **partial** update
(pointer fields) so each Settings section saves independently without clobbering the
others.

### Q: How does the scheduler work?
**A:** A goroutine started in `main.go` (`backupService.Start()`) wakes every 15 min,
re-reads settings each tick (so toggling/changing the interval takes effect without a
restart), and takes a snapshot when `backup_enabled` is true and
`now - backup_last_run >= interval`. After each snapshot it prunes files beyond the
retention count. Disabled by default — nothing happens until the owner turns it on.

### Q: What are the HTTP endpoints?
**A:**
- `GET /backups` — list snapshots (newest first) + the resolved backup dir.
- `POST /backups` — take a snapshot immediately.
- `GET /backups/download/{name}` — stream a backup file. The name is validated
  against the backup naming pattern and `filepath.Base` to block path traversal.

### Q: Anything on the frontend?
**A:** An "Automatic backups" card on the Settings page: an enable toggle (a
hand-rolled `ui/switch.tsx`, since `@radix-ui/react-switch` isn't installed),
interval/retention inputs, "Save schedule", "Back up now", and a list of recent
backups with download links. Last-run and file timestamps show date **and** time
(backups can be taken several times a day).

---

## Topic: Dollar cost / purchase-day exchange rate ("closest to reality")

### Goal
Record the **real BRL cost** of every foreign-currency purchase, so "total
invested" and "profit" reflect reais actually spent and earned — including the
currency (FX) gain — instead of being reconstructed with *today's* exchange rate.

### Q: When I buy US stocks, how is it saved today? Which dollar rate?
**A (current state):** A US buy is a plain `Transaction` row with `Price` stored
verbatim in its `Currency` (defaults to `USD`). **No exchange rate is stored on
the transaction.** Conversion to BRL happens only at *read time* using the single
*current* cached USD→BRL rate (the one `USD` row in the `currencies` table; falls
back to a hardcoded `5.5`). So historical FX on the purchase date is currently lost.

### Q: Should the stored purchase-day rate drive cost basis & PnL, or just be recorded?
**A: Drive cost basis & PnL.**
- Cost / "invested" (BRL) uses the **historical** purchase-day rate.
- Current market value (BRL) keeps using **today's** rate (what it's worth now).
- Effect: "invested" typically drops to what was really paid; PnL typically rises
  because the FX gain becomes visible. Market value is unchanged.

### Q: What IOF should be applied to the auto-fetched rate?
**A: Fixed, configurable, buy ≠ sell.**
- IOF rates are stored in the **database** (not `.env`), editable from a Settings page.
- Buy and sell have **different** IOF rates.
- The effective rate (FX × (1 + IOF)) is **snapshotted onto each transaction at
  creation**, so changing IOF later (e.g. when the government changes it) only
  affects *future* transactions — history stays correct.

### Q: Where is the rate stored? New table per transaction?
**A: No new per-transaction table.** A single new column on the existing
`transactions` table: `exchange_rate` = the effective all-in USD→BRL rate actually
paid (FX + IOF + spread). `1.0` for BRL transactions.

### Q: AutoMigrate makes existing rows default to 0 — won't that zero out BRL totals?
**A: Yes, so `0` is never used as a multiplier.** Everywhere (backend `GetAll` and
all frontend cost-basis sites) the rule is:
`rate = exchange_rate > 0 ? exchange_rate : currentDollarRate`.
A `0`/unset row transparently falls back to today's rate (= today's behavior),
never multiply-by-zero. `0` only ever means "old row, not yet backfilled".

### Q: How should the rate be captured for NEW transactions?
**A: Auto-fetched, with IOF added, editable.**
- Backend fetches the historical USD→BRL rate for the transaction's date,
  applies the configured IOF (buy/sell), and that becomes the default.
- On the (USD) transaction form the rate is **shown and editable**, so the owner
  can overwrite it with the exact rate from the broker note (nota de corretagem) —
  the single most accurate source. This makes historical-IOF drift irrelevant.

### Q: How are already-saved transactions handled?
**A: Auto-estimate, then editable.**
- A one-time, idempotent, re-runnable backfill (`POST /transactions/backfill-rates`)
  fills only rows with `exchange_rate == 0`, using the historical FX close on/before
  each transaction's `Date` (stepping back to the previous business day for
  weekends/holidays) × current IOF.
- The owner then hand-corrects any that matter from broker notes via the edit form.
- FX is the dominant driver (~10% swings); IOF is ~0.38%, so applying current IOF
  to old rows is a negligible approximation (and editable).

### Q: And Bitcoin transactions? How are they stored today?
**A (current state):** BTC is stored as `symbol = "BTC/USD"`, `currency = "USD"`,
`price` = BTC price in dollars, `quantity` = fractional BTC. Oldest buys go back to
**2021** (when USD≈5.2–5.7, so date-accurate FX matters a lot).
**Implication:** BTC is USD-denominated and needs the *same* treatment as US stocks —
no special code. Uniform rule:
- `currency == USD` (US stocks **and** BTC/USD) → historical FX × (1 + IOF), editable.
- `currency == BRL` → rate = 1 (already real; no FX, no IOF).

Data snapshot at time of writing: 149 USD transactions, 24 BRL. The BTC-specific
code in `finance.go` (`GetExchangeRate`) is for *valuing holdings*, not transaction
cost, and is not involved here.

---

## Topic: Currency view toggle (BRL ⇄ USD)

### Q: Can the dashboard show values in both BRL and USD, with a button to switch?
**A: Yes — a global default toggle plus a per-card override.**
- A **global** BRL⇄USD toggle lives in the header (`DashboardLayout`), stored in
  `AppContext` next to `hideValues` (`currencyView: "BRL" | "USD"`). It flips the
  whole dashboard: every square **and** the Total portfolio summary.
- Each **square** also has its own small button to override the global view for
  that card only (`override ?? currencyView`).

### Semantics of each view
- **BRL view (default):** FX-aware. Market value at today's rate, cost basis at the
  historical purchase-day rate → PnL includes the currency gain. (This is the
  behavior shipped in the purchase-day-rate feature.)
- **USD view:** per-asset / nominal. USD-native positions show their real dollars
  (cost = raw USD price, value = current USD price → pure-USD PnL, no FX). BRL-native
  and mixed positions (e.g. BTC bought in both) are converted at the *current* rate.
  So switching to USD removes the FX component for dollar assets — that's the point
  of the toggle (BRL = "what it meant in reais", USD = "how the asset itself did").

### Why both are needed
The per-ticker squares show an asset in a single currency. In BRL the % and amount
should both be FX-aware; in USD both should be pure-asset. The toggle lets the user
pick, instead of the previous mismatch (USD amount next to a BRL %).

### Implementation plan (status)
- [x] `AppContext`: `currencyView` state + `toggleCurrencyView` (default BRL).
- [x] `DashboardLayout`: header toggle button (R$/$), props threaded through.
- [x] `Dashboard`: compute a USD set (value/cost/pnl/%) for *every* ticker, not just
      USD-only; pass `currencyView` to squares and summary.
- [x] `TickerCard`: `currencyView` prop + per-card override button (shows "$"/"R$");
      renders the chosen set and a secondary line in the opposite currency.
- [x] `PortfolioSummary`: honors global `currencyView` for the Total + earnings
      (nominal conversion at today's rate; secondary line flips to "in reais"/"in dollar").

---

## Topic: Settings / Configuration page

### Q: Where do IOF & other config live and how are they edited?
**A:** A new **Settings page** reachable from the ☰ ("More actions") menu in
`DashboardLayout.tsx` (route `/settings`). Backed by a singleton settings row in
the DB (same pattern as the `currencies` row) so it's extensible.
- First pass: edit **USD rate** (manual set, not just fetch) + **IOF buy/sell**.
- Later: profile, name, preferences, etc. appended to the same page/table.

---

## Implementation plan (status tracker)

Backend:
- [x] `models/transaction.go`: add `ExchangeRate float64` column (json `exchange_rate`).
- [x] Settings model + table (singleton, id=1): `IOFBuyRate`, `IOFSellRate` (extensible). `models/setting.go`, `handlers/setting.go` with `GetSettings(db)` helper.
- [x] `GET /settings`, `PUT /settings`.
- [x] Manual `PUT /currencies/usd` (hand-set USD rate).
- [x] `services/finance.go`: `GetHistoricalRate(from, to, date)` via `USDBRL=X` daily series (period window, picks close on/before the date).
- [x] `GET /currencies/rate?from=USD&date=…&type=BUY` → `{market, iof, rate}` for form auto-fill.
- [x] `Create` + `Update` + `ImportExcel`: snapshot effective rate via `computeExchangeRate` (honor payload override).
- [x] `GetAll`: serializes `exchange_rate` automatically (embedded model). `0` falls back to current rate on the frontend.
- [x] `POST /transactions/backfill-rates`: idempotent backfill of `exchange_rate <= 0` rows.

Frontend:
- [x] `types/index.ts`: add `exchange_rate?: number` to `Transaction`.
- [x] `TransactionForm.tsx`: editable "USD→BRL rate (incl. IOF)" field for USD, auto-filled from `/currencies/rate`; `EditTransactionDialog` seeds it.
- [x] Cost-basis sites use per-tx `exchange_rate` for cost, `dollarRate` for market value, with `>0` fallback:
      `Dashboard.tsx`, `PortfolioSummary.tsx`. (`GoalProgressCard.tsx` only uses current market value → no change. `TransactionPreview.tsx` is a pre-save preview of entered values → no change.)
- [x] `pages/Settings.tsx` + `/settings` route + ☰ menu link (USD rate, IOF buy/sell, backfill button).
- [x] `pages/QA.tsx` + `/qa` route + ☰ menu link — a **designed React/HTML page**
      (TOC, Q&A cards, status checklist, callouts). Keep it in sync with this file.
- [x] Unit tests: backend `go test ./...` (`pickHistoricalClose`, IOF, settings);
      frontend `npm test` via vitest (`src/lib/rates.ts`).
- [x] Feature docs: `docs/currency-and-fx.md`.

---

## Topic: Password-protected statement PDFs (Inter)

### Q: Inter now locks its credit-card PDF with a password — can we still import it?
**A: Yes, the user types the password and the backend decrypts it.**
- The import upload (`POST /expenses/import`) accepts an optional `password` form
  field alongside `file` and `bank`.
- `statements.ExtractText` first runs the PDF through `decryptIfEncrypted`
  (pdfcpu): unencrypted files pass through untouched; encrypted files are
  decrypted in memory with the supplied password (tried as both the user and
  owner password), then handed to the existing `ledongthuc/pdf` text extractor.
- The extractor library (`ledongthuc/pdf`) can't open encrypted PDFs, so
  **pdfcpu** (`github.com/pdfcpu/pdfcpu`) was added purely for the decrypt step.

### Q: How does the UI know to ask for a password?
**A: A structured 422 response, not a generic error.** When the PDF is encrypted
and the password is missing/wrong, the handler returns `422` with
`{ "password_required": true, "wrong_password"?: true, "error": "…" }`. The
Expenses page stashes the chosen file, opens a password dialog, and re-uploads
the same file with the typed password. A wrong password reopens the dialog with
an inline error. The password is only used to decrypt and is never stored.

---

## Topic: Category combobox inside dialogs (import / edit)

### Q: Why couldn't I type in the category search field when importing a credit-card statement?
**A: The popover was portaled outside the dialog's focus scope.** `CategorySelect`
is a Radix Popover whose content defaults to a portal on `document.body`. When the
combobox is rendered inside the modal **Import preview** Dialog, the dialog's focus
trap sits between that body-level popover and its search input: clicks register
(the popover is `modal`) but keystrokes get yanked back into the dialog, so typing
is dead.

**Fix:** `PopoverContent` now accepts a `container` prop, and `CategorySelect`
resolves the nearest `[role="dialog"]` ancestor on open and portals the popover
into it. The search input then lives inside the dialog's focus scope and accepts
typing. Outside a dialog (e.g. the standalone "New Expense" form) `container` is
`null`, so it still portals to the body as before.

---

## Topic: DD/MM/YYYY date fields & trade-preview avg direction

### Q: Why did some date pickers still show the browser's native (locale-dependent) format?
**A: They used raw `<Input type="date" />` instead of the `DateField` molecule.**
`DateField` (`molecules/DateField.tsx`) renders a writable DD/MM/YYYY text field
backed by a hidden native date input (the calendar icon), keeping the value I/O
canonical `YYYY-MM-DD`. The Transaction form and Dividend form still used the raw
native input, so their display format followed the OS/browser locale. Both now use
`DateField`, so every editable date in the app is DD/MM/YYYY. The transaction list
display was also switched from `en-US` (`Nov 17, 2026`) to `pt-BR` numeric
(`17/11/2026`) for consistency. Date *displays* (dividend history table and the
sync-candidates dialog, which rendered the raw ISO `date.slice(0, 10)`) now go
through a shared `formatDate` helper in `lib/format.ts` that reformats the
`YYYY-MM-DD` prefix to `DD/MM/YYYY` via string manipulation (no `new Date()`, so
no timezone shift).

### Q: How does the Trade Preview signal whether a buy raises or lowers my average?
**A: It compares the post-trade average against the pre-trade average and colors it.**
`TransactionPreview` now exposes `avgBefore` (the existing cost basis). On a BUY,
if the new "Avg buy after" is higher than before it renders a red up-arrow with
`text-red-600` (cost basis went up); if lower, a green down-arrow with
`text-emerald-600`. First buys (no prior position) show no arrow/color since there
is nothing to compare. Colors match the app-wide emerald/red PnL convention.

---

## Topic: News-page variation squares — sparkline follows the timeframe

### Q: Why did the square's color and % change with the timeframe toggle, but the little graph stay the same?
**A: The sparkline always fetched today's intraday series regardless of timeframe.**
`VariationCard` hit `GET /tickers/intraday?symbol=X` on mount (keyed only on
symbol + refresh), while the color and percentage are read from the `TickerVariation`
payload (`daily`/`monthly`/`yearly`) and so updated instantly. The chart never
re-fetched for the selected period.

**Fix:** the intraday endpoint now takes a `tf` param and maps it to a Yahoo
interval/range, and `VariationCard` passes the active timeframe and re-fetches when
it changes (`useEffect` deps now include `timeframe`; points are cleared on change):
- `daily` → `interval=5m&range=1d` (today)
- `monthly` → `interval=1d&range=1mo`
- `yearly` → `interval=1wk&range=1y`

The response shape (`{ symbol, currency, points: [{t, close}] }`) is unchanged, so
no frontend type change was needed. The sparkline tooltip label shows the time for
`daily` and the date (DD/MM/YY) for monthly/yearly. `FetchIntraday` was generalized
to take `interval`/`range` (defaults keep the old 5m/1d behavior).

---

## Topic: 2026-12-09 fixes (load sync, preview currency, filter, batch entry)

### Q: Why didn't prices update automatically when opening/reloading the app?
**A:** `AppContext`'s mount effect only called `refreshData()` (reads cached ticker
prices from the DB). The actual fetch (`POST /prices/refresh` → Yahoo) only ran on
the manual "Sync Prices" button. **Fix:** the mount effect now calls `refreshData()`
(instant cached render) **then** `syncPrices()`. Safe on every load because
`/prices/refresh` is same-day cached server-side (symbols already updated today are
skipped), so reloads don't burn API calls. Snapshots stay manual.

### Q: Why was the trade preview's "Avg buy after" wrong for BTC entered in BRL?
**A: Mixed-currency cost basis.** `TransactionPreview.positionForSymbol` summed
`quantity × price` across a symbol's past buys **in each row's native currency**,
then added the new trade's notional in yet another currency. A BTC/USD position with
USD history + a new BRL-priced buy mixed dollars and reais → nonsense average.
**Fix:** `unitPriceInTarget` normalizes every past buy to the currency currently
being entered before averaging — USD→BRL via the purchase-day snapshot rate
(`costRateBRL`), BRL→USD at today's rate. `avgBefore`/`avgAfter` and the up/down
arrow are then consistent.

### Q: The asset-class filters (All / BRA / USA / CRYPTO / FIXA) all started "on".
**A: Empty set = "All".** The filter started pre-filled with every class, so every
button looked active and clicking one only *removed* a class. New model: the set
starts **empty** = "All" (show everything, lights the **All** button). Clicking a
class filters to **just that class**; more classes add (multi-select); deselecting
the last falls back to All. `Dashboard` (`allSelected = size===0`, `filteredTickers`
shows all when empty, **All** clears the set) + `PortfolioSummary`
(`size > 0 && !has(x)` skip). `PortfolioReconstructionChart` already treated an empty
class list as unfiltered.

### Q: Can I save a transaction and immediately start a new one (batch entry)?
**A: "Save & Add Another".** The Add form has a second submit button that saves,
then **clears the form in place** (stays on `/add`, focuses Ticker). `TransactionForm`
takes `onSubmit(values, { createNew })` (a `createNewRef` set by each button's onClick
picks the action) and on a resolved `createNew` save resets but **keeps currency +
date** (batch from one broker note) and drops `exchange_rate` so auto-fill refetches;
a thrown `onSubmit` leaves input intact. Gated by `showSaveAndNew` so the Edit dialog
doesn't show it. `AddTransaction.onSubmit` is async, throws on a failed POST, and
stays (createNew → toast) vs navigates home.

---

## Topic: News page feed (2026-12-14)

### Q: How do we fetch quality stock news without an API key?
**A: Keyless hybrid RSS** (full research in `docs/news-section-research.md`).
- **BR stocks (`.SA`/BRL):** Google News RSS `hl=pt-BR&gl=BR` — Yahoo's per-ticker
  feed is English/weak for Brazil.
- **US stocks:** Yahoo per-ticker headline feed (`feeds.finance.yahoo.com`) **+**
  Google News `en-US`, merged & deduped.
- **Crypto (e.g. BTC/USD):** Yahoo pair feed (`BTC-USD`) + Google en-US on the base.
- **General market:** one Google News pt-BR query ("mercado financeiro ações").
- Routing reuses `buildYahooSymbol`; outbound calls set the `Mozilla/5.0` UA.
- Rejected keyed APIs (Finnhub/Marketaux) to stay keyless; no sentiment as a result.

### Q: How is it kept fast / not rate-limited?
**A:** `handlers/news.go` caches the **whole `/news` response in memory for 20 min**
(mirrors the `variation.go` throttle). On a miss it fans out per owned symbol with a
**concurrency limit of 6**, adds the market feed, then dedupes (by link/title), sorts
newest-first, and caps (~5/symbol, ~40 total). Owned symbols reuse the GetVariations
query (skips legacy fixed balances); currency per symbol comes from the ticker cache.
An **empty result is not cached** (a transient total failure retries next request).

### Q: Is there a cron refreshing the news? How does the 20-min TTL work?
**A: No background job — it's lazy, checked per request.** `GetNews` compares
`time.Since(newsCacheAt) < newsTTL` *at request time* (line in `GetNews`); nothing
fires at the 20-min mark. The external feeds are hit only on a cache miss: the first
`/news` call, the first call after the TTL lapses, or a forced refresh. (The only
real cron in `main.go` is `SyncAllOwnedHistory` every 24 h — that's monthly price
history, not news.)
- **Force refresh:** `POST /news/refresh` (`RefreshNews`) rebuilds from the feeds
  ignoring the TTL and updates the cache. Backs the **"Refresh" button** on the News
  page (`News.tsx` → `refetchNews`).

### Q: What does the UI show?
**A:** `News.tsx` renders a headline list in the main column: a clickable **ticker
chip** (or "Market") that filters the feed, the source name, relative time
(`formatRelativeTime`), the title (opens the article in a new tab), and a short
summary. Loading/empty states included. The **"Next dividends"** card is still a
placeholder (next up).

### Q: What exact RSS URLs are used, and are they configurable?
**A: The base URLs live in `.env`** (mirroring `YAHOO_API_BASE_URL`); only the
host/path base is externalized — query params are built in `news.go`.
- **Google News:** `GOOGLE_NEWS_RSS_BASE_URL` (default
  `https://news.google.com/rss/search`) → `?q=<query>&hl=<hl>&gl=<gl>&ceid=<ceid>`.
- **Yahoo Finance:** `YAHOO_NEWS_RSS_BASE_URL` (default
  `https://feeds.finance.yahoo.com/rss/2.0/headline`) → `?s=<symbol>&region=US&lang=en-US`.
- Defaults live as consts in `news.go`; `NewNewsService` reads env via `envOr`.
- **Future:** user-managed RSS sources from a Settings page (`/settings/rss`) —
  tracked in **GitHub issue #13** (replace the hardcoded routing with DB-backed,
  user-added feeds). Kept out of this first pass to ship the working feed first.

---

## Resolved
- Settings page first-pass scope: **USD rate + IOF buy/sell + backfill now**; profile/name/preferences later.
- There is **no "point 3"** — it was never intended.

## Conventions (2026-12-14)
- **Frontend API base URL:** import `API_BASE_URL` from `@/lib/api` (`VITE_API_BASE_URL`, default localhost). Never hardcode `http://localhost:8080`. Legacy migration: issue #17.
- **Atomic Design, one component per file** under `src/components/` (`atoms/`→`templates/`, shadcn in `ui/`). Migration: issue #14.
- Open feature issues: #13 user-managed RSS sources (`/settings/rss`), #15 TUI, #16 follow companies/tickers/sectors.

## Fixed: US sparkline / wrong Yahoo symbol (2026-12-14)
- **Symptom:** US stocks (AAPL/GOOGL/NVDA) showed no daily sparkline on /news; TSLA did.
- **Root cause:** those tickers were tagged `currency=BRL` in the **ticker cache** (unreliable), while their **transactions** are correctly `USD`. `buildYahooSymbol` added `.SA` → `AAPL.SA` → Yahoo "No data found".
- **Fix:** route the Yahoo symbol (and display currency) by the **transaction currency**, not the ticker cache. New `handlers/symbol_currency.go` (`txCurrencyBySymbol` / `txCurrencyForSymbol`), used by `GetVariations`, `GetIntraday`, and the News handler. The ticker cache's `currency` is no longer used for routing. A deeper exchange-vs-currency model (dedicated quote symbol/market field) is deferred.
- **News cards:** items now carry `source_url`; the frontend shows the publisher favicon. UI polish/quality/tabs tracked in issue #18.

## Known approximations / future ideas
- Backfill applies the *current* IOF to old rows (historical IOF not tracked); FX dominates, and the per-transaction rate is editable for exact broker figures.
- Yahoo `USDBRL=X` close ≠ broker/PTAX rate exactly; edit per transaction for precision.
