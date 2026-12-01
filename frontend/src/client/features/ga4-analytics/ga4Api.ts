import { z } from "zod";
import { apiRequest } from "@/client/lib/uplumoApi";

const isoDate = z.string().regex(/^\d{4}-\d{2}-\d{2}$/);
const dateRange = z.object({ startDate: isoDate, endDate: isoDate });
const rangeSchema = z.object({
  current: dateRange,
  previous: dateRange,
  timeZone: z.string(),
  currency: z.string(),
});
const metricValues = z.record(z.string(), z.number().nullable());
const rowSchema = z.record(
  z.string(),
  z.union([z.string(), z.number(), z.null()]),
);

const overviewSchema = z.object({
  range: rangeSchema,
  totals: metricValues,
  previousTotals: metricValues,
  trend: z.array(rowSchema),
  audience: z.array(rowSchema),
  channels: z.array(rowSchema),
  /** Visits per day per channel; the trend chart and spike notes use it. */
  channelTrend: z.array(rowSchema),
  landingPages: z.array(rowSchema),
  limitedData: z.boolean(),
});
export type Ga4Overview = z.infer<typeof overviewSchema>;
export type Ga4Row = z.infer<typeof rowSchema>;

const reportSchema = z.object({
  range: rangeSchema,
  dimensions: z.array(z.string()),
  metrics: z.array(z.string()),
  rows: z.array(
    z.object({
      dimensions: z.record(z.string(), z.string()),
      current: metricValues,
      previous: metricValues.nullable(),
    }),
  ),
  totalRowCount: z.number(),
  totals: metricValues,
  previousTotals: metricValues,
  offset: z.number(),
  limitedData: z.boolean(),
});
export type Ga4Report = z.infer<typeof reportSchema>;

const fieldSchema = z.object({
  apiName: z.string(),
  uiName: z.string(),
  description: z.string(),
  category: z.string(),
  type: z.string().optional(),
  custom: z.boolean(),
});
export type Ga4Field = z.infer<typeof fieldSchema>;
const metadataSchema = z.object({
  dimensions: z.array(fieldSchema),
  metrics: z.array(fieldSchema),
});

const compatibilitySchema = z.object({
  incompatibleDimensions: z.array(z.string()),
  incompatibleMetrics: z.array(z.string()),
});

/** The period and, when it is not the days just before it, the earlier
 *  window to compare with. No dates at all means the last 28 days against the
 *  28 before them, which the server resolves in the property's time zone. */
export type Ga4Dates = {
  startDate?: string;
  endDate?: string;
  compareStartDate?: string;
  compareEndDate?: string;
};

export type Ga4ReportRequest = Ga4Dates & {
  dimensions: string[];
  metrics: string[];
  orderBy?: string;
  ascending?: boolean;
  filter?: { dimension: string; match: Ga4FilterMatch; value: string };
  limit?: number;
  offset?: number;
};
export const GA4_FILTER_MATCHES = [
  "contains",
  "exact",
  "begins_with",
  "ends_with",
] as const;
export type Ga4FilterMatch = (typeof GA4_FILTER_MATCHES)[number];

function path(projectId: string, action: string) {
  return `/api/v1/projects/${encodeURIComponent(projectId)}/ga4/explorer/${action}`;
}

function getGa4Overview(projectId: string, dates: Ga4Dates) {
  return apiRequest(path(projectId, "overview"), overviewSchema, "POST", dates);
}

export function runGa4Report(projectId: string, input: Ga4ReportRequest) {
  return apiRequest(path(projectId, "report"), reportSchema, "POST", input);
}

export function getGa4Metadata(projectId: string) {
  return apiRequest(path(projectId, "metadata"), metadataSchema, "POST", {});
}

export function checkGa4Compatibility(
  projectId: string,
  input: { dimensions: string[]; metrics: string[] },
) {
  return apiRequest(
    path(projectId, "compatibility"),
    compatibilitySchema,
    "POST",
    input,
  );
}

/** Codes that mean the project has no usable Google Analytics property. */
export const GA4_DISCONNECTED_CODES = [
  "ga4_not_connected",
  "ga4_reconnect_required",
  "ga4_property_inaccessible",
];

/** Shared by the Analytics tab and the dashboard card: one read serves both. */
export function ga4OverviewQueryOptions(projectId: string, dates: Ga4Dates) {
  return {
    queryKey: ["ga4Overview", projectId, dates] as const,
    queryFn: () => getGa4Overview(projectId, dates),
    staleTime: 5 * 60_000,
    retry: false,
  };
}
