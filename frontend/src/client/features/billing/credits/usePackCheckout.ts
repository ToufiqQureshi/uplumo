import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";
import { ApiError, apiRequest } from "@/client/lib/uplumoApi";
import { billingStatusQueryOptions } from "../plan/planApi";
import { openPaddleCheckout } from "../plan/paddle";
import { openTopUpCheckout } from "../plan/razorpay";

// A pack in rupees is a Razorpay order, in US dollars a Paddle transaction.
const checkoutSchema = z.discriminatedUnion("provider", [
  z.object({
    provider: z.literal("razorpay"),
    id: z.string(),
    orderId: z.string(),
    keyId: z.string(),
    amount: z.number(),
    currency: z.string(),
  }),
  z.object({
    provider: z.literal("paddle"),
    id: z.string(),
    transactionId: z.string(),
    clientToken: z.string(),
  }),
]);

/**
 * Buys one pack: opens the provider's payment window, then waits for the
 * signed webhook to grant it. A payment the customer completed is only
 * waited on, never offered again, so one purchase cannot be paid twice.
 * `granted` lists the query keys to refresh once the pack is granted; pass
 * a module-level constant so it does not change between renders.
 */
export function usePackCheckout({
  enabled,
  granted: refresh,
}: {
  enabled: boolean;
  granted: readonly (readonly unknown[])[];
}) {
  const queryClient = useQueryClient();
  // The purchase whose payment window reported it completed, waiting for
  // the signed webhook to grant it.
  const [paid, setPaid] = useState<string | null>(null);
  // Packs are charged in the currency a checkout from here is billed in.
  const billing = useQuery({ ...billingStatusQueryOptions, enabled });
  const currency = billing.data?.checkoutCurrency;
  const checkout = useMutation({
    mutationFn: async (pack: { id: string; name: string }) => {
      const order = await apiRequest(
        "/api/v1/billing/topups/checkout",
        checkoutSchema,
        "POST",
        { packId: pack.id, currency },
      );
      // A closed window leaves the order unpaid; the next click reuses it.
      const outcome =
        order.provider === "paddle"
          ? await openPaddleCheckout(order)
          : await openTopUpCheckout(order, pack.name);
      if (outcome.status === "paid") setPaid(order.id);
      return { ...outcome, packId: pack.id, packName: pack.name };
    },
    retry: false,
    onError: (error) => {
      // The location changed since the price was shown: show the new one.
      if (error instanceof ApiError && error.code === "currency_changed") {
        void queryClient.invalidateQueries({
          queryKey: billingStatusQueryOptions.queryKey,
        });
      }
    },
  });
  const status = useQuery({
    queryKey: ["billing", "topup", paid],
    queryFn: () =>
      apiRequest(
        `/api/v1/billing/topups/${encodeURIComponent(paid!)}`,
        z.object({ status: z.string() }),
      ),
    enabled: Boolean(paid),
    refetchInterval: (q) =>
      q.state.data?.status === "paid" || q.state.dataUpdateCount >= 40
        ? false
        : 3000,
  });
  const isGranted = status.data?.status === "paid";
  useEffect(() => {
    if (!isGranted) return;
    for (const queryKey of refresh) {
      void queryClient.invalidateQueries({ queryKey });
    }
  }, [isGranted, queryClient, refresh]);
  return {
    currency,
    checkout,
    paid,
    granted: isGranted,
    waiting: Boolean(paid) && !isGranted,
    status,
    reset: () => setPaid(null),
    failed: checkout.data?.status === "failed" ? checkout.data : null,
  };
}
