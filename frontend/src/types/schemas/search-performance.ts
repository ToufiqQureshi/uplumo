import { z } from "zod";
import {
  optionalSearchPositiveIntParam,
  searchTextParam,
} from "@/types/schemas/domain";

/** Date ranges offered by the Search Growth page. A deliberate subset of
 *  the GSC agent ranges (GSC_DATE_RANGES in searchAnalytics.ts); assignability
 *  to GscDateRange is compiler-checked at the resolveDateRange call site. */
export const SEARCH_PERFORMANCE_RANGES = [
  "last_7_days",
  "last_28_days",
  "last_3_months",
  "last_6_months",
  "last_12_months",
  "last_16_months",
] as const;

/** Which earlier window the totals are compared with. "previous" is the
 *  same number of days just before and is what the server does when no
 *  comparison dates are sent. */
const SEARCH_PERFORMANCE_COMPARES = ["previous", "year", "custom"] as const;

export const GSC_SEARCH_TYPES = [
  "web",
  "image",
  "video",
  "news",
  "discover",
  "googleNews",
  "webMultimodal",
] as const;

/** Google's own brand classification of a search. */
export const GSC_BRANDS = ["BRANDED", "NON_BRANDED"] as const;
export type GscBrand = (typeof GSC_BRANDS)[number];

/** Device values exactly as the GSC `device` dimension returns/accepts them. */
export const GSC_DEVICES = ["DESKTOP", "MOBILE", "TABLET"] as const;

export type SearchPerformanceDevice = (typeof GSC_DEVICES)[number];
export type GscSearchType = (typeof GSC_SEARCH_TYPES)[number];

/** How a page or search text filter matches. The two regular-expression
 *  operators are Google's own (RE2). */
export const TEXT_MATCH_OPERATORS = [
  "contains",
  "equals",
  "notContains",
  "includingRegex",
  "excludingRegex",
] as const;
export type TextMatchOperator = (typeof TEXT_MATCH_OPERATORS)[number];

// Shared report/table filters. Spread into each request schema so the overview
// and the paginated table calls always accept the exact same filter surface.
const searchPerformanceFilterShape = {
  pageFilter: z
    .object({
      operator: z.enum(TEXT_MATCH_OPERATORS),
      expression: z.string().trim().min(1).max(4096),
    })
    .optional(),
  queryFilter: z
    .object({
      operator: z.enum(TEXT_MATCH_OPERATORS),
      expression: z.string().trim().min(1).max(4096),
    })
    .optional(),
  projectId: z.string().min(1),
  dateRange: z.enum(SEARCH_PERFORMANCE_RANGES).default("last_28_days"),
  searchType: z.enum(GSC_SEARCH_TYPES).default("web"),
  startDate: z
    .string()
    .regex(/^\d{4}-\d{2}-\d{2}$/)
    .optional(),
  endDate: z
    .string()
    .regex(/^\d{4}-\d{2}-\d{2}$/)
    .optional(),
  // The earlier window, when it is not the days just before the period.
  compareStartDate: z
    .string()
    .regex(/^\d{4}-\d{2}-\d{2}$/)
    .optional(),
  compareEndDate: z
    .string()
    .regex(/^\d{4}-\d{2}-\d{2}$/)
    .optional(),
  device: z.enum(GSC_DEVICES).optional(),
  // Google refuses it together with a keyword filter.
  brand: z.enum(GSC_BRANDS).optional(),
  // ISO-3166-1 alpha-3, the code GSC returns in `country` dimension keys.
  country: z
    .string()
    .length(3)
    .transform((value) => value.toLowerCase())
    .optional(),
};

export const searchPerformanceInputSchema = z.object(
  searchPerformanceFilterShape,
);

/** The dimensions that get their own paginated table (query + page). Striking
 *  distance is computed from the overview call and never paginates. */
export const SEARCH_PERFORMANCE_TABLE_DIMENSIONS = ["query", "page"] as const;
export type SearchPerformanceTableDimension =
  (typeof SEARCH_PERFORMANCE_TABLE_DIMENSIONS)[number];

