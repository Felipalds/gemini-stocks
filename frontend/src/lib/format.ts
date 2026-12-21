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

/**
 * Short relative time like "just now", "5m", "3h", "2d". Returns "" for an
 * empty/invalid/zero date (e.g. a feed item with no pubDate).
 */
export function formatRelativeTime(iso: string | null | undefined): string {
  if (!iso) return "";
  const t = new Date(iso).getTime();
  if (!Number.isFinite(t) || t <= 0) return "";
  const diffMs = Date.now() - t;
  if (diffMs < 0) return "just now";
  const mins = Math.floor(diffMs / 60000);
  if (mins < 1) return "just now";
  if (mins < 60) return `${mins}m`;
  const hours = Math.floor(mins / 60);
  if (hours < 24) return `${hours}h`;
  const days = Math.floor(hours / 24);
  if (days < 30) return `${days}d`;
  const months = Math.floor(days / 30);
  if (months < 12) return `${months}mo`;
  return `${Math.floor(months / 12)}y`;
}

