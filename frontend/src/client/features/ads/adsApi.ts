import { z } from "zod";

const adsOrigin = "https://ads.uplumo.com";
export const mainOrigin = "https://uplumo.com";
export const onAdsHost = () =>
  typeof window !== "undefined" && window.location.origin === adsOrigin;

const action = z.object({ ok: z.literal(true) });
const target = z.object({ id: z.string(), name: z.string() });
export const targets = z.object({
  locations: z.array(target),
  languages: z.array(target),
});
const account = z.object({
  id: z.string(),
  descriptiveName: z.string().optional(),
  currencyCode: z.string(),
  timeZone: z.string(),
  testAccount: z.boolean(),
  provider: z.string().optional(),
});
/** An account the grant can open; Google may refuse its details. */
const accountChoice = z.object({
  id: z.string(),
  descriptiveName: z.string().optional(),
  currencyCode: z.string().optional(),
  timeZone: z.string().optional(),
  testAccount: z.boolean().optional(),
  manager: z.boolean().optional(),
});
export type AccountChoice = z.infer<typeof accountChoice>;
export const accountList = z.object({ accounts: z.array(accountChoice) });
export const goalList = z.object({
  goals: z.array(
    z.object({
      resourceName: z.string(),
      name: z.string(),
      category: z.string(),
    }),
  ),
});
/** Who sees the ads; every list empty means everyone. */
const demographics = z.object({
  ageRanges: z.array(z.string()).optional(),
  genders: z.array(z.string()).optional(),
  incomes: z.array(z.string()).optional(),
  parental: z.array(z.string()).optional(),
});
export type Demographics = z.infer<typeof demographics>;

const keywordInsight = z.object({
  keyword: z.string(),
  sources: z.array(z.string()),
  position: z.number().nullable(),
  positionSource: z.string().optional(),
  clicks: z.number().optional(),
  impressions: z.number().optional(),
  flag: z.enum(["", "already_free", "ads_can_fill"]),
  estimatedSavingsUsd: z.number().optional(),
});
export type KeywordInsight = z.infer<typeof keywordInsight>;
export const keywordInsights = z.object({
  searchConsole: z.boolean(),
  checked: z
    .array(keywordInsight)
    .nullable()
    .transform((rows) => rows ?? []),
  suggestions: z
    .array(keywordInsight)
    .nullable()
    .transform((rows) => rows ?? []),
});

export const landingCheck = z.object({
  found: z.boolean(),
  auditedAt: z.string().optional(),
  statusCode: z.number().optional(),
  broken: z.boolean(),
  mobileScore: z.number().optional(),
  missingTitle: z.boolean(),
  missingDescription: z.boolean(),
  issues: z
    .array(z.object({ type: z.string(), severity: z.string() }))
    .nullable()
    .transform((rows) => rows ?? []),
});

const audienceChoice = z.object({
  value: z.string(),
  label: z.string(),
  users: z.number(),
  keyEvents: z.number(),
  suggested: z.boolean(),
});
export type AudienceChoice = z.infer<typeof audienceChoice>;
const list = <T extends z.ZodType>(item: T) =>
  z
    .array(item)
    .nullable()
    .transform((rows) => rows ?? []);
export const audienceSuggestions = z.object({
  analytics: z.boolean(),
  countries: list(z.object({ code: z.string(), share: z.number() })),
  ages: list(audienceChoice),
  genders: list(audienceChoice),
});

const draft = z.object({
  name: z.string(),
  landingPage: z.string(),
  locationId: z.string(),
  languageId: z.string(),
  conversionAction: z.string(),
  keywords: z.array(z.string()),
  headlines: z.array(z.string()),
  descriptions: z.array(z.string()),
  politicalDeclaration: z.boolean(),
  budgetMicros: z.number(),
  maxCpcMicros: z.number(),
  start: z.string(),
  end: z.string(),
  demographics: demographics.optional(),
});
const campaign = z.object({
  id: z.string(),
  provider: z.string().optional(),
  providerId: z.string().optional(),
  state: z.enum([
    "draft",
    "rejected",
    "paused",
    "enabled",
    "uncertain",
    "updating",
    "submitting",
  ]),
  draft,
});
export type Campaign = z.infer<typeof campaign>;
export type Account = z.infer<typeof account>;

