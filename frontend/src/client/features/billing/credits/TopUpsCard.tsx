import { useQuery } from "@tanstack/react-query";
import { z } from "zod";
import { apiRequest } from "@/client/lib/uplumoApi";
import { Button } from "@/client/components/ui/button";
import { formatPrice, priceIn, taxNote } from "../plan/planApi";
import { ErrorState } from "@/client/components/ErrorState";
import { paymentFailedMessage } from "../plan/razorpay";
import { usePackCheckout } from "./usePackCheckout";

const packsSchema = z.array(
  z.object({
    id: z.string(),
    name: z.string(),
    priceInr: z.number(),
    priceUsd: z.number(),
    credits: z.number(),
    sites: z.number(),
  }),
);

// What a granted pack changes on the page.
const PACK_GRANTED = [
  ["billing", "usage"],
  ["billing", "credits"],
  ["goBillingStatus"],
] as const;

type Pack = z.infer<typeof packsSchema>[number];

export function lifetime(pack: Pack) {
  if (pack.sites === 1)
    return "Adds 1 website for 30 days from payment. Buy one for each extra website.";
  return pack.sites > 0
    ? `Adds ${pack.sites} websites for 30 days from payment.`
    : "Used after your monthly credits. Lasts while your plan is active and ends with it.";
}

/** The card's heading names only what this plan can buy. */
export function packsHeading(packs: Pack[]) {
  const credits = packs.some((p) => p.credits > 0);
  const sites = packs.some((p) => p.sites > 0);
  if (credits && sites) return "Buy more credits or websites";
  return sites ? "Add more websites" : "Buy more credits";
}

/**
 * One-time credit packs (Pro and Business) and the per-website add-on
 * (every paid plan).
 * The server lists only what the workspace's plan may buy. A payment the
 * customer completed is only waited on, never offered again, so one
 * purchase cannot be paid twice.
 */
export function TopUpsCard({
  canManageBilling,
  enabled,
}: {
  canManageBilling: boolean;
  enabled: boolean;
}) {
  const { currency, checkout, paid, granted, waiting, status, reset, failed } =
    usePackCheckout({ enabled, granted: PACK_GRANTED });
  const packs = useQuery({
    queryKey: ["billing", "topups"],
    queryFn: () => apiRequest("/api/v1/billing/topups", packsSchema),
    enabled,
    staleTime: 60000,
  });
  if (!enabled) return null;
  if (packs.isError)
    return (
      <p role="alert" className="text-sm">
        Could not load packs.{" "}
        <Button variant="ghost" onClick={() => void packs.refetch()}>
          Retry
        </Button>
      </p>
    );
  if (!packs.data?.length || !currency) return null;
  return (
    <section className="space-y-3 rounded-xl border border-border p-5">
      <h2 className="text-lg font-semibold">{packsHeading(packs.data)}</h2>
      <p className="text-sm text-muted-foreground">
        One-time payment, not a subscription.
        {packs.data.some((p) => p.credits > 0)
          ? " Every paid action spends credits at its real cost."
          : ""}{" "}
        Packs are not refundable.
      </p>
      <div className="flex flex-wrap gap-3">
        {packs.data.map((p) => (
          <div
            key={p.id}
            className="max-w-xs space-y-2 rounded-lg border border-border p-4"
          >
            <p className="font-medium">{p.name}</p>
            <p>
              {formatPrice(priceIn(p, currency), currency)}
              {taxNote(currency)}
            </p>
            <p className="text-xs text-muted-foreground">{lifetime(p)}</p>
            <Button
              disabled={!canManageBilling || checkout.isPending || waiting}
              onClick={() => checkout.mutate(p)}
            >
              {p.sites > 0 ? "Add a website" : "Buy credits"}
            </Button>
          </div>
        ))}
      </div>
      {!canManageBilling ? (
        <p className="text-sm">Ask a workspace owner or admin to purchase.</p>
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
      {paid ? (
        <div role="status" className="space-y-2 text-sm">
          <p>
            {granted
              ? "Payment verified. Your pack is active."
              : "Payment received. Waiting for the payment provider to confirm it; this usually takes under a minute. Do not pay again."}
          </p>
          {granted ? (
            <Button variant="ghost" onClick={reset}>
              Buy another pack
            </Button>
          ) : (
            <Button
              variant="ghost"
              disabled={status.isFetching}
              onClick={() => void status.refetch()}
            >
              Check payment status
            </Button>
          )}
        </div>
      ) : null}
    </section>
  );
}
