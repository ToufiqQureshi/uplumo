import { queryOptions } from "@tanstack/react-query";
import { z } from "zod";
import { apiRequest } from "@/client/lib/uplumoApi";

const currency = z.enum(["INR", "USD"]);

const walletSchema = z.object({
  currency,
  pending: z.number(),
  nextAvailableAt: z.string().optional(),
  available: z.number(),
  requested: z.number(),
  withdrawn: z.number(),
  minWithdrawal: z.number(),
  canWithdraw: z.boolean(),
});
export type Wallet = z.infer<typeof walletSchema>;

const commissionSchema = z.object({
  paidAt: z.string(),
  item: z.string(),
  itemName: z.string(),
  currency,
  amount: z.number(),
  rateBps: z.number(),
  availableAt: z.string(),
  status: z.enum(["pending", "available", "refunded"]),
});
export type Commission = z.infer<typeof commissionSchema>;

const withdrawalSchema = z.object({
  id: z.string(),
  currency,
  amount: z.number(),
  status: z.enum(["requested", "paid", "rejected"]),
  createdAt: z.string(),
  decidedAt: z.string().optional(),
  note: z.string().optional(),
});
export type Withdrawal = z.infer<typeof withdrawalSchema>;

const overviewSchema = z.object({
  code: z.string(),
  referred: z.number(),
  paying: z.number(),
  wallets: z.array(walletSchema),
  commissions: z
    .array(commissionSchema)
    .nullable()
    .transform((v) => v ?? []),
  withdrawals: z
    .array(withdrawalSchema)
    .nullable()
    .transform((v) => v ?? []),
  rates: z.array(
    z.object({ item: z.string(), itemName: z.string(), rateBps: z.number() }),
  ),
  months: z.number(),
  holdBusinessDays: z.number(),
});
export type ReferralOverview = z.infer<typeof overviewSchema>;

export function referralOverviewQueryOptions() {
  return queryOptions({
    queryKey: ["referrals", "overview"],
    queryFn: () => apiRequest("/api/v1/referrals", overviewSchema),
  });
}

export function requestWithdrawal(input: {
  currency: z.infer<typeof currency>;
  payoutDetails: string;
}) {
  return apiRequest(
    "/api/v1/referrals/withdrawals",
    withdrawalSchema,
    "POST",
    input,
  );
}

/** The cookie a referral link (?ref=CODE) leaves until a workspace claims it. */
const REFERRAL_COOKIE = "uplumo_ref";

export function hasReferralCookie(cookie = document.cookie) {
  return cookie
    .split(";")
    .some((part) => part.trim().startsWith(`${REFERRAL_COOKIE}=`));
}

/** Links the signed-in workspace to the code in the cookie; the server then clears it. */
export function referralClaimQueryOptions() {
  return queryOptions({
    queryKey: ["referrals", "claim"],
    queryFn: () =>
      apiRequest(
        "/api/v1/referrals/claim",
        z.object({ result: z.enum(["claimed", "ignored"]) }),
        "POST",
        {},
      ),
    staleTime: Infinity,
    gcTime: Infinity,
    retry: false,
  });
}

export function referralLink(code: string, origin = window.location.origin) {
  return `${origin}/?ref=${encodeURIComponent(code)}`;
}

export function formatRate(rateBps: number) {
  return `${rateBps / 100}%`;
}
