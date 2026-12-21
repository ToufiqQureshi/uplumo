import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { CopyButton } from "@/client/components/CopyButton";
import { PageHeader } from "@/client/components/PageHeader";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/client/components/ui/card";
import { Input } from "@/client/components/ui/input";
import { formatAmount } from "@/client/features/billing/receipts/receiptsApi";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import {
  formatRate,
  referralLink,
  referralOverviewQueryOptions,
  requestWithdrawal,
  type Commission,
  type ReferralOverview,
  type Wallet,
  type Withdrawal,
} from "./referralsApi";

const dateFormat = new Intl.DateTimeFormat(undefined, { dateStyle: "medium" });
const formatDate = (iso: string) => dateFormat.format(new Date(iso));

const commissionStatus: Record<Commission["status"], string> = {
  pending: "Pending",
  available: "In wallet",
  refunded: "Refunded",
};
const withdrawalStatus: Record<Withdrawal["status"], string> = {
  requested: "Requested",
  paid: "Paid",
  rejected: "Rejected",
};

/** Refer & earn: the workspace's link, what it earned and its wallets. */
export function ReferralsPage() {
  const overview = useQuery(referralOverviewQueryOptions());
  return (
    <div className="h-full overflow-auto px-4 py-4 pb-24 md:px-6 md:py-6 md:pb-8">
      <div className="mx-auto max-w-5xl space-y-6">
        <PageHeader
          title="Refer & earn"
          description="Share your link. When someone you bring pays for Uplumo, you earn a share of what they pay."
        />
        {overview.isPending ? (
          <p className="text-sm text-muted-foreground">Loading…</p>
        ) : overview.isError ? (
          <p className="text-sm text-destructive">
            {getStandardErrorMessage(overview.error)}
          </p>
        ) : (
          <Overview data={overview.data} />
        )}
      </div>
    </div>
  );
}

function Overview({ data }: { data: ReferralOverview }) {
  const link = referralLink(data.code);
  // A wallet with nothing in it, ever, is not shown.
  const wallets = data.wallets.filter(
    (w) =>
      w.pending !== 0 ||
      w.available !== 0 ||
      w.requested !== 0 ||
      w.withdrawn !== 0,
  );
  return (
    <>
      <Card>
        <CardHeader>
          <CardTitle>
            <h2>Your referral link</h2>
          </CardTitle>
          <CardDescription>
            Anyone who signs up from this link and pays is yours. Your code is{" "}
            <span className="font-mono font-medium text-foreground">
              {data.code}
            </span>
            .
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-wrap items-center gap-2">
          <code className="min-w-0 flex-1 truncate rounded-md border border-border bg-muted px-3 py-2 text-sm">
            {link}
          </code>
          <CopyButton
            value={link}
            label="Copy link"
            successMessage="Referral link copied"
            size="sm"
          />
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>
            <h2>How you earn</h2>
          </CardTitle>
          <CardDescription>
            Sign-ups earn nothing. You earn only when the person you referred
            pays, for {data.months} months from their first payment. If they
            leave sooner, earnings stop with their last payment.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-sm">
          <ul className="space-y-1">
            {data.rates.map((rate) => (
              <li key={rate.item} className="flex justify-between gap-4">
                <span>{rate.itemName}</span>
                <span className="font-medium">
                  {formatRate(rate.rateBps)} of every payment
                </span>
              </li>
            ))}
          </ul>
          <p className="text-muted-foreground">
            Each commission shows as pending at once and moves to your wallet
            after {data.holdBusinessDays} business days. A refunded payment
            takes its commission back. Other plans and add-ons earn nothing.
          </p>
        </CardContent>
      </Card>

      <div className="grid gap-3 sm:grid-cols-2">
        <Stat label="Workspaces you referred" value={data.referred} />
        <Stat label="Of them paying" value={data.paying} />
      </div>

      {wallets.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          No earnings yet. Your wallet appears here after your first referred
          payment.
        </p>
      ) : (
        <div className="grid gap-3 md:grid-cols-2">
          {wallets.map((wallet) => (
            <WalletCard key={wallet.currency} wallet={wallet} />
          ))}
        </div>
      )}

      {data.commissions.length > 0 ? (
        <Card>
          <CardHeader>
            <CardTitle>
              <h2>Earnings</h2>
            </CardTitle>
          </CardHeader>
          <CardContent>
            <ul className="divide-y divide-border text-sm">
              {data.commissions.map((c, i) => (
                <li
                  key={`${c.paidAt}-${i}`}
                  className="flex flex-wrap items-center gap-x-4 gap-y-1 py-2"
                >
                  <span className="w-28 text-muted-foreground">
                    {formatDate(c.paidAt)}
                  </span>
                  <span className="flex-1">
                    {c.itemName} · {formatRate(c.rateBps)}
                  </span>
                  <Badge
                    variant={c.status === "available" ? "default" : "outline"}
                  >
                    {commissionStatus[c.status]}
                    {c.status === "pending"
                      ? `, ${formatDate(c.availableAt)}`
                      : ""}
                  </Badge>
                  <span className="w-24 text-right font-medium">
                    {formatAmount(c.amount, c.currency)}
                  </span>
                </li>
              ))}
            </ul>
          </CardContent>
        </Card>
      ) : null}

      {data.withdrawals.length > 0 ? (
        <Card>
          <CardHeader>
            <CardTitle>
              <h2>Withdrawals</h2>
            </CardTitle>
          </CardHeader>
          <CardContent>
            <ul className="divide-y divide-border text-sm">
              {data.withdrawals.map((w) => (
                <li
                  key={w.id}
                  className="flex flex-wrap items-center gap-x-4 gap-y-1 py-2"
                >
                  <span className="w-28 text-muted-foreground">
                    {formatDate(w.createdAt)}
                  </span>
                  <span className="flex-1 text-muted-foreground">{w.note}</span>
                  <Badge variant={w.status === "paid" ? "default" : "outline"}>
                    {withdrawalStatus[w.status]}
                  </Badge>
                  <span className="w-24 text-right font-medium">
                    {formatAmount(w.amount, w.currency)}
                  </span>
                </li>
              ))}
            </ul>
          </CardContent>
        </Card>
      ) : null}
    </>
  );
}

