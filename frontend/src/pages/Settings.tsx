import { useEffect, useState } from "react";
import { DashboardLayout } from "@/components/templates/DashboardLayout";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { useApp } from "@/contexts/AppContext";
import { toast } from "sonner";
import { Download } from "lucide-react";

const API = "http://localhost:8080";

type BackupInfo = {
  name: string;
  size_bytes: number;
  created_at: string;
};

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  const units = ["KB", "MB", "GB"];
  let val = bytes / 1024;
  let i = 0;
  while (val >= 1024 && i < units.length - 1) {
    val /= 1024;
    i++;
  }
  return `${val.toFixed(1)} ${units[i]}`;
}

function formatDateTime(iso: string | null | undefined): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (isNaN(d.getTime())) return "";
  return d.toLocaleString();
}

export default function SettingsPage() {
  const { refreshData, loading, hideValues, toggleHideValues } = useApp();

  const [usdRate, setUsdRate] = useState("");
  // IOF is stored as a fraction on the backend (0.0038); shown here as a percent.
  const [iofBuyPct, setIofBuyPct] = useState("");
  const [iofSellPct, setIofSellPct] = useState("");
  const [savingRate, setSavingRate] = useState(false);
  const [savingIof, setSavingIof] = useState(false);
  const [backfilling, setBackfilling] = useState(false);

  // Automatic backups
  const [backupEnabled, setBackupEnabled] = useState(false);
  const [backupIntervalHours, setBackupIntervalHours] = useState("24");
  const [backupRetention, setBackupRetention] = useState("7");
  const [backupLastRun, setBackupLastRun] = useState<string | null>(null);
  const [savingBackup, setSavingBackup] = useState(false);
  const [backingUpNow, setBackingUpNow] = useState(false);
  const [backups, setBackups] = useState<BackupInfo[]>([]);

  function loadBackups() {
    fetch(`${API}/backups`)
      .then((r) => (r.ok ? r.json() : null))
      .then((d) => {
        if (d && Array.isArray(d.backups)) setBackups(d.backups);
      })
      .catch(() => {});
  }

  useEffect(() => {
    fetch(`${API}/currencies/usd`)
      .then((r) => (r.ok ? r.json() : null))
      .then((d) => {
        if (d && typeof d.rate === "number") setUsdRate(String(d.rate));
      })
      .catch(() => {});
    fetch(`${API}/settings`)
      .then((r) => (r.ok ? r.json() : null))
      .then((d) => {
        if (d) {
          setIofBuyPct(String((d.iof_buy_rate ?? 0) * 100));
          setIofSellPct(String((d.iof_sell_rate ?? 0) * 100));
          setBackupEnabled(Boolean(d.backup_enabled));
          setBackupIntervalHours(String(d.backup_interval_hours ?? 24));
          setBackupRetention(String(d.backup_retention ?? 7));
          setBackupLastRun(d.backup_last_run ?? null);
        }
      })
      .catch(() => {});
    loadBackups();
  }, []);

  async function saveUsdRate() {
    const rate = parseFloat(usdRate);
    if (!(rate > 0)) {
      toast.error("Enter a positive USD rate");
      return;
    }
    setSavingRate(true);
    const toastId = toast.loading("Saving USD rate...");
    try {
      const res = await fetch(`${API}/currencies/usd`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ rate }),
      });
      if (res.ok) {
        toast.success("USD rate saved", { id: toastId });
        refreshData();
      } else {
        toast.error("Failed to save USD rate", { id: toastId });
      }
    } catch {
      toast.error("Connection error", { id: toastId });
    } finally {
      setSavingRate(false);
    }
  }

  async function saveIof() {
    const buy = parseFloat(iofBuyPct);
    const sell = parseFloat(iofSellPct);
    if (!Number.isFinite(buy) || !Number.isFinite(sell) || buy < 0 || sell < 0) {
      toast.error("IOF percentages must be zero or positive");
      return;
    }
    setSavingIof(true);
    const toastId = toast.loading("Saving IOF...");
    try {
      const res = await fetch(`${API}/settings`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          iof_buy_rate: buy / 100,
          iof_sell_rate: sell / 100,
        }),
      });
      if (res.ok) {
        toast.success("IOF saved", {
          id: toastId,
          description: "Applies to future transactions only.",
        });
      } else {
        toast.error("Failed to save IOF", { id: toastId });
      }
    } catch {
      toast.error("Connection error", { id: toastId });
    } finally {
      setSavingIof(false);
    }
  }

  async function saveBackupSettings(nextEnabled = backupEnabled) {
    const interval = parseInt(backupIntervalHours, 10);
    const retention = parseInt(backupRetention, 10);
    if (!Number.isFinite(interval) || interval < 1) {
      toast.error("Interval must be at least 1 hour");
      return;
    }
    if (!Number.isFinite(retention) || retention < 0) {
      toast.error("Retention must be zero or positive");
      return;
    }
    setSavingBackup(true);
    const toastId = toast.loading("Saving backup settings...");
    try {
      const res = await fetch(`${API}/settings`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          backup_enabled: nextEnabled,
          backup_interval_hours: interval,
          backup_retention: retention,
        }),
      });
      if (res.ok) {
        toast.success("Backup settings saved", { id: toastId });
      } else {
        toast.error("Failed to save backup settings", { id: toastId });
      }
    } catch {
      toast.error("Connection error", { id: toastId });
    } finally {
      setSavingBackup(false);
    }
  }

  function toggleBackup(next: boolean) {
    setBackupEnabled(next);
    saveBackupSettings(next);
  }

  async function runBackupNow() {
    setBackingUpNow(true);
    const toastId = toast.loading("Creating backup...");
    try {
      const res = await fetch(`${API}/backups`, { method: "POST" });
      if (res.ok) {
        const info = (await res.json().catch(() => null)) as BackupInfo | null;
        toast.success("Backup created", {
          id: toastId,
          description: info ? info.name : undefined,
        });
        loadBackups();
        // Refresh last-run stamp.
        fetch(`${API}/settings`)
          .then((r) => (r.ok ? r.json() : null))
          .then((d) => d && setBackupLastRun(d.backup_last_run ?? null))
          .catch(() => {});
      } else {
        toast.error("Failed to create backup", { id: toastId });
      }
    } catch {
      toast.error("Connection error", { id: toastId });
    } finally {
      setBackingUpNow(false);
    }
  }

  async function runBackfill() {
    if (
      !confirm(
        "Fill the purchase-day exchange rate for transactions that don't have one yet? This changes BRL invested/profit to reflect what you really paid.",
      )
    )
      return;
    setBackfilling(true);
    const toastId = toast.loading("Backfilling exchange rates...");
    try {
      const res = await fetch(`${API}/transactions/backfill-rates`, {
        method: "POST",
      });
      if (res.ok) {
        const body = (await res.json().catch(() => null)) as {
          updated?: number;
          failed?: number;
          candidates?: number;
        } | null;
        toast.success("Backfill complete", {
          id: toastId,
          description: `Updated ${body?.updated ?? 0}, failed ${body?.failed ?? 0} of ${body?.candidates ?? 0}.`,
        });
        refreshData();
      } else {
        toast.error("Backfill failed", { id: toastId });
      }
    } catch {
      toast.error("Connection error", { id: toastId });
    } finally {
      setBackfilling(false);
    }
  }

  return (
    <DashboardLayout
      onRefresh={refreshData}
      isLoading={loading}
      hideValues={hideValues}
      onToggleHideValues={toggleHideValues}
    >
      <div className="py-8 max-w-xl mx-auto space-y-6">
        <h1 className="text-2xl font-bold tracking-tight">Settings</h1>

        <Card>
          <CardHeader>
            <CardTitle className="text-base">USD → BRL rate</CardTitle>
          </CardHeader>
          <CardContent className="space-y-3">
            <p className="text-sm text-muted-foreground">
              The current rate used to value USD holdings. Use “Update prices” on
              the dashboard to fetch it live, or set it manually here.
            </p>
            <div className="flex items-end gap-3">
              <div className="flex-1 space-y-1">
                <Label htmlFor="usdRate">USD 1 = R$</Label>
                <Input
                  id="usdRate"
                  type="number"
                  step="0.0001"
                  value={usdRate}
                  onChange={(e) => setUsdRate(e.target.value)}
                />
              </div>
              <Button onClick={saveUsdRate} disabled={savingRate}>
                {savingRate ? "Saving..." : "Save"}
              </Button>
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-base">IOF (foreign exchange tax)</CardTitle>
          </CardHeader>
          <CardContent className="space-y-3">
            <p className="text-sm text-muted-foreground">
              Added on top of the historical FX rate when computing the real cost of
              USD purchases. Buy and sell differ; update these whenever the
              government changes them. Changes apply to <strong>future</strong>{" "}
              transactions only — existing ones keep the rate they were saved with.
            </p>
            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1">
                <Label htmlFor="iofBuy">IOF buy (%)</Label>
                <Input
                  id="iofBuy"
                  type="number"
                  step="0.01"
                  value={iofBuyPct}
                  onChange={(e) => setIofBuyPct(e.target.value)}
                />
              </div>
              <div className="space-y-1">
                <Label htmlFor="iofSell">IOF sell (%)</Label>
                <Input
                  id="iofSell"
                  type="number"
                  step="0.01"
                  value={iofSellPct}
                  onChange={(e) => setIofSellPct(e.target.value)}
                />
              </div>
            </div>
            <Button onClick={saveIof} disabled={savingIof}>
              {savingIof ? "Saving..." : "Save IOF"}
            </Button>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-base">Automatic backups</CardTitle>
          </CardHeader>
          <CardContent className="space-y-4">
            <p className="text-sm text-muted-foreground">
              Takes a consistent snapshot of the database on a schedule and keeps
              the most recent ones. Snapshots use SQLite’s{" "}
              <code className="text-xs">VACUUM INTO</code>, so they’re safe to run
              while the app is in use.
            </p>

            <div className="flex items-center justify-between">
              <div className="space-y-0.5">
                <Label>Enable scheduled backups</Label>
                <p className="text-xs text-muted-foreground">
                  {backupLastRun
                    ? `Last backup: ${formatDateTime(backupLastRun)}`
                    : "No automatic backup has run yet."}
                </p>
              </div>
              <Switch
                checked={backupEnabled}
                onCheckedChange={toggleBackup}
                disabled={savingBackup}
              />
            </div>

            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1">
                <Label htmlFor="backupInterval">Every (hours)</Label>
                <Input
                  id="backupInterval"
                  type="number"
                  min="1"
                  step="1"
                  value={backupIntervalHours}
                  onChange={(e) => setBackupIntervalHours(e.target.value)}
                />
              </div>
              <div className="space-y-1">
                <Label htmlFor="backupRetention">Keep (files)</Label>
                <Input
                  id="backupRetention"
                  type="number"
                  min="0"
                  step="1"
                  value={backupRetention}
                  onChange={(e) => setBackupRetention(e.target.value)}
                />
              </div>
            </div>
            <p className="text-xs text-muted-foreground">
              Keep 0 to never delete old backups. Older files beyond this count are
              pruned automatically after each snapshot.
            </p>

            <div className="flex gap-3">
              <Button onClick={() => saveBackupSettings()} disabled={savingBackup}>
                {savingBackup ? "Saving..." : "Save schedule"}
              </Button>
              <Button
                variant="outline"
                onClick={runBackupNow}
                disabled={backingUpNow}
              >
                {backingUpNow ? "Backing up..." : "Back up now"}
              </Button>
            </div>

            {backups.length > 0 && (
              <div className="border-t pt-3 space-y-2">
                <p className="text-sm font-medium">Recent backups</p>
                <ul className="space-y-1">
                  {backups.map((b) => (
                    <li
                      key={b.name}
                      className="flex items-center justify-between gap-2 text-sm"
                    >
                      <span className="truncate text-muted-foreground">
                        {formatDateTime(b.created_at)} · {formatBytes(b.size_bytes)}
                      </span>
                      <a
                        href={`${API}/backups/download/${encodeURIComponent(b.name)}`}
                        className="inline-flex items-center gap-1 text-primary hover:underline shrink-0"
                      >
                        <Download className="h-3.5 w-3.5" />
                        Download
                      </a>
                    </li>
                  ))}
                </ul>
              </div>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-base">Backfill purchase-day rates</CardTitle>
          </CardHeader>
          <CardContent className="space-y-3">
            <p className="text-sm text-muted-foreground">
              Fills the historical USD→BRL rate (plus IOF) for older transactions
              that don’t have one yet, so BRL invested/profit reflect what you really
              paid. Safe to run multiple times; only untouched rows change.
            </p>
            <Button
              variant="outline"
              onClick={runBackfill}
              disabled={backfilling}
            >
              {backfilling ? "Backfilling..." : "Run backfill"}
            </Button>
          </CardContent>
        </Card>
      </div>
    </DashboardLayout>
  );
}
