import { useMemo } from "react";
import { ArrowDown, ArrowUp } from "lucide-react";
import { useWatch, type Control } from "react-hook-form";
import { cn } from "@/lib/utils";
import { formatCurrency, formatQuantity } from "@/lib/format";
import { type Transaction } from "@/types";
import { type TransactionFormValues } from "@/components/organisms/TransactionForm";
import { costRateBRL, type CurrencyView } from "@/lib/rates";

interface TransactionPreviewProps {
  control: Control<TransactionFormValues>;
  transactions: Transaction[];
  dollarRate: number;
  /** When editing, exclude this tx so preview replaces it instead of double-counting */
  excludeTransactionId?: string;
}

/**
 * Unit price of a past transaction expressed in `target` currency.
 * A BTC/USD position can have buys stored in USD *and* in BRL; summing the raw
 * `price` across currencies produces a meaningless average, so we convert each
 * buy to a single currency first. USD→BRL uses the purchase-day (snapshot) rate
 * via costRateBRL; BRL→USD falls back to today's rate (no historical rate stored).
 */
function unitPriceInTarget(
  t: Transaction,
  target: CurrencyView,
  dollarRate: number,
): number {
  const from: CurrencyView = t.currency.toUpperCase() === "BRL" ? "BRL" : "USD";
  if (from === target) return t.price;
  if (from === "USD") {
    // USD cost → BRL at the purchase-day effective rate.
    return t.price * costRateBRL("USD", t.exchange_rate, dollarRate);
  }
  // BRL cost → USD at today's rate (best available; no per-tx historical rate).
  return dollarRate > 0 ? t.price / dollarRate : t.price;
}

function positionForSymbol(
  transactions: Transaction[],
  symbol: string,
  target: CurrencyView,
  dollarRate: number,
  excludeId?: string,
) {
  let buyQty = 0;
  let sellQty = 0;
  let buyCost = 0; // in `target` currency

  const sym = symbol.trim().toUpperCase();
  if (!sym) {
    return { net: 0, buyQty: 0, buyCost: 0, avgBuy: 0 };
  }

  for (const t of transactions) {
    if (excludeId && t.ID === excludeId) continue;
    if (t.symbol.toUpperCase() !== sym) continue;
    if (t.type === "BUY") {
      buyQty += t.quantity;
      buyCost += t.quantity * unitPriceInTarget(t, target, dollarRate);
    } else {
      sellQty += t.quantity;
    }
  }

  const net = buyQty - sellQty;
  const avgBuy = buyQty > 0 ? buyCost / buyQty : 0;
  return { net, buyQty, buyCost, avgBuy };
}

export function TransactionPreview({
  control,
  transactions,
  dollarRate,
  excludeTransactionId,
}: TransactionPreviewProps) {
  const [symbol, type, quantity, price, fee, currency] = useWatch({
    control,
    name: ["symbol", "type", "quantity", "price", "fee", "currency"],
  });

  const preview = useMemo(() => {
    const qty = Number(quantity);
    const px = Number(price);
    const feeN = Number(fee) || 0;
    const hasTrade =
      Number.isFinite(qty) &&
      qty > 0 &&
      Number.isFinite(px) &&
      px > 0;

    if (!hasTrade) {
      return null;
    }

    const notional = qty * px;
    const total =
      type === "BUY" ? notional + feeN : Math.max(notional - feeN, 0);
    const cur: CurrencyView = currency === "BRL" ? "BRL" : "USD";
    const totalBrl = cur === "USD" ? total * dollarRate : total;

    // History is normalized to the currency being entered, so `notional`/`price`
    // (already in `cur`) and the existing position share one currency.
    const pos = positionForSymbol(
      transactions,
      symbol || "",
      cur,
      dollarRate,
      excludeTransactionId,
    );

    let netAfter = pos.net;
    let avgAfter: number | null = null;

    if (type === "BUY") {
      netAfter = pos.net + qty;
      const newBuyQty = pos.buyQty + qty;
      const newBuyCost = pos.buyCost + notional;
      avgAfter = newBuyQty > 0 ? newBuyCost / newBuyQty : null;
    } else {
      netAfter = pos.net - qty;
      avgAfter = pos.avgBuy > 0 ? pos.avgBuy : null;
    }

    return {
      type: type as "BUY" | "SELL",
      notional,
      fee: feeN,
      total,
      currency: cur as "USD" | "BRL",
      totalBrl,
      showBrlEquiv: cur === "USD" && dollarRate > 0,
      symbol: (symbol || "").trim().toUpperCase(),
      netBefore: pos.net,
      netAfter,
      avgAfter,
      avgBefore: pos.avgBuy > 0 ? pos.avgBuy : null,
    };
  }, [
    symbol,
    type,
    quantity,
    price,
    fee,
    currency,
    transactions,
    dollarRate,
    excludeTransactionId,
  ]);

  if (!preview) {
    return (
      <div className="rounded-lg border border-dashed bg-muted/30 px-4 py-3 text-sm text-muted-foreground">
        Enter quantity and price to see trade preview.
      </div>
    );
  }

  const amountLabel =
    preview.type === "BUY" ? "Amount spent" : "Amount received";

  return (
    <div className="rounded-lg border bg-muted/40 px-4 py-3 space-y-2">
      <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
        Trade preview
      </p>
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <span className="text-sm text-muted-foreground">{amountLabel}</span>
        <span className="text-lg font-bold tabular-nums">
          {formatCurrency(preview.total, preview.currency)}
        </span>
      </div>
      <div className="text-xs text-muted-foreground space-y-0.5">
        <p>
          {formatQuantity(Number(quantity))} ×{" "}
          {formatCurrency(Number(price), preview.currency)}
          {preview.fee > 0 && (
            <>
              {" "}
              {preview.type === "BUY" ? "+" : "−"} fee{" "}
              {formatCurrency(preview.fee, preview.currency)}
            </>
          )}
        </p>
        {preview.showBrlEquiv && (
          <p>≈ {formatCurrency(preview.totalBrl, "BRL")}</p>
        )}
      </div>

      {preview.symbol.length >= 2 && (
        <div className="pt-2 border-t border-border/60 space-y-1 text-sm">
          <div className="flex justify-between gap-2">
            <span className="text-muted-foreground">
              {preview.symbol} shares after
            </span>
            <span className="font-medium tabular-nums">
              {formatQuantity(preview.netBefore)} →{" "}
              {formatQuantity(preview.netAfter)}
            </span>
          </div>
          {preview.type === "BUY" && preview.avgAfter != null && (
            (() => {
              const higher =
                preview.avgBefore != null &&
                preview.avgAfter > preview.avgBefore;
              const lower =
                preview.avgBefore != null &&
                preview.avgAfter < preview.avgBefore;
              return (
                <div className="flex justify-between gap-2">
                  <span className="text-muted-foreground">Avg buy after</span>
                  <span
                    className={cn(
                      "flex items-center gap-1 font-medium tabular-nums",
                      higher && "text-red-600",
                      lower && "text-emerald-600",
                    )}
                  >
                    {higher && <ArrowUp className="h-3 w-3" />}
                    {lower && <ArrowDown className="h-3 w-3" />}
                    {formatCurrency(preview.avgAfter, preview.currency)}
                  </span>
                </div>
              );
            })()
          )}
        </div>
      )}
    </div>
  );
}