function Stat({ label, value }: { label: string; value: number }) {
  return (
    <div className="rounded-xl border border-border bg-card p-4">
      <p className="text-sm text-muted-foreground">{label}</p>
      <p className="text-2xl font-semibold">{value}</p>
    </div>
  );
}

function WalletCard({ wallet }: { wallet: Wallet }) {
  const money = (n: number) => formatAmount(n, wallet.currency);
  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h2>{wallet.currency} wallet</h2>
        </CardTitle>
        <CardDescription>
          Minimum withdrawal {money(wallet.minWithdrawal)}.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-3 text-sm">
        <dl className="space-y-1">
          <Row label="Available to withdraw" value={money(wallet.available)} />
          {wallet.pending > 0 ? (
            <Row
              label={
                wallet.nextAvailableAt
                  ? `Pending (next on ${formatDate(wallet.nextAvailableAt)})`
                  : "Pending"
              }
              value={money(wallet.pending)}
            />
          ) : null}
          {wallet.requested > 0 ? (
            <Row
              label="Withdrawal on its way"
              value={money(wallet.requested)}
            />
          ) : null}
          {wallet.withdrawn > 0 ? (
            <Row label="Paid to you" value={money(wallet.withdrawn)} />
          ) : null}
        </dl>
        {wallet.canWithdraw ? <WithdrawForm wallet={wallet} /> : null}
      </CardContent>
    </Card>
  );
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex justify-between gap-4">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="font-medium">{value}</dd>
    </div>
  );
}

function WithdrawForm({ wallet }: { wallet: Wallet }) {
  const queryClient = useQueryClient();
  const [details, setDetails] = useState("");
  // A second click before the button disables itself must not ask again.
  const sending = useRef(false);
  const withdraw = useMutation({
    mutationFn: () =>
      requestWithdrawal({
        currency: wallet.currency,
        payoutDetails: details,
      }),
    onSettled: () => {
      sending.current = false;
      return queryClient.invalidateQueries({
        queryKey: referralOverviewQueryOptions().queryKey,
      });
    },
  });
  return (
    <form
      className="space-y-2"
      onSubmit={(e) => {
        e.preventDefault();
        if (sending.current) return;
        sending.current = true;
        withdraw.mutate();
      }}
    >
      <label className="block space-y-1">
        <span className="text-muted-foreground">
          Where should we send {formatAmount(wallet.available, wallet.currency)}
          ?
        </span>
        <Input
          value={details}
          onChange={(e) => setDetails(e.target.value)}
          maxLength={500}
          required
          minLength={3}
          placeholder={
            wallet.currency === "INR"
              ? "UPI ID, or bank account and IFSC"
              : "PayPal or Wise email"
          }
        />
      </label>
      <Button type="submit" size="sm" disabled={withdraw.isPending}>
        Withdraw {formatAmount(wallet.available, wallet.currency)}
      </Button>
      {withdraw.isError ? (
        <p className="text-destructive">
          {getStandardErrorMessage(withdraw.error)}
        </p>
      ) : null}
    </form>
  );
}
