import { z } from "zod";
import { apiRequest, shouldRetryApiError } from "@/client/lib/uplumoApi";

const currencySchema = z.enum(["INR", "USD"]);
export type Currency = z.infer<typeof currencySchema>;

const statusSchema = z.object({
  plan: z.enum(["free", "basic", "pro", "business"]),
  status: z.string(),
  // What the subscription is billed in; "" without one.
  currency: z.union([currencySchema, z.literal("")]),
  // What a new checkout from this browser is billed in, decided by the
  // server from where the request comes from.
  checkoutCurrency: currencySchema,
  // Public Paddle.js token for dollar checkouts; "" without them.
  paddleClientToken: z.string(),
  currentPeriodEnd: z.iso.datetime({ offset: true }).nullable(),
  // True once the owner cancelled: Pro runs until currentPeriodEnd, then stops.
  cancelAtPeriodEnd: z.boolean(),
  // True for Uplumo's own workspaces: every feature, nothing to pay.
  unlimited: z.boolean(),
  paymentsConfigured: z.boolean(),
  availablePlans: z.array(z.enum(["basic", "pro", "business"])),
  usage: z.object({
    sites: z.object({
      used: z.number().int().nonnegative(),
      limit: z.number().int().nonnegative(),
      exceeded: z.boolean(),
    }),
    members: z.object({
      used: z.number().int().nonnegative(),
      limit: z.number().int().nonnegative(),
      exceeded: z.boolean(),
    }),
    trackedKeywords: z.object({
      used: z.number().int().nonnegative(),
      limit: z.number().int().nonnegative(),
      exceeded: z.boolean(),
    }),
  }),
});
export type BillingStatus = z.infer<typeof statusSchema>;

// Rupees are paid through Razorpay, US dollars through Paddle.
const checkoutSchema = z.discriminatedUnion("provider", [
  z.object({
    provider: z.literal("razorpay"),
    subscriptionId: z.string().min(1),
    keyId: z.string().min(1),
  }),
  z.object({
    provider: z.literal("paddle"),
    transactionId: z.string().min(1),
    clientToken: z.string().min(1),
  }),
]);
type CheckoutSession = z.infer<typeof checkoutSchema>;

export const billingStatusQueryOptions = {
  queryKey: ["goBillingStatus"],
  queryFn: () => apiRequest("/api/v1/billing/status", statusSchema),
  retry: shouldRetryApiError,
};

/**
 * The payment window tells the browser a payment succeeded a moment before
 * the provider's webhook reaches the Go API, and only the webhook changes
 * the plan. Reads
 * the status until the paid plan shows (or the attempts run out) and returns
 * the last status read.
 */
export async function waitForPaidPlan(
  delayMs = 1500,
  attempts = 20,
): Promise<BillingStatus> {
  let status = await billingStatusQueryOptions.queryFn();
  for (let i = 1; i < attempts && status.plan === "free"; i++) {
    await new Promise((resolve) => setTimeout(resolve, delayMs));
    status = await billingStatusQueryOptions.queryFn();
  }
  return status;
}

/**
 * Starts a subscription. `currency` is the currency the customer was shown
 * the price in; the server refuses with 409 `currency_changed` when it would
 * now bill another, so nobody pays a price they did not see.
 */
export function createCheckout(
  plan: "basic" | "pro" | "business",
  currency: Currency,
): Promise<CheckoutSession> {
  return apiRequest("/api/v1/billing/checkout", checkoutSchema, "POST", {
    plan,
    currency,
  });
}

const formats: Record<Currency, Intl.NumberFormat> = {
  INR: new Intl.NumberFormat("en-IN", {
    style: "currency",
    currency: "INR",
    maximumFractionDigits: 0,
  }),
  USD: new Intl.NumberFormat("en-US", {
    style: "currency",
    currency: "USD",
    maximumFractionDigits: 0,
  }),
};

/** Formats whole rupees or dollars: ₹2,499 or $39. */
export function formatPrice(amount: number, currency: Currency): string {
  return formats[currency].format(amount);
}

/**
 * Dollar prices are before tax: Paddle adds the tax of the customer's
 * country at checkout. Rupee prices are what is paid.
 */
export function taxNote(currency: Currency): string {
  return currency === "USD" ? " + tax" : "";
}

/** A price from the catalog in currency. */
export function priceIn(
  item: { priceInr: number; priceUsd: number },
  currency: Currency,
): number {
  return currency === "USD" ? item.priceUsd : item.priceInr;
}

/** Cancels the subscription and returns the plan that results. */
export function cancelSubscription(): Promise<BillingStatus> {
  return apiRequest("/api/v1/billing/cancel", statusSchema, "POST");
}

const planSchema = z.object({
  id: z.enum(["free", "basic", "pro", "business"]),
  name: z.string().min(1),
  priceInr: z.number().int().nonnegative(),
  priceUsd: z.number().int().nonnegative(),
  summary: z.string(),
  sites: z.number().int().nonnegative(),
  members: z.number().int().nonnegative(),
  trackedKeywords: z.number().int().nonnegative(),
  monthlyCredits: z.number().int().nonnegative(),
  // The plan below this one ("" for the first) and only what this plan adds
  // to it, the same card the public pricing page shows.
  previous: z.string(),
  adds: z.array(z.object({ title: z.string().min(1), detail: z.string() })),
});
export type BillingPlan = z.infer<typeof planSchema>;

// Prices and what each plan includes come from the Go plan catalog, the same
// list the public pricing page and every plan check read. Never copy a price
// into this app.
export const billingPlansQueryOptions = {
  queryKey: ["goBillingPlans"],
  queryFn: async () =>
    (
      await apiRequest(
        "/api/v1/billing/plans",
        z.object({ plans: z.array(planSchema) }),
      )
    ).plans,
  retry: shouldRetryApiError,
  staleTime: Infinity,
};

// Subscription states (plus "none" for no subscription), in words
// an owner understands. Anything else shows as sent. The Go API grants Pro
// only while a subscription is authenticated, active or pending, so every
// other state arrives with plan "free".
const STATUS_TEXT: Record<string, { label: string; detail?: string }> = {
  none: { label: "Free" },
  created: {
    label: "Awaiting payment",
    detail: "Finish checkout to activate your selected plan.",
  },
  authenticated: {
    label: "Starting",
    detail: "Payment approved. Your plan starts within a few minutes.",
  },
  active: { label: "Active" },
  pending: {
    label: "Payment due",
    detail: "Your last payment didn't go through. It will be tried again.",
  },
  halted: {
    label: "Payment failed",
    detail:
      "Payments failed several times, so your paid plan is off. Write to us to update your payment method and turn it back on.",
  },
  paused: {
    label: "Paused",
    detail:
      "Your subscription is paused, so your paid plan is off until it resumes.",
  },
  cancelled: {
    label: "Cancelled",
    detail: "Your paid plan was cancelled. You can subscribe again any time.",
  },
  completed: { label: "Ended" },
  expired: { label: "Expired" },
};

// States of a subscription that can still charge the customer. The Go API
// refuses a second checkout for these, so the page offers no Upgrade button.
const LIVE_STATUSES = new Set([
  "authenticated",
  "active",
  "pending",
  "halted",
  "paused",
]);

export function describeStatus(status: string): {
  label: string;
  detail?: string;
  canUpgrade: boolean;
} {
  return {
    ...(STATUS_TEXT[status] ?? { label: status }),
    canUpgrade: !LIVE_STATUSES.has(status),
  };
}