const tier = z.object({
  id: z.string(),
  name: z.string(),
  priceInr: z.number(),
  priceUsd: z.number(),
  adsDays: z.number(),
  adSpendInr: z.number(),
  adSpendUsd: z.number(),
  adAccounts: z.number(),
});
export type AdsTier = z.infer<typeof tier>;

/** The Uplumo Ads add-on as the dashboard shows it. */
const addon = z.object({
  active: z.boolean(),
  unlimited: z.boolean(),
  packId: z.string().optional(),
  name: z.string().optional(),
  periodStart: z.string().nullable(),
  activeUntil: z.string().nullable(),
  tiers: z
    .array(tier)
    .nullable()
    .transform((rows) => rows ?? []),
  canBuy: z.boolean(),
  currency: z.enum(["INR", "USD"]),
  spend: z
    .object({ usedMicros: z.number(), limitMicros: z.number() })
    .nullable(),
  accountsUsed: z.number(),
  accountsLimit: z.number(),
  opsLeftToday: z.number(),
  opsLimitPerDay: z.number(),
});
export type Addon = z.infer<typeof addon>;

export const dashboard = z.object({
  configured: z.boolean(),
  canManage: z.boolean(),
  canConnect: z.boolean(),
  next: z.string().optional(),
  projectName: z.string().optional(),
  account: account.nullable(),
  addon: addon.optional(),
  campaigns: z
    .array(campaign)
    .nullable()
    .transform((rows) => rows ?? []),
  grants: z
    .array(z.string())
    .nullable()
    .transform((rows) => rows ?? []),
});
export const summary = z.object({
  primaryStatus: z.string(),
  spendMicros: z.number(),
  netRevenueMicros: z.number(),
  profitMicros: z.number().nullable(),
  roas: z.number().nullable(),
  sales: z.number(),
  qualified: z.number(),
  lost: z.number(),
  clicks: z.number(),
  impressions: z.number(),
  conversions: z.number(),
  asOf: z.string(),
  // Leads on the landing page; Uplumo cannot tell which ad brought them.
  pageLeads: z
    .object({
      path: z.string(),
      leads: z.number(),
      visitors: z.number(),
      days: z.number(),
    })
    .nullable()
    .optional(),
});
export class AdsError extends Error {
  constructor(
    public status: number,
    message: string,
    public code = "",
  ) {
    super(message);
  }
}
export async function adsRequest<T>(
  projectId: string,
  path: string,
  schema: z.ZodType<T>,
  body?: object,
): Promise<T> {
  const origin = onAdsHost() ? mainOrigin : "";
  const response = await fetch(
    origin +
      "/api/v1/projects/" +
      encodeURIComponent(projectId) +
      "/ads" +
      path,
    {
      credentials: "include",
      ...(body && {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
      }),
    },
  );
  const data: unknown = await response.json();
  if (!response.ok) {
    const error = z
      .object({ error: z.object({ code: z.string(), message: z.string() }) })
      .safeParse(data);
    throw new AdsError(
      response.status,
      error.success
        ? error.data.error.message
        : "Could not complete the Google Ads request.",
      error.success ? error.data.error.code : "",
    );
  }
  return schema.parse(data);
}
export const adsAction = (projectId: string, path: string, body: object = {}) =>
  adsRequest(projectId, path, action, body);
export function amountMicros(value: FormDataEntryValue | null): number {
  if (typeof value !== "string" || !/^\d+(\.\d{1,6})?$/.test(value)) {
    throw new Error("Enter a valid currency amount.");
  }
  const [whole, fraction = ""] = value.split(".");
  const micros = Number(whole) * 1_000_000 + Number(fraction.padEnd(6, "0"));
  if (!Number.isSafeInteger(micros))
    throw new Error("Amount exceeds the supported range.");
  return micros;
}
export function money(micros: number, currency: string): string {
  return new Intl.NumberFormat(undefined, {
    style: "currency",
    currency,
  }).format(micros / 1_000_000);
}
