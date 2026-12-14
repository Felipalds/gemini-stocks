import { useNavigate } from "react-router-dom";
import { toast } from "sonner";
import { DashboardLayout } from "@/components/templates/DashboardLayout";
import {
  TransactionFormFields,
  type TransactionFormValues,
} from "@/components/organisms/TransactionForm";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { useApp } from "@/contexts/AppContext";

export default function AddTransactionPage() {
  const navigate = useNavigate();
  const { refreshData, loading, hideValues, toggleHideValues } = useApp();

  async function onSubmit(
    values: TransactionFormValues,
    opts: { createNew: boolean },
  ) {
    const payload = {
      ...values,
      date: new Date(values.date).toISOString(),
    };

    const res = await fetch("http://localhost:8080/transactions", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    });

    if (!res.ok) {
      toast.error("Error saving transaction");
      // Throw so the form keeps the user's input instead of resetting.
      throw new Error("Failed to save transaction");
    }

    refreshData();

    if (opts.createNew) {
      // Stay on the page; the form clears itself for the next entry.
      toast.success(`${values.symbol} saved — add another`);
    } else {
      navigate("/");
    }
  }

  return (
    <DashboardLayout
      onRefresh={refreshData}
      isLoading={loading}
      hideValues={hideValues}
      onToggleHideValues={toggleHideValues}
    >
      <div className="py-10">
        <Card className="max-w-xl mx-auto">
          <CardHeader>
            <CardTitle>New Transaction</CardTitle>
          </CardHeader>
          <CardContent>
            <TransactionFormFields
              onSubmit={onSubmit}
              onCancel={() => navigate("/")}
              submitLabel="Save Transaction"
              showSaveAndNew
            />
          </CardContent>
        </Card>
      </div>
    </DashboardLayout>
  );
}