export const SEARCH_PERFORMANCE_PAGE_SIZES = [25, 50, 100] as const;
export const SEARCH_PERFORMANCE_DEFAULT_PAGE_SIZE = 25;

export const searchPerformanceTableInputSchema = z.object({
  ...searchPerformanceFilterShape,
  dimension: z.enum(SEARCH_PERFORMANCE_TABLE_DIMENSIONS),
  page: z.number().int().positive().default(1),
  pageSize: z
    .number()
    .int()
    .refine((value) =>
      (SEARCH_PERFORMANCE_PAGE_SIZES as readonly number[]).includes(value),
    )
    .default(SEARCH_PERFORMANCE_DEFAULT_PAGE_SIZE),
});

/** Export pulls the full dataset (capped) rather than a single page. */
export const searchPerformanceTableExportInputSchema = z.object({
  ...searchPerformanceFilterShape,
  dimension: z.enum(SEARCH_PERFORMANCE_TABLE_DIMENSIONS),
});

/** The two splits Google gives besides queries and pages. */
export const SEARCH_PERFORMANCE_BREAKDOWNS = [
  "brandedClassification",
  "searchAppearance",
] as const;
export type SearchPerformanceBreakdown =
  (typeof SEARCH_PERFORMANCE_BREAKDOWNS)[number];

export const searchPerformanceBreakdownInputSchema = z.object({
  ...searchPerformanceFilterShape,
  dimension: z.enum(SEARCH_PERFORMANCE_BREAKDOWNS),
});

export const SEARCH_PERFORMANCE_TABS = [
  "queries",
  "pages",
  "opportunities",
  "countries",
  "devices",
  "brand",
  "appearance",
  "indexing",
  "sitemaps",
  "indexnow",
] as const;

const textMatchParam = z.enum(TEXT_MATCH_OPERATORS).optional().catch(undefined);

/** Which source the Google Search page shows. */
const SEARCH_PAGE_VIEWS = ["gsc", "ga4"] as const;

/** A day that exists on the calendar: 2026-02-30 and 2026-13-01 do not. A
 *  URL can say anything, and date arithmetic on one would throw. */
function isRealDay(value: string): boolean {
  const day = new Date(`${value}T00:00:00Z`);
  return !Number.isNaN(day.getTime()) && day.toISOString().startsWith(value);
}

const isoDateParam = z
  .string()
  .regex(/^\d{4}-\d{2}-\d{2}$/)
  .refine(isRealDay)
  .optional()
  .catch(undefined);

/** /p/$projectId/search-performance query params. */
export const searchPerformanceSearchSchema = z.object({
  view: z.enum(SEARCH_PAGE_VIEWS).optional().catch(undefined),
  // The Analytics view keeps its own dates: GA4 has yesterday's data,
  // Search Console lags about three days.
  gaStart: isoDateParam,
  gaEnd: isoDateParam,
  tab: z.enum(SEARCH_PERFORMANCE_TABS).optional().catch(undefined),
  range: z.enum(SEARCH_PERFORMANCE_RANGES).optional().catch(undefined),
  searchType: z.enum(GSC_SEARCH_TYPES).optional().catch(undefined),
  startDate: isoDateParam,
  endDate: isoDateParam,
  compare: z.enum(SEARCH_PERFORMANCE_COMPARES).optional().catch(undefined),
  compareStart: isoDateParam,
  compareEnd: isoDateParam,
  // Its comparison window; none means the days just before the period.
  gaCompareStart: isoDateParam,
  gaCompareEnd: isoDateParam,
  device: z.enum(GSC_DEVICES).optional().catch(undefined),
  brand: z.enum(GSC_BRANDS).optional().catch(undefined),
  country: z.string().length(3).optional().catch(undefined),
  pageText: searchTextParam,
  pageMatch: textMatchParam,
  queryText: searchTextParam,
  queryMatch: textMatchParam,
  page: optionalSearchPositiveIntParam,
  size: z.coerce
    .number()
    .refine((value) =>
      (SEARCH_PERFORMANCE_PAGE_SIZES as readonly number[]).includes(value),
    )
    .optional()
    .catch(undefined),
});

export type SearchPerformanceSearch = z.infer<
  typeof searchPerformanceSearchSchema
>;
