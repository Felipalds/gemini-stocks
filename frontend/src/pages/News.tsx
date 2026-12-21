import { useCallback, useEffect, useState } from "react";
import { DashboardLayout } from "@/components/templates/DashboardLayout";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { useApp } from "@/contexts/AppContext";
import {
  VariationCard,
  type Timeframe,
} from "@/components/organisms/VariationCard";
import type { NewsItem, TickerVariation } from "@/types";
import { formatRelativeTime } from "@/lib/format";
import { API_BASE_URL as API } from "@/lib/api";

const TIMEFRAMES: { key: Timeframe; label: string }[] = [
  { key: "daily", label: "Daily" },
  { key: "monthly", label: "Monthly" },
  { key: "yearly", label: "Yearly" },
];

// Favicon of the publisher (via Google's favicon service) from its site URL.
function faviconUrl(sourceUrl: string): string | null {
  try {
    const host = new URL(sourceUrl).hostname;
    return `https://www.google.com/s2/favicons?domain=${host}&sz=64`;
  } catch {
    return null;
  }
}

// Deterministic hue (0–359) from a string, for per-ticker tag coloring.
function hueFor(s: string): number {
  let h = 0;
  for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) % 360;
  return h;
}

// News page: owned-stock variation squares + a headline feed (per-stock & market).
// The "Next dividends" card is still a placeholder.
export default function NewsPage() {
  const {
    refreshData,
    loading,
    syncing,
    syncPrices,
    hideValues,
    toggleHideValues,
    currencyView,
    toggleCurrencyView,
  } = useApp();

  const [timeframe, setTimeframe] = useState<Timeframe>("daily");
  const [variations, setVariations] = useState<TickerVariation[]>([]);
  const [varLoading, setVarLoading] = useState(true);
  const [reloadKey, setReloadKey] = useState(0);

  const [news, setNews] = useState<NewsItem[]>([]);
  const [newsLoading, setNewsLoading] = useState(true);
  const [newsRefreshing, setNewsRefreshing] = useState(false);
  // null = all; a symbol or "" (market) when a chip is clicked to filter.
  const [newsFilter, setNewsFilter] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const r = await fetch(`${API}/tickers/variations`);
        const d: TickerVariation[] = r.ok ? await r.json() : [];
        if (!cancelled) setVariations(d ?? []);
      } catch (err) {
        console.error("Failed to load variations", err);
      } finally {
        if (!cancelled) setVarLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [reloadKey]);

  useEffect(() => {
    let cancelled = false;
    setNewsLoading(true);
    (async () => {
      try {
        const r = await fetch(`${API}/news`);
        const d: NewsItem[] = r.ok ? await r.json() : [];
        if (!cancelled) setNews(d ?? []);
      } catch (err) {
        console.error("Failed to load news", err);
        if (!cancelled) setNews([]);
      } finally {
        if (!cancelled) setNewsLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [reloadKey]);

  // Force the backend to rebuild the feed (bypasses its 20-min cache).
  const refetchNews = useCallback(async () => {
    setNewsRefreshing(true);
    try {
      const r = await fetch(`${API}/news/refresh`, { method: "POST" });
      const d: NewsItem[] = r.ok ? await r.json() : [];
      setNews(d ?? []);
    } catch (err) {
      console.error("Failed to refresh news", err);
    } finally {
      setNewsRefreshing(false);
    }
  }, []);

  const filteredNews =
    newsFilter === null ? news : news.filter((n) => n.symbol === newsFilter);

  const reload = useCallback(() => {
    refreshData();
    setReloadKey((k) => k + 1);
  }, [refreshData]);

  const syncThenReload = useCallback(async () => {
    await syncPrices();
    setReloadKey((k) => k + 1);
  }, [syncPrices]);

  return (
    <DashboardLayout
      onRefresh={reload}
      isLoading={loading}
      onSyncPrices={syncThenReload}
      isSyncing={syncing}
      hideValues={hideValues}
      onToggleHideValues={toggleHideValues}
      currencyView={currencyView}
      onToggleCurrencyView={toggleCurrencyView}
    >
      <div className="grid gap-6 lg:grid-cols-[1fr_320px]">
        <div className="space-y-6">
          {/* Variation squares */}
          <div className="space-y-3">
            <div className="flex items-center justify-between gap-2">
              <h2 className="text-sm font-medium text-muted-foreground">
                Your stocks
              </h2>
              <div className="flex gap-1.5">
                {TIMEFRAMES.map((t) => (
                  <Button
                    key={t.key}
                    type="button"
                    size="sm"
                    variant={timeframe === t.key ? "default" : "outline"}
                    onClick={() => setTimeframe(t.key)}
                  >
                    {t.label}
                  </Button>
                ))}
              </div>
            </div>

            {varLoading && variations.length === 0 ? (
              <div className="py-10 text-center text-sm text-muted-foreground">
                Loading your stocks…
              </div>
            ) : variations.length === 0 ? (
              <div className="rounded-lg border border-dashed py-10 text-center text-sm text-muted-foreground">
                No owned stocks found. Add transactions first.
              </div>
            ) : (
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-4">
                {variations.map((v) => (
                  <VariationCard
                    key={v.symbol}
                    v={v}
                    timeframe={timeframe}
                    hideValues={hideValues}
                    refreshKey={reloadKey}
                  />
                ))}
              </div>
            )}
          </div>

          <Card>
            <CardHeader className="flex flex-row items-center justify-between gap-2 space-y-0">
              <CardTitle className="text-base">News</CardTitle>
              <div className="flex items-center gap-1">
                {newsFilter !== null && (
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    onClick={() => setNewsFilter(null)}
                  >
                    Clear filter
                  </Button>
                )}
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  onClick={refetchNews}
                  disabled={newsRefreshing}
                >
                  {newsRefreshing ? "Refreshing…" : "Refresh"}
                </Button>
              </div>
            </CardHeader>
            <CardContent>
              {newsLoading && news.length === 0 ? (
                <div className="py-8 text-center text-sm text-muted-foreground">
                  Loading headlines…
                </div>
              ) : filteredNews.length === 0 ? (
                <div className="py-8 text-center text-sm text-muted-foreground">
                  {news.length === 0
                    ? "No news found. Add transactions, then sync prices."
                    : "No headlines for this filter."}
                </div>
              ) : (
                <ul className="space-y-2">
                  {filteredNews.map((n, i) => {
                    const when = formatRelativeTime(n.pub_date);
                    const chip = n.symbol || "Market";
                    const fav = faviconUrl(n.source_url);
                    const hue = hueFor(n.symbol || "mkt");
                    const tagStyle = n.symbol
                      ? {
                          backgroundColor: `hsl(${hue} 65% 50% / 0.15)`,
                          color: `hsl(${hue} 60% 45%)`,
                        }
                      : undefined;
                    return (
                      <li
                        key={`${n.link}-${i}`}
                        className="group flex gap-3 rounded-lg border p-3 transition-colors hover:bg-muted/40 hover:shadow-sm"
                      >
                        {fav ? (
                          <img
                            src={fav}
                            alt=""
                            loading="lazy"
                            className="mt-0.5 h-5 w-5 shrink-0 rounded"
                          />
                        ) : (
                          <div className="mt-0.5 h-5 w-5 shrink-0 rounded bg-muted" />
                        )}
                        <div className="min-w-0 flex-1">
                          <div className="mb-1 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                            <button
                              type="button"
                              onClick={() =>
                                setNewsFilter((f) =>
                                  f === n.symbol ? null : n.symbol,
                                )
                              }
                              className="rounded px-1.5 py-0.5 text-[11px] font-semibold data-[market=true]:bg-muted data-[market=true]:text-muted-foreground hover:opacity-80"
                              data-market={n.symbol ? "false" : "true"}
                              style={tagStyle}
                            >
                              {chip}
                            </button>
                            <span className="font-medium text-foreground/70">
                              {n.source}
                            </span>
                            {when && (
                              <>
                                <span>·</span>
                                <span>{when}</span>
                              </>
                            )}
                          </div>
                          <a
                            href={n.link}
                            target="_blank"
                            rel="noopener noreferrer"
                            className="line-clamp-2 text-sm font-semibold leading-snug text-foreground group-hover:underline"
                          >
                            {n.title}
                          </a>
                          {n.summary && (
                            <p className="mt-1 line-clamp-2 text-xs text-muted-foreground">
                              {n.summary}
                            </p>
                          )}
                        </div>
                      </li>
                    );
                  })}
                </ul>
              )}
            </CardContent>
          </Card>
        </div>

        <Card className="h-fit">
          <CardHeader>
            <CardTitle className="text-base">Next dividends</CardTitle>
          </CardHeader>
          <CardContent className="text-sm text-muted-foreground">
            Upcoming dividends, yield, and your projected payout — coming soon.
          </CardContent>
        </Card>
      </div>
    </DashboardLayout>
  );
}
