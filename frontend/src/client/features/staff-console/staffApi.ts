import { queryOptions } from "@tanstack/react-query";
import { z } from "zod";
import { apiRequest } from "@/client/lib/uplumoApi";

const money = z.object({ currency: z.string(), amount: z.number() });
const count = z.object({ label: z.string(), count: z.number() });
export type Money = z.infer<typeof money>;
export type Count = z.infer<typeof count>;

const overviewSchema = z.object({
  users: z.number(),
  verifiedUsers: z.number(),
  blockedUsers: z.number(),
  newToday: z.number(),
  new7Days: z.number(),
  new30Days: z.number(),
  payingWorkspaces: z.number(),
  planCounts: z.array(count),
  mrr: z.array(money),
  collectedThisMonth: z.array(money),
  collectedLastMonth: z.array(money),
  cancelledLast30Days: z.number(),
  endingNext7Days: z.number(),
  paymentFailing: z.number(),
  signupsByDay: z.array(z.object({ day: z.string(), count: z.number() })),
  deletionReasons: z.array(count).default([]),
});

const subscriptionSchema = z.object({
  organizationId: z.string(),
  workspace: z.string(),
  ownerEmail: z.string(),
  plan: z.string(),
  currency: z.string(),
  status: z.string(),
  currentPeriodEnd: z.string().nullable(),
  cancelAtPeriodEnd: z.boolean(),
  updatedAt: z.string(),
  paidTotal: z.number(),
});
export type StaffSubscription = z.infer<typeof subscriptionSchema>;

const marketingSchema = z.object({
  foundVia: z.array(count),
  interests: z.array(count),
  workFor: z.array(count),
  // Counts of people who reached each step, in three groups.
  funnel: z.array(
    count.extend({ last30Days: z.number(), agencies: z.number() }),
  ),
});

export type FunnelStep = z.infer<typeof marketingSchema>["funnel"][number];

const financeSchema = z.object({
  revenue: z.array(
    z.object({
      month: z.string(),
      currency: z.string(),
      gross: z.number(),
      refunded: z.number(),
      payments: z.number(),
    }),
  ),
  providerCost: z.array(z.object({ month: z.string(), costUsd: z.number() })),
  costByFeature30Days: z.array(
    z.object({ feature: z.string(), costUsd: z.number() }),
  ),
  topCostWorkspaces30Days: z.array(
    z.object({
      organizationId: z.string(),
      workspace: z.string(),
      ownerEmail: z.string(),
      plan: z.string(),
      costUsd: z.number(),
    }),
  ),
});

const actionSchema = z.object({
  actorEmail: z.string(),
  action: z.string(),
  targetEmail: z.string(),
  targetId: z.string(),
  detail: z.string(),
  createdAt: z.string(),
});

// Staff numbers are read-only and free; a failed load is shown, not retried.
const staffQuery = <T>(key: string, path: string, schema: z.ZodType<T>) =>
  queryOptions({
    queryKey: ["staff", key],
    queryFn: () => apiRequest(path, schema),
    retry: false,
  });

export const overviewQueryOptions = () =>
  staffQuery("overview", "/api/v1/staff/overview", overviewSchema);
export const subscriptionsQueryOptions = () =>
  staffQuery(
    "subscriptions",
    "/api/v1/staff/subscriptions",
    z.object({ subscriptions: z.array(subscriptionSchema) }),
  );
export const marketingQueryOptions = () =>
  staffQuery("marketing", "/api/v1/staff/marketing", marketingSchema);
export const financeQueryOptions = () =>
  staffQuery("finance", "/api/v1/staff/finance", financeSchema);
const supportReplySchema = z.object({
  id: z.string(),
  staffName: z.string(),
  staffEmail: z.string(),
  body: z.string(),
  createdAt: z.string(),
  sentAt: z.string().nullable(),
  attempts: z.number(),
});

const supportReportSchema = z.object({
  id: z.string(),
  createdAt: z.string(),
  kind: z.string(),
  description: z.string(),
  pagePath: z.string(),
  appVersion: z.string(),
  requestId: z.string(),
  reporterEmail: z.string(),
  organizationId: z.string(),
  organizationName: z.string(),
  screenshotUrl: z.string(),
  notifiedAt: z.string().nullable(),
  emailAttempts: z.number(),
  status: z.enum(["open", "closed"]),
  closedAt: z.string().nullable(),
  replies: z.array(supportReplySchema),
});
export type SupportReport = z.infer<typeof supportReportSchema>;
export type SupportReply = z.infer<typeof supportReplySchema>;

/** Saves a staff reply; the server emails it from support@uplumo.com. */
export function sendSupportReply(
  ticketId: string,
  input: { body: string; idempotencyKey: string },
) {
  return apiRequest(
    `/api/v1/staff/support/${encodeURIComponent(ticketId)}/replies`,
    supportReplySchema,
    "POST",
    input,
  );
}

export function setSupportStatus(ticketId: string, status: "open" | "closed") {
  return apiRequest(
    `/api/v1/staff/support/${encodeURIComponent(ticketId)}/status`,
    z.object({ status: z.string() }),
    "POST",
    { status },
  );
}

