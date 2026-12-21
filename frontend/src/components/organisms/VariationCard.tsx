import { useEffect, useState } from "react";
import {
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  YAxis,
} from "recharts";
import { Card, CardContent } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { TickerHistoryChart } from "@/components/organisms/TickerHistoryChart";
import { formatCurrency } from "@/lib/format";
import { cn } from "@/lib/utils";
import type { TickerVariation, IntradayPoint } from "@/types";
import { API_BASE_URL as API } from "@/lib/api";

const HIDDEN = "••••••";
const UP = "#16a34a";
const DOWN = "#dc2626";

export type Timeframe = "daily" | "monthly" | "yearly";

const TF_LABEL: Record<Timeframe, string> = {
  daily: "Today",
  monthly: "1 month",
  yearly: "1 year",
};

function pctFor(v: TickerVariation, tf: Timeframe): number | null {
  if (tf === "daily") return v.daily;
  if (tf === "monthly") return v.monthly;
  return v.yearly;
}

function fmtPct(p: number | null, hide?: boolean): string {
  if (hide) return "•••";
  if (p == null || Number.isNaN(p)) return "—";
  return `${p >= 0 ? "+" : ""}${p.toFixed(2)}%`;
}

function colorFor(p: number | null): string {
  if (p == null) return "var(--color-muted-foreground)";
  return p >= 0 ? UP : DOWN;
}

interface Props {
  v: TickerVariation;
  timeframe: Timeframe;
  hideValues?: boolean;
  /** Bumping this refetches the intraday sparkline (page refresh). */
  refreshKey?: number;
}

export function VariationCard({ v, timeframe, hideValues, refreshKey = 0 }: Props) {
  const [points, setPoints] = useState<IntradayPoint[]>([]);
  const [open, setOpen] = useState(false);

  useEffect(() => {
    let cancelled = false;
    setPoints([]);
    fetch(
      `${API}/tickers/intraday?symbol=${encodeURIComponent(v.symbol)}&tf=${timeframe}`,
    )
      .then((r) => (r.ok ? r.json() : null))
      .then((d) => {
        if (!cancelled && d?.points) setPoints(d.points as IntradayPoint[]);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [v.symbol, timeframe, refreshKey]);

  const sel = pctFor(v, timeframe);
  const color = colorFor(sel);

  return (
    <>
      <Card
        className="cursor-pointer overflow-hidden border-l-4 transition-colors hover:bg-muted/40"
        style={{ borderLeftColor: color }}
        onClick={() => setOpen(true)}
      >
        <CardContent className="space-y-1 p-3">
          <div className="flex items-start justify-between gap-2">
            <span className="truncate font-bold" title={v.symbol}>
              {v.symbol}
            </span>
            <span
              className="shrink-0 text-sm font-semibold tabular-nums"
              style={{ color }}
            >
              {fmtPct(sel, hideValues)}
            </span>
          </div>
          <div className="text-xs text-muted-foreground tabular-nums">
            {hideValues ? HIDDEN : formatCurrency(v.price, v.currency)}
            <span className="ml-1 opacity-70">· {TF_LABEL[timeframe]}</span>
          </div>
          <div className="h-12">
            {points.length > 1 ? (
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={points} margin={{ top: 4, right: 0, bottom: 0, left: 0 }}>
                  <YAxis hide domain={["dataMin", "dataMax"]} />
                  <Tooltip
                    isAnimationActive={false}
                    contentStyle={{ fontSize: 11, padding: "2px 6px" }}
                    labelFormatter={(_, p) => {
                      const t = p?.[0]?.payload?.t as number | undefined;
                      if (!t) return "";
                      const d = new Date(t * 1000);
                      return timeframe === "daily"
                        ? d.toLocaleTimeString("pt-BR", {
                            hour: "2-digit",
                            minute: "2-digit",
                          })
                        : d.toLocaleDateString("pt-BR", {
                            day: "2-digit",
                            month: "2-digit",
                            year: "2-digit",
                          });
                    }}
                    formatter={(val) => [
                      hideValues
                        ? "•••"
                        : formatCurrency(
                            typeof val === "number" ? val : Number(val),
                            v.currency,
                          ),
                      "Price",
                    ]}
                  />
                  <Line
                    type="monotone"
                    dataKey="close"
                    stroke={color}
                    strokeWidth={1.5}
                    dot={false}
                    isAnimationActive={false}
                  />
                </LineChart>
              </ResponsiveContainer>
            ) : (
              <div className="flex h-full items-center justify-center text-[10px] text-muted-foreground">
                no intraday data
              </div>
            )}
          </div>
        </CardContent>
      </Card>

      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-[640px]">
          <DialogHeader>
            <DialogTitle className="flex items-center justify-between gap-2">
              <span>{v.symbol}</span>
              <span className="text-sm font-normal text-muted-foreground tabular-nums">
                {hideValues ? HIDDEN : formatCurrency(v.price, v.currency)}
              </span>
            </DialogTitle>
          </DialogHeader>

          {/* All three variations at once */}
          <div className="grid grid-cols-3 gap-3">
            {(["daily", "monthly", "yearly"] as Timeframe[]).map((tf) => {
              const p = pctFor(v, tf);
              return (
                <div
                  key={tf}
                  className={cn(
                    "rounded-md border p-3 text-center",
                    tf === timeframe && "ring-1 ring-primary",
                  )}
                >
                  <div className="text-[11px] uppercase tracking-wide text-muted-foreground">
                    {TF_LABEL[tf]}
                  </div>
                  <div
                    className="text-lg font-bold tabular-nums"
                    style={{ color: colorFor(p) }}
                  >
                    {fmtPct(p, hideValues)}
                  </div>
                </div>
              );
            })}
          </div>

          <div className="mt-2">
            <TickerHistoryChart
              symbol={v.symbol}
              currency={v.currency}
              hideValues={hideValues}
              active={open}
            />
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}
