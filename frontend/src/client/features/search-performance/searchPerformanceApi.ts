import { apiRequest } from "@/client/lib/uplumoApi";
import {
  SEARCH_PERFORMANCE_BREAKDOWNS,
  searchPerformanceBreakdownInputSchema,
  searchPerformanceInputSchema,
  searchPerformanceTableExportInputSchema,
  searchPerformanceTableInputSchema,
} from "@/types/schemas/search-performance";
import { z } from "zod";

const metricsSchema = z.object({
  clicks: z.number(),
  impressions: z.number(),
  ctr: z.number(),
  position: z.number(),
});

// One page's or search's numbers in both periods.
const changeSchema = z.object({
  clicks: z.number(),
  prevClicks: z.number(),
  impressions: z.number(),
  prevImpressions: z.number(),
  position: z.number(),
  prevPosition: z.number(),
  ctr: z.number(),
  prevCtr: z.number(),
});

// A loss also says why, and how urgent it is for this site.
const lossSchema = changeSchema.extend({
  reason: z.enum(["rank_fell", "fewer_searches", "ctr_fell", "mixed"]),
  severity: z.enum(["urgent", "watch", "minor"]).default("watch"),
});

const dimensionRowSchema = z
  .object({ key: z.string() })
  .extend(metricsSchema.shape);

const dailySchema = z.object({
  date: z.string(),
  clicks: z.number(),
  impressions: z.number(),
});

const reportSchema = z.discriminatedUnion("connected", [
  z.object({ connected: z.literal(false) }),
  z.object({
    connected: z.literal(true),
    range: z.object({
      startDate: z.string(),
      endDate: z.string(),
      prevStartDate: z.string(),
      prevEndDate: z.string(),
      comparisonAvailable: z.boolean(),
    }),
    totals: metricsSchema,
    prevTotals: metricsSchema,
    daily: z.array(dailySchema),
    // The earlier window's days, in the same read as the totals.
    prevDaily: z.array(dailySchema).default([]),
    strikingDistance: z.array(
      z.object({
        query: z.string(),
        page: z.string(),
        clicks: z.number(),
        impressions: z.number(),
        position: z.number(),
      }),
    ),
    // The positions "almost on page one" means, from the server so every
    // screen agrees. Optional so an older server during a deploy still renders.
    strikingRange: z.object({ min: z.number(), max: z.number() }).optional(),
    countries: z.array(dimensionRowSchema),
    // Pages that lost the most clicks against the previous period, with why.
    pageChanges: z.array(lossSchema.extend({ page: z.string() })).default([]),
    // Named searches that lost or won the most clicks (anonymized searches
    // are not listed; the totals include them).
    queryLosses: z.array(lossSchema.extend({ query: z.string() })).default([]),
    queryGains: z.array(changeSchema.extend({ query: z.string() })).default([]),
    devices: z.array(dimensionRowSchema).default([]),
  }),
]);

const tableSchema = z.discriminatedUnion("connected", [
  z.object({ connected: z.literal(false) }),
  z.object({
    connected: z.literal(true),
    dimension: z.enum(["query", "page"]),
    page: z.number(),
    pageSize: z.number(),
    hasNextPage: z.boolean(),
    totalCount: z.number().nullable(),
    rows: z.array(dimensionRowSchema),
  }),
]);

function reportPath(projectId: string, suffix: string) {
  return `/api/v1/projects/${encodeURIComponent(projectId)}/gsc/search-performance/${suffix}`;
}

export async function getSearchPerformanceReport({
  data,
}: {
  data: z.input<typeof searchPerformanceInputSchema>;
}) {
  const parsed = searchPerformanceInputSchema.parse(data);
  const { projectId, ...input } = parsed;
  return apiRequest(
    reportPath(projectId, "report"),
    reportSchema,
    "POST",
    input,
  );
}

export async function getSearchPerformanceTable({
  data,
}: {
  data: z.input<typeof searchPerformanceTableInputSchema>;
}) {
  const parsed = searchPerformanceTableInputSchema.parse(data);
  const { projectId, ...input } = parsed;
  return apiRequest(reportPath(projectId, "table"), tableSchema, "POST", input);
}

export async function exportSearchPerformanceTable({
  data,
}: {
  data: z.input<typeof searchPerformanceTableExportInputSchema>;
}) {
  const parsed = searchPerformanceTableExportInputSchema.parse(data);
  const { projectId, ...input } = parsed;
  return apiRequest(
    reportPath(projectId, "export"),
    z.object({
      dimension: z.enum(["query", "page"]),
      rows: z.array(dimensionRowSchema),
    }),
    "POST",
    input,
  );
}

// Position is null for Discover and Google News, which have none.
const breakdownMetricsSchema = z.object({
  clicks: z.number(),
  impressions: z.number(),
  ctr: z.number(),
  position: z.number().nullable(),
});

