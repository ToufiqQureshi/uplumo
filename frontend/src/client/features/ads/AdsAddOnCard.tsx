import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { z } from "zod";
import { ErrorState } from "@/client/components/ErrorState";
import { Button } from "@/client/components/ui/button";
import { apiRequest } from "@/client/lib/uplumoApi";
import { paymentFailedMessage } from "@/client/features/billing/plan/razorpay";
import { usePackCheckout } from "@/client/features/billing/credits/usePackCheckout";
import { AdsTierCards, daysLeft, tierRules } from "./AdsTiers";

const offerSchema = z.object({
  active: z.boolean(),
  unlimited: z.boolean(),
  packId: z.string().optional(),
  activeUntil: z.string().nullable(),
  canBuy: z.boolean(),
  tiers: z
    .array(
      z.object({
        id: z.string(),
        name: z.string(),
        priceInr: z.number(),
        priceUsd: z.number(),
        adsDays: z.number(),
        adSpendInr: z.number(),
        adSpendUsd: z.number(),
        adAccounts: z.number(),
      }),
    )
    .nullable()
    .transform((rows) => rows ?? []),
});

const offerKey = ["billing", "ads"] as const;
// A granted purchase changes this card and every project's Ads dashboard.
const ADS_GRANTED = [offerKey, ["ads"]] as const;

/**
 * Buys Uplumo Ads, the Google Ads dashboard add-on. It is paid for here,
 * where the payment windows open; the Ads dashboard on its own address links
 * to this card.
 */
export function AdsAddOnCard({
  canManageBilling,
}: {
  canManageBilling: boolean;
}) {
  const offer = useQuery({
    queryKey: offerKey,
    queryFn: () => apiRequest("/api/v1/billing/ads", offerSchema),
    retry: false,
  });
  const { currency, checkout, granted, waiting, reset, failed } =
    usePackCheckout({
      enabled: Boolean(offer.data?.canBuy),
      granted: ADS_GRANTED,
    });
  if (offer.isError)
    return (
      <p role="alert" className="text-sm">
        Could not load Uplumo Ads.{" "}
        <Button variant="ghost" onClick={() => void offer.refetch()}>
          Retry
        </Button>
      </p>
    );
  const data = offer.data;
  // Free plans are told on the pricing page; nothing to show here.
  if (!data || data.unlimited || (!data.canBuy && !data.active)) return null;
  const left = data.activeUntil ? daysLeft(data.activeUntil) : 0;
  return (
    <section
      id="ads-addon"
      aria-labelledby="ads-addon-title"
      className="space-y-4 rounded-xl border border-border p-5"
    >
      <div>
        <h2 id="ads-addon-title" className="text-lg font-semibold">
          Uplumo Ads for Google Ads
        </h2>
        <p className="mt-1 text-sm text-muted-foreground">
          Create, launch and pause Google Search campaigns from your own Google
          Ads account, and see what they spend and bring in. You pay Google
          directly for the ads; Uplumo only charges the price below.
        </p>
      </div>
      {data.active && data.activeUntil ? (
        <p className="text-sm">
          {data.tiers.find((tier) => tier.id === data.packId)?.name ??
            "Uplumo Ads"}{" "}
          is active · {left === 1 ? "1 day left" : `${left} days left`}
        </p>
      ) : null}
      {!canManageBilling ? (
        <p className="text-sm">Ask a workspace owner or admin to buy it.</p>
      ) : currency ? (
        <AdsTierCards
          tiers={data.tiers}
          currency={currency}
          currentId={data.active ? data.packId : undefined}
          action={(tier, price) => (
            <Button
              disabled={checkout.isPending || waiting}
              onClick={() => checkout.mutate({ id: tier.id, name: tier.name })}
            >
              {tier.id === data.packId && data.active
                ? `Renew for ${price}`
                : `Get for ${price}`}
            </Button>
          )}
        />
      ) : null}
      {data.tiers[0] ? (
        <p className="text-xs text-muted-foreground">
          {tierRules(data.tiers[0].adsDays)}{" "}
          <Link to="/billing/plan" className="underline underline-offset-4">
            See plans
          </Link>
        </p>
      ) : null}
      {failed ? (
        <ErrorState
          title="Payment didn't go through"
          message={paymentFailedMessage(failed.reason, failed.packName)}
          onRetry={() =>
            checkout.mutate({ id: failed.packId, name: failed.packName })
          }
        />
      ) : null}
      {checkout.error ? (
        <p role="alert" className="text-sm text-destructive">
          {checkout.error.message}
        </p>
      ) : null}
      {waiting ? (
        <p role="status" className="text-sm">
          Payment received. Waiting for the payment provider to confirm it; this
          usually takes under a minute. Do not pay again.
        </p>
      ) : null}
      {granted ? (
        <p role="status" className="text-sm">
          Payment verified. Uplumo Ads is ready.{" "}
          <Button variant="ghost" onClick={reset}>
            Close
          </Button>
        </p>
      ) : null}
    </section>
  );
}
