import { useCallback, useEffect, useState } from "react";
import { DashboardLayout } from "@/components/templates/DashboardLayout";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { useApp } from "@/contexts/AppContext";
import {
  VariationCard,
  type Timeframe,
} from "@/components/organisms/VariationCard";
import type { TickerVariation } from "@/types";

const API = "http://localhost:8080";

const TIMEFRAMES: { key: Timeframe; label: string }[] = [
  { key: "daily", label: "Daily" },
  { key: "monthly", label: "Monthly" },
  { key: "yearly", label: "Yearly" },
];

// News page. Component 1 of 3: owned-stock variation squares. Next dividends and
// the news feed are still scaffolded.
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
            <CardHeader>
              <CardTitle className="text-base">News</CardTitle>
            </CardHeader>
            <CardContent className="text-sm text-muted-foreground">
              News about your stocks and the market — coming soon.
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