export const supportReportsQueryOptions = () =>
  staffQuery(
    "support",
    "/api/v1/staff/support",
    z.object({ reports: z.array(supportReportSchema) }),
  );

export const actionsQueryOptions = () =>
  staffQuery(
    "actions",
    "/api/v1/staff/actions",
    z.object({ actions: z.array(actionSchema) }),
  );

const failedPaymentSchema = z.object({
  id: z.string(),
  email: z.string(),
  method: z.string(),
  amount: z.number(),
  currency: z.string(),
  reason: z.string(),
  code: z.string(),
  at: z.string(),
  paidLater: z.boolean(),
});

/** Read live from Razorpay when the page opens; Razorpay API reads are free. */
export const failedPaymentsQueryOptions = () =>
  staffQuery(
    "failed-payments",
    "/api/v1/staff/payments/failed",
    z.object({
      since: z.string(),
      payments: z.array(failedPaymentSchema),
      truncated: z.boolean(),
    }),
  );

export type UserAction = "block" | "unblock" | "delete";

export function runUserAction(
  action: UserAction,
  input: { userId: string; reason?: string; confirmEmail?: string },
) {
  return apiRequest(
    `/api/v1/staff/users/${action}`,
    z.object({ ok: z.boolean() }),
    "POST",
    input,
  );
}

export function syncPayments() {
  return apiRequest(
    "/api/v1/staff/payments/sync",
    z.object({
      subscriptions: z.number(),
      added: z.number(),
      failed: z.number(),
      refundsUpdated: z.number(),
    }),
    "POST",
    {},
  );
}

/** Formats subunits (paise or cents), keeping cents or paise when there are any: ₹2,499, $39.49. */
export function formatMoney(amount: number, currency: string) {
  return new Intl.NumberFormat(currency === "INR" ? "en-IN" : "en-US", {
    style: "currency",
    currency,
    minimumFractionDigits: amount % 100 === 0 ? 0 : 2,
  }).format(amount / 100);
}

export function formatUSD(value: number) {
  return new Intl.NumberFormat("en-US", {
    style: "currency",
    currency: "USD",
    maximumFractionDigits: 2,
  }).format(value);
}

// The viewer's own locale: staff work from anywhere.
export const dateFormat = new Intl.DateTimeFormat(undefined, {
  dateStyle: "medium",
});

export const dateTimeFormat = new Intl.DateTimeFormat(undefined, {
  dateStyle: "medium",
  timeStyle: "short",
});

const jobApplicationSchema = z.object({
  id: z.string(),
  createdAt: z.string(),
  role: z.string(),
  roleTitle: z.string(),
  name: z.string(),
  email: z.string(),
  phone: z.string(),
  city: z.string(),
  experience: z.number(),
  links: z.string(),
  note: z.string(),
  cvBytes: z.number(),
  status: z.string(),
  statusChangedAt: z.string().nullable(),
  statusChangedBy: z.string(),
});
export type JobApplication = z.infer<typeof jobApplicationSchema>;

/** Applications sent from the careers page, newest first. */
export const jobApplicationsQueryOptions = () =>
  staffQuery(
    "careers",
    "/api/v1/staff/careers",
    z.object({
      applications: z.array(jobApplicationSchema),
      statuses: z.array(z.string()),
    }),
  );

/** The candidate's PDF CV; the server sends it as a download. */
export const jobApplicationCVUrl = (id: string) =>
  `/api/v1/staff/careers/${encodeURIComponent(id)}/cv`;

export function setJobApplicationStatus(id: string, status: string) {
  return apiRequest(
    `/api/v1/staff/careers/${encodeURIComponent(id)}/status`,
    z.unknown(),
    "POST",
    { status },
  );
}

export function deleteJobApplication(id: string) {
  return apiRequest(
    `/api/v1/staff/careers/${encodeURIComponent(id)}`,
    z.unknown(),
    "DELETE",
  );
}

const payoutSchema = z.object({
  id: z.string(),
  currency: z.enum(["INR", "USD"]),
  amount: z.number(),
  status: z.enum(["requested", "paid", "rejected"]),
  createdAt: z.string(),
  decidedAt: z.string().optional(),
  note: z.string().optional(),
  organizationId: z.string(),
  workspace: z.string(),
  ownerEmail: z.string(),
  payoutDetails: z.string(),
  /** What the wallet no longer covers, after a refund since the request. */
  shortBy: z.number(),
});
export type StaffPayout = z.infer<typeof payoutSchema>;

export const payoutsQueryOptions = () =>
  staffQuery(
    "referral-payouts",
    "/api/v1/staff/referrals/withdrawals",
    z.object({
      withdrawals: z
        .array(payoutSchema)
        .nullable()
        .transform((v) => v ?? []),
    }),
  );

/** Marks a referral withdrawal paid (money sent by hand) or rejected (back to the wallet). */
export function decidePayout(
  id: string,
  status: "paid" | "rejected",
  note: string,
) {
  return apiRequest(
    `/api/v1/staff/referrals/withdrawals/${encodeURIComponent(id)}`,
    z.object({ status: z.string() }),
    "POST",
    { status, note },
  );
}
