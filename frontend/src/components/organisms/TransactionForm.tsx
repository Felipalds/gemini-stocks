import { useEffect, useRef } from "react";
import { useForm, useWatch, type Resolver } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import * as z from "zod";
import { Button } from "@/components/ui/button";
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { useApp } from "@/contexts/AppContext";
import { TransactionPreview } from "@/components/organisms/TransactionPreview";
import { DateField } from "@/components/molecules/DateField";

// 1. Define the Validation Schema (Zod)
export const transactionFormSchema = z.object({
  symbol: z
    .string()
    .min(2, "Symbol must be at least 2 characters")
    .toUpperCase(),
  type: z.enum(["BUY", "SELL"]),
  quantity: z.coerce.number(),
  price: z.coerce.number().min(0.01, "Price must be positive"),
  fee: z.coerce.number().min(0, "Fee cannot be negative"),
  currency: z.enum(["USD", "BRL"]),
  date: z.string().refine((val) => !isNaN(Date.parse(val)), "Invalid date"),
  note: z.string().optional(),
  // Effective USD→BRL rate (FX + IOF) paid on the purchase date. Auto-filled for
  // USD transactions, editable to match a broker note. Omitted/0 → backend
  // computes it from the date.
  exchange_rate: z.coerce.number().optional(),
});

export type TransactionFormValues = z.infer<typeof transactionFormSchema>;

interface TransactionFormFieldsProps {
  defaultValues?: Partial<TransactionFormValues>;
  /**
   * Called on submit. `opts.createNew` is true when the user clicked
   * "Save & Add Another"; on a resolved save the form clears itself so another
   * transaction can be entered. Throw/reject to signal failure (form won't reset).
   */
  onSubmit: (
    values: TransactionFormValues,
    opts: { createNew: boolean },
  ) => void | Promise<void>;
  onCancel?: () => void;
  submitLabel?: string;
  saving?: boolean;
  /** Show the extra "Save & Add Another" button (create flow only). */
  showSaveAndNew?: boolean;
  /** When editing, exclude this id from position preview */
  excludeTransactionId?: string;
}

