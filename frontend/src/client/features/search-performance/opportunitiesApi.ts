import { queryOptions, skipToken } from "@tanstack/react-query";
import { z } from "zod";
import { apiRequest } from "@/client/lib/uplumoApi";

const list = <T extends z.ZodType>(item: T) =>
  z
    .array(item)
    .nullable()
    .transform((value) => value ?? []);

export const OPPORTUNITY_KINDS = [
  "striking_distance",
  "ctr_gap",
  "cannibalization",
  "decay",
  "content_gap",
  "weak_page",
  "dropped_page",
  "foreign_hosts",
] as const;
export type OpportunityKind = (typeof OPPORTUNITY_KINDS)[number];

const metricsSchema = z.object({
  position: z.number(),
  targetPosition: z.number().optional(),
  clicks: z.number(),
  impressions: z.number(),
  ctr: z.number(),
  expectedCtr: z.number().optional(),
  windowDays: z.number(),
  fallbackCurve: z.boolean().optional(),
  clicksByWindow: z.array(z.number()).optional(),
  competingPages: z.array(z.string()).optional(),
  // A grouped card: how many searches it adds up, and its strongest few.
  queryCount: z.number().optional(),
  queries: z
    .array(
      z.object({
        query: z.string(),
        impressions: z.number(),
        clicks: z.number(),
        position: z.number(),
      }),
    )
    .optional(),
  // The subdomain warning: hosts that are not the website's.
  hosts: z
    .array(z.object({ host: z.string(), clicks: z.number(), page: z.string() }))
    .optional(),
});

const enrichmentSchema = z.object({
  volume: z.number().nullable(),
  difficulty: z.number().nullable(),
  intent: z.string().optional(),
  cpc: z.number().nullable(),
  labsStatus: z.string(),
  serpStatus: z.string(),
  topResults: list(
    z.object({
      position: z.number(),
      domain: z.string(),
      url: z.string(),
      title: z.string(),
    }),
  ),
  features: z.object({
    peopleAlsoAsk: z.boolean(),
    featuredSnippet: z.boolean(),
    aiOverview: z.boolean(),
  }),
  questions: list(z.string()),
  competitors: list(
    z.object({
      url: z.string(),
      title: z.string(),
      headings: list(z.string()),
    }),
  ),
  ownHeadings: z.array(z.string()).optional(),
});

export const opportunitySchema = z.object({
  id: z.string(),
  kind: z.enum(OPPORTUNITY_KINDS),
  action: z.enum(["edit_page", "new_article", "open_page", "review_addresses"]),
  query: z.string(),
  page: z.string(),
  impactClicks: z.number(),
  metrics: metricsSchema,
  enrichment: enrichmentSchema.nullable(),
  steps: list(z.string()),
  status: z.enum(["new", "done", "ignored"]),
  statusAt: z.string().nullable(),
  createdAt: z.string(),
  draftId: z.string().default(""),
});
export type Opportunity = z.infer<typeof opportunitySchema>;

const previewSchema = z.object({
  startDate: z.string(),
  endDate: z.string(),
  truncated: z.boolean(),
  items: z.array(
    z.object({
      kind: z.enum(OPPORTUNITY_KINDS),
      page: z.string(),
      query: z.string(),
      evidence: z.array(
        z.object({
          query: z.string(),
          clicks: z.number(),
          impressions: z.number(),
          position: z.number(),
        }),
      ),
      pageClicks: z.array(z.number()).optional(),
      otherPages: z.array(z.string()).optional(),
      nextStep: z.string(),
    }),
  ),
});

export type OpportunityPreviewItem = z.infer<
  typeof previewSchema
>["items"][number];
export type OpportunityFilters = Partial<
  Record<
    "includePages" | "excludePages" | "includeQueries" | "excludeQueries",
    string
  >
>;

export function opportunityPreviewOptions(
  projectId: string,
  filters: OpportunityFilters | null,
) {
  return queryOptions({
    queryKey: ["opportunity-preview", projectId, filters],
    queryFn: filters
      ? () =>
          apiRequest(path(projectId, "preview"), previewSchema, "POST", filters)
      : skipToken,
    staleTime: 5 * 60_000,
    retry: false,
    refetchOnMount: false,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });
}

