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
    daily: z.array(
      z.object({
        date: z.string(),
        clicks: z.number(),
        impressions: z.number(),
      }),
    ),
    strikingDistance: z.array(
      z.object({
        query: z.string(),
        page: z.string(),
        clicks: z.number(),
        impressions: z.number(),
        position: z.number(),
      }),
    ),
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
    range: z.object({ comparisonAvailable: z.boolean() }),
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