const breakdownSchema = z.discriminatedUnion("connected", [
  z.object({ connected: z.literal(false) }),
  z.object({
    connected: z.literal(true),
    dimension: z.enum(SEARCH_PERFORMANCE_BREAKDOWNS),
    range: z.object({
      comparisonAvailable: z.boolean(),
      prevStartDate: z.string(),
      prevEndDate: z.string(),
    }),
    rows: z.array(
      breakdownMetricsSchema.extend({
        key: z.string(),
        previous: breakdownMetricsSchema.nullable(),
      }),
    ),
    totals: breakdownMetricsSchema,
  }),
]);

export async function getSearchPerformanceBreakdown({
  data,
}: {
  data: z.input<typeof searchPerformanceBreakdownInputSchema>;
}) {
  const parsed = searchPerformanceBreakdownInputSchema.parse(data);
  const { projectId, ...input } = parsed;
  return apiRequest(
    reportPath(projectId, "breakdown"),
    breakdownSchema,
    "POST",
    input,
  );
}

// Google's own words (coverage state, verdicts) are kept as strings.
const inspectionSchema = z.object({
  verdict: z.string(),
  coverageState: z.string(),
  lastCrawlTime: z.string(),
  googleCanonical: z.string(),
  userCanonical: z.string(),
  robotsTxtState: z.string(),
  indexingState: z.string(),
  pageFetchState: z.string(),
  mobileUsability: z.string(),
  richResults: z.string(),
  inspectionResultLink: z.string(),
  inspectedAt: z.string(),
});
export type PageInspection = z.infer<typeof inspectionSchema>;

const indexingSchema = z.object({
  siteUrl: z.string(),
  startDate: z.string(),
  endDate: z.string(),
  sitemapsSubmitted: z.number(),
  sitemaps: z.array(
    z.object({
      path: z.string(),
      urlCount: z.number(),
      error: z.string().optional(),
    }),
  ),
  counts: z.object({
    inSitemap: z.number(),
    seen: z.number(),
    notSeen: z.number(),
  }),
  urls: z.array(
    z.object({
      url: z.string(),
      seenInGoogle: z.boolean(),
      impressions: z.number(),
      clicks: z.number(),
      inspection: inspectionSchema.optional(),
    }),
  ),
  sitemapsTruncated: z.boolean(),
  urlsTruncated: z.boolean(),
  analyticsTruncated: z.boolean(),
  inspectionsLimit: z.number(),
  inspectionsRemaining: z.number(),
});
export type IndexingReport = z.infer<typeof indexingSchema>;
export type IndexingPage = IndexingReport["urls"][number];

/** Sitemap files read from the customer's site and compared with the pages
 *  Google showed: 1 free sitemap list, 1 free Search Analytics read. */
export async function getSearchIndexing(projectId: string) {
  return apiRequest(
    reportPath(projectId, "indexing"),
    indexingSchema,
    "POST",
    {},
  );
}

const inspectSchema = z.object({
  siteUrl: z.string(),
  results: z.array(
    z.object({
      url: z.string(),
      cached: z.boolean(),
      inspection: inspectionSchema.optional(),
      error: z.string().optional(),
    }),
  ),
  inspectionsLimit: z.number(),
  inspectionsRemaining: z.number(),
});

/** "Check with Google": one free URL Inspection call per page not checked in
 *  the last 24 hours. Only ever called from a click. */
export async function inspectSearchPages(projectId: string, urls: string[]) {
  return apiRequest(reportPath(projectId, "inspect"), inspectSchema, "POST", {
    urls,
  });
}

const sitemapsSchema = z.object({
  siteUrl: z.string(),
  truncated: z.boolean(),
  sitemaps: z.array(
    z.object({
      path: z.string(),
      lastSubmitted: z.string(),
      lastDownloaded: z.string(),
      pending: z.boolean(),
      isIndex: z.boolean(),
      errors: z.number(),
      warnings: z.number(),
      submitted: z.number(),
      contents: z.array(z.object({ type: z.string(), submitted: z.number() })),
    }),
  ),
});

export async function getSearchSitemaps(projectId: string) {
  return apiRequest(
    reportPath(projectId, "sitemaps"),
    sitemapsSchema,
    "POST",
    {},
  );
}

/** Submit or resubmit one sitemap address to Google (1 free write). There is
 *  no way to remove a sitemap from here. */
export async function submitSearchSitemap(
  projectId: string,
  sitemapUrl: string,
) {
  return apiRequest(
    reportPath(projectId, "sitemaps/submit"),
    z.object({
      siteUrl: z.string(),
      sitemapUrl: z.string(),
      submitted: z.boolean(),
    }),
    "POST",
    { sitemapUrl },
  );
}
