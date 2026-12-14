export function formatCurrency(val: number, currency: string = "USD"): string {
  if (currency === "BRL") {
    return new Intl.NumberFormat("pt-BR", {
      style: "currency",
      currency: "BRL",
      minimumFractionDigits: 2,
    }).format(val);
  }
  return new Intl.NumberFormat("en-US", {
    style: "currency",
    currency: "USD",
    minimumFractionDigits: 2,
  }).format(val);
}

/** Round quantity to at most `maxDecimals` places (default 5) and trim trailing zeros. */
export function formatQuantity(val: number, maxDecimals = 5): string {
  if (!Number.isFinite(val)) return String(val);
  return String(Number(val.toFixed(maxDecimals)));
}

/**
 * Format a date to DD/MM/YYYY. Accepts an ISO string ("YYYY-MM-DD" or a full
 * timestamp) and reformats the date part via string manipulation so there is no
 * timezone shift. Returns "" for empty/invalid input.
 */
export function formatDate(date: string | null | undefined): string {
  const [y, m, d] = (date ?? "").slice(0, 10).split("-");
  if (!y || !m || !d) return "";
  return `${d}/${m}/${y}`;
}