export function TransactionFormFields({
  defaultValues,
  onSubmit,
  onCancel,
  submitLabel = "Save Transaction",
  saving = false,
  showSaveAndNew = false,
  excludeTransactionId,
}: TransactionFormFieldsProps) {
  const { transactions, dollarRate, stockPrices } = useApp();
  // Known tickers for quick selection; free-text is still allowed since the
  // backend lazily creates a ticker for any unknown symbol on a transaction.
  const knownSymbols = Array.from(
    new Set(stockPrices.map((s) => s.symbol)),
  ).sort();
  const form = useForm<TransactionFormValues>({
    // z.coerce.* gives the schema an `unknown` input type while its output
    // is the parsed value; the resolver from @hookform/resolvers v5 surfaces
    // that mismatch. Cast keeps the form API working with the output type.
    resolver: zodResolver(transactionFormSchema) as unknown as Resolver<TransactionFormValues>,
    defaultValues: {
      symbol: "",
      type: "BUY",
      quantity: 1,
      price: 0,
      fee: 0,
      currency: "USD",
      note: "",
      date: new Date().toISOString().split("T")[0],
      ...defaultValues,
    },
  });

  // Auto-fill the USD→BRL rate (historical FX + IOF) from the purchase date.
  // We don't overwrite a rate the user already has — an existing one when editing,
  // or one they've typed themselves (tracked via rateManuallySet).
  const [currency, date, txType] = useWatch({
    control: form.control,
    name: ["currency", "date", "type"],
  });
  const rateManuallySet = useRef(Boolean(defaultValues?.exchange_rate));
  // Which button triggered the submit; read inside the submit handler.
  const createNewRef = useRef(false);

  const handleSubmit = form.handleSubmit(async (values) => {
    const createNew = createNewRef.current;
    createNewRef.current = false;
    // If onSubmit rejects (save failed), the reset below is skipped.
    await onSubmit(values, { createNew });
    if (createNew) {
      // Clear for the next entry, but keep currency + date (common when logging
      // several trades from the same broker note / day). exchange_rate is dropped
      // so the auto-fill effect refetches it for the new (blank) entry.
      const { currency: keepCurrency, date: keepDate } = form.getValues();
      form.reset({
        symbol: "",
        type: "BUY",
        quantity: 1,
        price: 0,
        fee: 0,
        currency: keepCurrency,
        note: "",
        date: keepDate,
        exchange_rate: undefined,
      });
      rateManuallySet.current = false;
      form.setFocus("symbol");
    }
  });

  useEffect(() => {
    if (currency !== "USD") return;
    if (rateManuallySet.current) return;
    const params = new URLSearchParams({ from: "USD", date, type: txType });
    fetch(`http://localhost:8080/currencies/rate?${params.toString()}`)
      .then((r) => (r.ok ? r.json() : null))
      .then((d) => {
        if (d && typeof d.rate === "number" && d.rate > 0) {
          form.setValue("exchange_rate", Number(d.rate.toFixed(4)));
        }
      })
      .catch(() => {});
  }, [currency, date, txType, form]);

  return (
    <Form {...form}>
      <form onSubmit={handleSubmit} className="space-y-4">
        <div className="grid grid-cols-2 gap-4">
          {/* Symbol */}
          <FormField
            control={form.control}
            name="symbol"
            render={({ field }) => (
              <FormItem>
                <FormLabel>Ticker Symbol</FormLabel>
                <FormControl>
                  <Input
                    placeholder="AAPL"
                    list="known-tickers"
                    {...field}
                  />
                </FormControl>
                <datalist id="known-tickers">
                  {knownSymbols.map((s) => (
                    <option key={s} value={s} />
                  ))}
                </datalist>
                <FormMessage />
              </FormItem>
            )}
          />

          {/* Type */}
          <FormField
            control={form.control}
            name="type"
            render={({ field }) => (
              <FormItem>
                <FormLabel>Type</FormLabel>
                <Select
                  onValueChange={field.onChange}
                  defaultValue={field.value}
                >
                  <FormControl>
                    <SelectTrigger>
                      <SelectValue placeholder="Select type" />
                    </SelectTrigger>
                  </FormControl>
                  <SelectContent>
                    <SelectItem value="BUY">Buy</SelectItem>
                    <SelectItem value="SELL">Sell</SelectItem>
                  </SelectContent>
                </Select>
                <FormMessage />
              </FormItem>
            )}
          />
        </div>

        <div className="grid grid-cols-3 gap-4">
          {/* Quantity */}
          <FormField
            control={form.control}
            name="quantity"
            render={({ field }) => (
              <FormItem>
                <FormLabel>Quantity</FormLabel>
                <FormControl>
                  <Input type="number" {...field} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />

          {/* Price */}
          <FormField
            control={form.control}
            name="price"
            render={({ field }) => (
              <FormItem>
                <FormLabel>Price per Share</FormLabel>
                <FormControl>
                  <Input type="number" step="0.01" {...field} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />

          {/* Fee */}
          <FormField
            control={form.control}
            name="fee"
            render={({ field }) => (
              <FormItem>
                <FormLabel>Fee</FormLabel>
                <FormControl>
                  <Input type="number" step="0.01" {...field} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
        </div>

        {/* Currency */}
        <FormField
          control={form.control}
          name="currency"
          render={({ field }) => (
            <FormItem>
              <FormLabel>Currency</FormLabel>
              <Select onValueChange={field.onChange} defaultValue={field.value}>
                <FormControl>
                  <SelectTrigger>
                    <SelectValue placeholder="Select currency" />
                  </SelectTrigger>
                </FormControl>
                <SelectContent>
                  <SelectItem value="USD">USD ($)</SelectItem>
                  <SelectItem value="BRL">BRL (R$)</SelectItem>
                </SelectContent>
              </Select>
              <FormMessage />
            </FormItem>
          )}
        />

        {/* Exchange rate (USD only) — the effective BRL cost of each dollar */}
        {currency === "USD" && (
          <FormField
            control={form.control}
            name="exchange_rate"
            render={({ field }) => (
              <FormItem>
                <FormLabel>USD → BRL rate (incl. IOF)</FormLabel>
                <FormControl>
                  <Input
                    type="number"
                    step="0.0001"
                    placeholder="auto-filled from the purchase date"
                    {...field}
                    value={field.value ?? ""}
                    onChange={(e) => {
                      rateManuallySet.current = true;
                      field.onChange(e);
                    }}
                  />
                </FormControl>
                <p className="text-xs text-muted-foreground">
                  Auto-filled from the historical rate on the transaction date plus
                  IOF. Edit it to match your broker note for exact cost.
                </p>
                <FormMessage />
              </FormItem>
            )}
          />
        )}

        {/* Date */}
        <FormField
          control={form.control}
          name="date"
          render={({ field }) => (
            <FormItem>
              <FormLabel>Date</FormLabel>
              <FormControl>
                <DateField value={field.value} onChange={field.onChange} />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />

        {/* Note */}
        <FormField
          control={form.control}
          name="note"
          render={({ field }) => (
            <FormItem>
              <FormLabel>Note (Optional)</FormLabel>
              <FormControl>
                <Textarea
                  placeholder="Why did you make this trade?"
                  {...field}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />

        <TransactionPreview
          control={form.control}
          transactions={transactions}
          dollarRate={dollarRate}
          excludeTransactionId={excludeTransactionId}
        />

        <div className="flex justify-end gap-4 pt-4">
          {onCancel && (
            <Button type="button" variant="secondary" onClick={onCancel}>
              Cancel
            </Button>
          )}
          {showSaveAndNew && (
            <Button
              variant="secondary"
              type="submit"
              disabled={saving}
              onClick={() => {
                createNewRef.current = true;
              }}
            >
              {saving ? "Saving..." : "Save & Add Another"}
            </Button>
          )}
          <Button
            variant="outline"
            type="submit"
            disabled={saving}
            onClick={() => {
              createNewRef.current = false;
            }}
          >
            {saving ? "Saving..." : submitLabel}
          </Button>
        </div>
      </form>
    </Form>
  );
}
