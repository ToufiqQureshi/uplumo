import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { z } from "zod";
import { apiRequest } from "@/client/lib/uplumoApi";
import { Button } from "@/client/components/ui/button";
import { ErrorState } from "@/client/components/ErrorState";
import {
  formatPrice,
  priceIn,
  taxNote,
} from "@/client/features/billing/plan/planApi";
import { paymentFailedMessage } from "@/client/features/billing/plan/razorpay";
import { usePackCheckout } from "@/client/features/billing/credits/usePackCheckout";

const offerSchema = z.object({
  active: z.boolean(),
  activeUntil: z.string().nullable(),
  creditsLeft: z.number(),
  unlimited: z.boolean(),
  canBuy: z.boolean(),
  pack: z.object({
    id: z.string(),
    name: z.string(),
    priceInr: z.number(),
    priceUsd: z.number(),
    rifzaDays: z.number(),
    rifzaCredits: z.number(),
  }),
});
export type RifzaOffer = z.infer<typeof offerSchema>;

const rifzaOfferKey = ["billing", "rifza"] as const;

// A granted purchase changes the card and GrowMy's own page.
const RIFZA_GRANTED = [rifzaOfferKey, ["analyst"]] as const;

/** Whole days left until `until`, counting a part day as a day. */
export function daysLeft(until: string, now = Date.now()): number {
  return Math.max(0, Math.ceil((Date.parse(until) - now) / 86_400_000));
}

const dateFormat = new Intl.DateTimeFormat("en-GB", {
  day: "numeric",
  month: "long",
  year: "numeric",
});

/**
 * The GrowMy add-on: what it costs, whether it is running, its days and
 * credits left, and the button that buys or renews it. Renewing early adds
 * the days to the time left, so the button is always offered.
 */
export function RifzaAddOnCard({
  canManageBilling,
}: {
  canManageBilling: boolean;
}) {
  const offer = useQuery({
    queryKey: rifzaOfferKey,
    queryFn: () => apiRequest("/api/v1/billing/rifza", offerSchema),
    retry: false,
  });
  const { currency, checkout, granted, waiting, reset, failed } =
    usePackCheckout({
      enabled: Boolean(offer.data?.canBuy),
      granted: RIFZA_GRANTED,
    });
  if (offer.isError)
    return (
      <p role="alert" className="text-sm">
        Could not load GrowMy.{" "}
        <Button variant="ghost" onClick={() => void offer.refetch()}>
          Retry
        </Button>
      </p>
    );
  const data = offer.data;
  if (!data) return null;
  const { pack } = data;
  const price = currency
    ? `${formatPrice(priceIn(pack, currency), currency)}${taxNote(currency)}`
    : null;
  const left = data.activeUntil ? daysLeft(data.activeUntil) : 0;
  return (
    <section
      id="rifza"
      aria-labelledby="rifza-addon"
      className="space-y-3 rounded-xl border border-border p-5"
    >
      <h2 id="rifza-addon" className="text-lg font-semibold">
        GrowMy, your AI SEO analyst
      </h2>
      {data.unlimited ? (
        <p className="text-sm text-muted-foreground">
          Included for your workspace.
        </p>
      ) : data.active && data.activeUntil ? (
        <div className="space-y-2 text-sm">
          <p>
            Active until {dateFormat.format(new Date(data.activeUntil))} ·{" "}
            {left === 1 ? "1 day left" : `${left} days left`}
          </p>
          <CreditsBar left={data.creditsLeft} total={pack.rifzaCredits} />
        </div>
      ) : (
        <p className="text-sm text-muted-foreground">
          Every week GrowMy reads your Google data, tracked keywords,
          opportunities and site audit, tells you what changed and what to do
          first, and emails it to you. Each purchase gives {pack.rifzaDays} days
          and {pack.rifzaCredits.toLocaleString("en-US")} GrowMy credits of its
          own; your plan's credits are never used without asking.
        </p>
      )}
      {data.unlimited ? null : !data.canBuy ? (
        <p className="text-sm">
          GrowMy is an add-on for paid plans.{" "}
          <Link to="/billing/plan" className="underline underline-offset-4">
            See plans
          </Link>
        </p>
      ) : !canManageBilling ? (
        <p className="text-sm">Ask a workspace owner or admin to buy GrowMy.</p>
      ) : price ? (
        <div className="flex flex-wrap items-center gap-3">
          <Button
            disabled={checkout.isPending || waiting}
            onClick={() => checkout.mutate({ id: pack.id, name: pack.name })}
          >
            {data.active ? `Renew for ${price}` : `Get GrowMy for ${price}`}
          </Button>
          <span className="text-xs text-muted-foreground">
            One-time payment for {pack.rifzaDays} days, not a subscription.
            {data.active
              ? ` Renewing now adds ${pack.rifzaDays} days to the time left.`
              : ""}
          </span>
        </div>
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
          Payment verified. GrowMy is ready.{" "}
          <Button variant="ghost" onClick={reset}>
            Close
          </Button>
        </p>
      ) : null}
    </section>
  );
}

function CreditsBar({ left, total }: { left: number; total: number }) {
  const share = total > 0 ? Math.min(100, (left / total) * 100) : 0;
  return (
    <div className="space-y-1">
      <div
        role="progressbar"
        aria-label="GrowMy credits left"
        aria-valuemin={0}
        aria-valuemax={total}
        aria-valuenow={left}
        className="h-2 w-full max-w-sm overflow-hidden rounded-full bg-muted"
      >
        <div className="h-full bg-primary" style={{ width: `${share}%` }} />
      </div>
      <p className="text-xs text-muted-foreground">
        {left.toLocaleString("en-US")} GrowMy credits left
        {left > total ? "" : ` of ${total.toLocaleString("en-US")}`}
      </p>
    </div>
  );
}
