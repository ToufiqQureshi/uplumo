import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import { Input } from "@/client/components/ui/input";
import { formatAmount } from "@/client/features/billing/receipts/receiptsApi";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import { QueryView } from "./StaffParts";
import {
  dateTimeFormat,
  decidePayout,
  payoutsQueryOptions,
  type StaffPayout,
} from "./staffApi";

/**
 * Referral withdrawals, open requests first. Staff send the money by hand
 * (UPI, bank, PayPal or Wise) and then mark it paid here; a rejected request
 * goes back to the customer's wallet.
 */
export function PayoutsPage() {
  const payouts = useQuery(payoutsQueryOptions());
  return (
    <QueryView query={payouts}>
      {({ withdrawals }) =>
        withdrawals.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            No referral withdrawals yet.
          </p>
        ) : (
          <ul className="space-y-3">
            {withdrawals.map((w) => (
              <PayoutCard key={w.id} payout={w} />
            ))}
          </ul>
        )
      }
    </QueryView>
  );
}

function PayoutCard({ payout }: { payout: StaffPayout }) {
  const queryClient = useQueryClient();
  const [note, setNote] = useState("");
  const decide = useMutation({
    mutationFn: (status: "paid" | "rejected") =>
      decidePayout(payout.id, status, note),
    onSettled: () =>
      queryClient.invalidateQueries({
        queryKey: payoutsQueryOptions().queryKey,
      }),
  });
  const open = payout.status === "requested";
  return (
    <li className="space-y-2 rounded-xl border border-border bg-card p-4 text-sm">
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-base font-semibold">
          {formatAmount(payout.amount, payout.currency)}
        </span>
        <Badge variant={open ? "default" : "outline"}>{payout.status}</Badge>
        <a
          href={`mailto:${payout.ownerEmail}`}
          className="font-medium hover:underline"
        >
          {payout.ownerEmail || "No owner"}
        </a>
        <span className="text-muted-foreground">
          {payout.workspace || payout.organizationId}
        </span>
        <span className="ml-auto text-muted-foreground">
          {dateTimeFormat.format(new Date(payout.createdAt))}
        </span>
      </div>
      <p className="whitespace-pre-wrap break-words">
        Pay to: {payout.payoutDetails}
      </p>
      {payout.note ? (
        <p className="text-muted-foreground">Note: {payout.note}</p>
      ) : null}
      {payout.shortBy > 0 ? (
        <p className="text-destructive">
          Do not pay: a refund since this request left the wallet{" "}
          {formatAmount(payout.shortBy, payout.currency)} short. Reject it, and
          the customer can ask again for what is left.
        </p>
      ) : null}
      {open ? (
        <div className="flex flex-wrap items-center gap-2">
          <Input
            className="max-w-sm"
            value={note}
            onChange={(e) => setNote(e.target.value)}
            maxLength={500}
            placeholder="Note for the customer (reference or reason)"
          />
          <Button
            size="sm"
            disabled={decide.isPending}
            onClick={() => decide.mutate("paid")}
          >
            Mark paid
          </Button>
          <Button
            size="sm"
            variant="outline"
            disabled={decide.isPending}
            onClick={() => decide.mutate("rejected")}
          >
            Reject
          </Button>
        </div>
      ) : null}
      {decide.isError ? (
        <p className="text-destructive">
          {getStandardErrorMessage(decide.error)}
        </p>
      ) : null}
    </li>
  );
}