const runSchema = z.object({
  id: z.string(),
  week: z.string(),
  trigger: z.string(),
  status: z.enum(["running", "completed", "skipped", "failed"]),
  free: z.boolean(),
  maxCredits: z.number(),
  creditsCharged: z.number(),
  opportunities: z.number(),
  skipReason: z.string(),
  error: z.string(),
  startedAt: z.string(),
  finishedAt: z.string().nullable(),
});
export type OpportunityRun = z.infer<typeof runSchema>;

const scheduleSchema = z.object({
  enabled: z.boolean(),
  weekday: z.number().int().min(0).max(6),
  maxCredits: z.number(),
  nextRun: z.string().optional(),
  nextRunTomorrow: z.boolean(),
  enrichment: z.boolean(),
});

const overviewSchema = z.object({
  allowed: z.boolean(),
  weeklyLimit: z.number(),
  gscConnected: z.boolean(),
  schedule: scheduleSchema,
  credits: z.number().nullable(),
  freeRunAvailable: z.boolean(),
  latestRun: runSchema.nullable(),
  opportunities: list(opportunitySchema),
  hasProofs: z.boolean(),
});
export type OpportunitiesOverview = z.infer<typeof overviewSchema>;

const proofSchema = z.object({
  id: z.string(),
  kind: z.enum(OPPORTUNITY_KINDS),
  query: z.string(),
  page: z.string(),
  doneAt: z.string(),
  before: z.object({
    position: z.number(),
    clicks: z.number(),
    impressions: z.number(),
    source: z.string(),
  }),
  after: z
    .object({
      clicks: z.number(),
      impressions: z.number(),
      position: z.number(),
    })
    .nullable(),
  improved: z.boolean(),
});

function path(projectId: string, route: string) {
  return `/api/v1/projects/${encodeURIComponent(projectId)}/opportunities/${route}`;
}

/** Everything the tab shows. A free read: it never calls a paid provider. */
export const opportunitiesQueryKey = (projectId: string) =>
  ["opportunities", projectId] as const;

/** A run takes minutes to finish; while one runs the tab asks (free) again. */
const RUNNING_POLL_MS = 15_000;

export function opportunitiesOptions(projectId: string) {
  return queryOptions({
    queryKey: opportunitiesQueryKey(projectId),
    queryFn: () =>
      apiRequest(path(projectId, "overview"), overviewSchema, "POST", {}),
    // Nothing here buys data, but a failed read is shown, not repeated.
    retry: false,
    refetchOnWindowFocus: false,
    refetchInterval: (query) =>
      query.state.data?.latestRun?.status === "running"
        ? RUNNING_POLL_MS
        : false,
  });
}

export function saveSchedule(
  projectId: string,
  input: { enabled: boolean; weekday: number },
) {
  return apiRequest(path(projectId, "schedule"), scheduleSchema, "POST", input);
}

/** The website's one free run. The only button that can start paid work, and
 *  it never retries on its own. */
export function startFreeRun(projectId: string) {
  return apiRequest(path(projectId, "run-free"), runSchema, "POST", {});
}

export function setOpportunityStatus(
  projectId: string,
  input: { id: string; status: "new" | "done" | "ignored" },
) {
  return apiRequest(
    path(projectId, "status"),
    opportunitySchema,
    "POST",
    input,
  );
}

/** Done cards at least four weeks old, with Search Console's numbers now:
 *  free reads, asked for only when the customer opens the proof. */
export function opportunityProofOptions(projectId: string, enabled: boolean) {
  return queryOptions({
    queryKey: ["opportunityProof", projectId],
    queryFn: () =>
      apiRequest(
        path(projectId, "proof"),
        z.object({ proofs: list(proofSchema) }),
        "POST",
        {},
      ),
    enabled,
    retry: false,
    refetchOnWindowFocus: false,
  });
}

/** The Content Editor draft for a "Write new article" card. The server makes
 *  it the first time and returns the same one after, so clicking again (or from
 *  two tabs) reopens it. Free: it saves a draft and calls no provider. */
export function openOpportunityDraft(projectId: string, id: string) {
  return apiRequest(
    path(projectId, "draft"),
    z.object({ draftId: z.string().min(1) }),
    "POST",
    { id },
  );
}
