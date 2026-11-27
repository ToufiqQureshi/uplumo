import { z } from "zod";
import { apiRequest } from "@/client/lib/uplumoApi";

const prompt = z.object({
  text: z.string(),
  topic: z.string(),
  paused: z.boolean(),
});
const brand = z.object({ name: z.string(), domain: z.string() });
export const trackingConfigSchema = z.object({
  brand: z.string(),
  domain: z.string(),
  competitors: z.array(brand),
  prompts: z.array(prompt),
  engines: z.array(z.string()),
  locationCode: z.number(),
  languageCode: z.string(),
  interval: z.enum(["daily", "weekly", "monthly"]),
  enabled: z.boolean(),
  maxCreditsPerRun: z.number().int().nonnegative(),
});
export type TrackingConfig = z.infer<typeof trackingConfigSchema>;
const run = z.object({
  id: z.string(),
  configuration: trackingConfigSchema,
  scopeKey: z.string(),
  trigger: z.string(),
  status: z.string(),
  errorCode: z.string(),
  createdAt: z.string(),
  finishedAt: z.string().nullable(),
  completed: z.number(),
  failed: z.number(),
  answered: z.number(),
  mentioned: z.number(),
  cited: z.number(),
  // Credits returned for answers charged but not delivered.
  refundedCredits: z.number().int().nonnegative().default(0),
});
const visibilitySourceSchema = z.object({
  name: z.string(),
  firstSeen: z.string(),
  lastSeen: z.string(),
  averageRank: z.number().positive(),
  latestCount: z.number().int().nonnegative(),
  momentum: z.enum(["up", "down", "flat", "unavailable"]),
});
export const visibilityMetricsSchema = z.object({
  runs: z.number().int().nonnegative(),
  historyLimited: z.boolean(),
  sourcesLimited: z.boolean(),
  domains: z.array(visibilitySourceSchema),
  pages: z.array(visibilitySourceSchema),
  prompts: z.array(
    z.object({
      prompt: z.string(),
      engine: z.string(),
      answers: z.number().int().nonnegative(),
      citedAnswers: z.number().int().nonnegative(),
      averageRank: z.number().positive().nullable(),
      latestRank: z.number().int().positive().nullable(),
      inlineAnswers: z.number().int().nonnegative().default(0),
      averageAnswerRank: z.number().positive().nullable().default(null),
      latestAnswerRank: z.number().int().positive().nullable().default(null),
    }),
  ),
});
export type VisibilityMetrics = z.infer<typeof visibilityMetricsSchema>;
const trackingStateSchema = z.object({
  configuration: trackingConfigSchema.nullable(),
  nextCheckAt: z.string().nullable(),
  runs: z.array(run),
  providerConfigured: z.boolean(),
  visibility: visibilityMetricsSchema.nullable().default(null),
  maxPrompts: z.number().int().positive(),
});
export const trackingEstimateSchema = z.object({
  answers: z.number(),
  credits: z.number(),
  monthlyCredits: z.number(),
  ceiling: z.boolean(),
});
const link = z.url().regex(/^https?:\/\//);
const foundPage = z.object({
  url: link,
  domain: z.string(),
  title: z.string(),
  rank: z.number().int().optional(),
});
const answerDetailsSchema = z.object({
  // The web searches the AI ran to write the answer.
  searchQueries: z.array(z.string()).default([]),
  // Pages the AI found while searching, cited or not.
  searchResults: z.array(foundPage).default([]),
  ads: z
    .array(
      z.object({
        title: z.string(),
        url: link,
        domain: z.string(),
        advertiser: z.string(),
      }),
    )
    .default([]),
  businesses: z
    .array(
      z.object({
        name: z.string(),
        url: z.string(),
        domain: z.string(),
        rating: z.number().nullable(),
        reviews: z.number().int().nullable(),
      }),
    )
    .default([]),
  products: z
    .array(
      z.object({
        title: z.string(),
        price: z.number().nullable(),
        currency: z.string(),
        url: z.string(),
        domain: z.string(),
        merchant: z.string(),
      }),
    )
    .default([]),
  // Google's organic results next to an AI Overview, with their rank.
  googleResults: z.array(foundPage).default([]),
});
export type AnswerDetails = z.infer<typeof answerDetailsSchema>;
const trackingAnswersSchema = z.array(
  z.object({
    id: z.string(),
    prompt: z.string(),
    topic: z.string(),
    engine: z.string(),
    status: z.string(),
    answer: z.string(),
    errorCode: z.string(),
    collectedAt: z.string().nullable(),
    citations: z.array(
      z.object({
        url: z.url().regex(/^https?:\/\//),
        domain: z.string().nullable(),
        title: z.string().nullable(),
        matchedBrand: z.boolean(),
        source: z.string().nullable().optional(),
        publishedAt: z.string().nullable().optional(),
        text: z.string().nullable().optional(),
      }),
    ),
    brands: z.array(
      brand.extend({ mentioned: z.boolean(), cited: z.boolean() }),
    ),
    // Businesses the AI named, in its order. Missing for answers saved
    // before they were kept.
    recommended: z
      .array(
        z.object({
          name: z.string(),
          category: z.string().optional(),
          position: z.number().int(),
          // The business's own site, when the answer linked it.
          url: z
            .url()
            .regex(/^https?:\/\//)
            .optional(),
        }),
      )
      .default([]),
    // Everything else the paid answer carried. Empty for answers saved
    // before it was kept.
    details: answerDetailsSchema.default({
      searchQueries: [],
      searchResults: [],
      ads: [],
      businesses: [],
      products: [],
      googleResults: [],
    }),
    // How the answer speaks about the brand; "" until classified (paid,
    // on request, from the sentiment section of the Answers tab).
    sentiment: z
      .enum(["", "positive", "neutral", "negative", "not_mentioned"])
      .default(""),
    sentimentQuote: z.string().default(""),
    sentimentReason: z.string().default(""),
  }),
);
export type TrackingAnswer = z.infer<typeof trackingAnswersSchema>[number];
export type TrackingEstimate = z.infer<typeof trackingEstimateSchema>;
export const trackingKey = (projectId: string) =>
  ["ai-tracking", projectId] as const;
const path = (id: string) =>
  `/api/v1/projects/${encodeURIComponent(id)}/ai-search/tracking`;
export const trackingApi = {
  state: (id: string) => apiRequest(path(id), trackingStateSchema),
  save: (id: string, config: TrackingConfig) =>
    apiRequest(`${path(id)}/save`, trackingStateSchema, "POST", config),
  estimate: (id: string, config: TrackingConfig) =>
    apiRequest(`${path(id)}/estimate`, trackingEstimateSchema, "POST", config),
  run: (id: string, maxCredits: number) =>
    apiRequest(`${path(id)}/run`, z.object({ runId: z.string() }), "POST", {
      maxCredits,
    }),
  answers: (id: string, runId: string) =>
    apiRequest(
      `${path(id)}/runs/${encodeURIComponent(runId)}`,
      trackingAnswersSchema,
    ),
};

/** Only substantive, successfully collected answers enter mention/citation rates. */
export function summarizeTracking(answers: TrackingAnswer[]) {
  const summaries = new Map<
    string,
    {
      name: string;
      domain: string;
      answers: number;
      mentions: number;
      citations: number;
    }
  >();
  for (const a of answers) {
    if (a.status !== "completed" || !a.answer.trim()) continue;
    for (const b of a.brands) {
      const row = summaries.get(b.domain) ?? {
        name: b.name,
        domain: b.domain,
        answers: 0,
        mentions: 0,
        citations: 0,
      };
      row.answers++;
      row.mentions += Number(b.mentioned);
      row.citations += Number(b.cited);
      summaries.set(b.domain, row);
    }
  }
  return [...summaries.values()];
}
