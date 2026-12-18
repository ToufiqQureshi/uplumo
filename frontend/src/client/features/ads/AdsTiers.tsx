import type { ReactNode } from "react";
import { Badge } from "@/client/components/ui/badge";
import {
  formatPrice,
  priceIn,
  taxNote,
  type Currency,
} from "@/client/features/billing/plan/planApi";
import type { AdsTier } from "./adsApi";

/** Whole days left until `until`, counting a part day as a day. */
export function daysLeft(until: string, now = Date.now()): number {
  return Math.max(0, Math.ceil((Date.parse(until) - now) / 86_400_000));
}

function limitIn(tier: AdsTier, currency: Currency) {
  return formatPrice(
    currency === "USD" ? tier.adSpendUsd : tier.adSpendInr,
    currency,
  );
}

/**
 * The Uplumo Ads tiers side by side. `action` renders the buy control, so the
 * Ads dashboard (another origin, where checkout cannot open) can link to
 * Billing while Billing itself opens the payment window.
 */
export function AdsTierCards({
  tiers,
  currency,
  currentId,
  action,
}: {
  tiers: AdsTier[];
  currency: Currency;
  currentId?: string;
  action: (tier: AdsTier, price: string) => ReactNode;
}) {
  return (
    <ul className="grid gap-3 md:grid-cols-3">
      {tiers.map((tier) => {
        const price = `${formatPrice(priceIn(tier, currency), currency)}${taxNote(currency)}`;
        return (
          <li
            key={tier.id}
            className="flex flex-col gap-3 rounded-xl border border-border bg-card p-4"
          >
            <div className="flex items-center justify-between gap-2">
              <h3 className="font-semibold">
                {tier.name.replace(/ \(.*\)$/, "")}
              </h3>
              {tier.id === currentId ? (
                <Badge variant="soft">Your tier</Badge>
              ) : null}
            </div>
            <p className="text-2xl font-semibold tracking-tight">
              {price}
              <span className="text-sm font-normal text-muted-foreground">
                {" "}
                / {tier.adsDays} days
              </span>
            </p>
            <ul className="space-y-1 text-sm text-muted-foreground">
              <li>
                Launch up to {limitIn(tier, currency)} of ad budget per{" "}
                {tier.adsDays} days
              </li>
              <li>
                {tier.adAccounts}{" "}
                {tier.adAccounts === 1 ? "ad account" : "ad accounts"}
              </li>
              <li>Google Ads Search campaigns</li>
            </ul>
            <div className="mt-auto">{action(tier, price)}</div>
          </li>
        );
      })}
    </ul>
  );
}

export const tierRules = (adsDays: number) =>
  `One payment for ${adsDays} days, not a subscription, and it does not use your credits. The same tier again adds ${adsDays} days and the same budget. A different tier starts ${adsDays} days from payment at its full price.`;
