# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Repository layout

Two independent apps in one repo:

- `backend/` — Go 1.24 HTTP API (Chi + GORM + SQLite), entry point `cmd/api/main.go`.
- `frontend/` — React 19 + Vite + TypeScript SPA, styled with Tailwind v4 and shadcn/ui.

There is no monorepo tooling; each side is built and run independently.

## Commands

### Backend (run from `backend/`)
- Copy env: `cp .env.example .env`. Price data comes from Yahoo Finance's free chart API — no API key required.
- Run dev server: `go run ./cmd/api` (listens on `PORT`, default `8080`).
- Build binary: `go build -o bin/api ./cmd/api`.
- Tidy modules: `go mod tidy`.
- No test suite exists yet; `go test ./...` is a no-op.

### Frontend (run from `frontend/`)
- Install: `npm install` (a `yarn.lock` also exists but `package-lock.json` is checked in — prefer npm to stay consistent).
- Dev server: `npm run dev` (Vite default `http://localhost:5173`).
- Production build: `npm run build` (runs `tsc -b` then `vite build`).
- Lint: `npm run lint`.
- There is no test runner configured.

The frontend talks to the backend via `API_BASE_URL` from `src/lib/api.ts` (`VITE_API_BASE_URL`, default `http://localhost:8080`). Legacy files still hardcode the URL (being migrated, issue #17). Both servers must be running for the UI to load data.

## Architecture

### Backend request flow
`cmd/api/main.go` is the composition root: it loads `.env`, opens the SQLite DB, runs `AutoMigrate` on all models, constructs services and handlers, and wires routes on a single Chi router with CORS open to all origins. Layering is:

- `internal/models/` — GORM structs (`Transaction`, `Ticker`, `Currency`, `PortfolioGoal`/`GoalAllocation`). `Transaction.ID` is a UUID string assigned in a `BeforeCreate` hook; tickers are keyed by symbol; currencies by code (the only row in practice is `USD` → BRL rate).
- `internal/services/finance.go` — `FinanceService` wraps the Yahoo Finance v8 chart endpoint (`query1.finance.yahoo.com`, free, no key; a `Mozilla/5.0` User-Agent header is required or Yahoo answers 403). Symbol mapping lives in `buildYahooSymbol`: BRL stocks get a `.SA` suffix, crypto pairs like `BTC/USD` become `BTC-USD`. `GetExchangeRate` uses the `{FROM}{TO}=X` FX symbol (e.g. `USDBRL=X`); BTC has no direct BRL pair so it is derived via the USD cross (`BTC-USD` × `USDBRL=X`). Latest price and day-change come from the response `meta` (`regularMarketPrice`, `regularMarketChangePercent`).
- `internal/handlers/` — one file per route group. Handlers own their `*gorm.DB` and call `FinanceService` directly.
- `internal/database/db.go` — opens SQLite (path from `DB_NAME`, default `stocks.db`) and contains a one-time legacy rename of `stock_prices` → `tickers`. Leave that block alone unless you know no instance still has the old table.

Ticker rows act as a **price cache**, not a master list of instruments. The cache is populated lazily: when a transaction comes in for an unknown symbol, `TransactionHandler.ensureStockExists` fetches the price and inserts a ticker row. `POST /prices/refresh` iterates every cached ticker and re-fetches; it also refreshes the USD/BRL rate as a side effect.

Routes (all mounted at root, no `/api` prefix):
- `/transactions` — CRUD plus `POST /transactions/import` for Excel upload (xlsx via `excelize`).
- `/prices` — list, manual refresh, edit tags/category/price/currency.
- `/currencies` — list, get USD rate, refresh USD rate.
- `/goal` — single portfolio goal with allocations (saving replaces the existing goal).
- `/data/summary` — declared but **not implemented** (empty handler body).
- `/health` — liveness probe.

`GET /transactions` enriches each row with `current_price`, `market_value`, `pnl`, `pnl_percent` computed in Go using the cached ticker price; the frontend should not recompute these from scratch.

### Frontend
- Routing is two routes only: `/` (Dashboard) and `/add` (AddTransaction), defined in `src/App.tsx`.
- Global state lives in `src/contexts/AppContext.tsx` — it fetches transactions, prices, and the USD rate in parallel on mount, exposes `refreshData`, `syncPrices`, and a `hideValues` toggle for masking monetary values in the UI.
- **Atomic Design is the required convention, one component per file.** Place each component at its atomic level under `src/components/`: `atoms/` (smallest reusable primitives), `molecules/`, `organisms/`, `templates/`, plus shadcn primitives in `ui/`. Do not put multiple components in one file or large inline UI in a page — extract into the right level. Migration of existing code is tracked in GitHub issue #14; new code must follow this from the start.
- **Never hardcode the backend URL.** Import `API_BASE_URL` from `@/lib/api` (reads `VITE_API_BASE_URL`, see `frontend/.env.example`). Many legacy files still hardcode `http://localhost:8080`; migrating all of them is tracked in GitHub issue #17 — new code must use the helper.
- Path alias `@` → `./src` is configured in both `vite.config.ts` and `tsconfig.app.json`; use `@/...` imports in new code.
- shadcn is configured in `components.json` with the `new-york` style and `neutral` base; add new primitives via `npx shadcn add <name>` rather than hand-writing them.

### Money and currency conventions
- `Transaction.Currency` defaults to `USD` server-side if omitted.
- The frontend assumes BRL as the display currency and converts USD positions via the cached USD→BRL rate from `/currencies/usd`. If a transaction is in BRL, do not double-convert.
- Yahoo's free endpoint is generous but unofficial; the backend logs errors but does not retry. Manual `POST /prices/refresh` is the only refresh path — there is no scheduled background worker currently running despite what the README implies.
