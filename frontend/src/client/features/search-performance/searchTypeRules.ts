import {
  SEARCH_PERFORMANCE_TABS,
  type GscSearchType,
} from "@/types/schemas/search-performance";

export type SearchPerformanceTab = (typeof SEARCH_PERFORMANCE_TABS)[number];

/** Discover and Google News are feeds: no ranking position. The Go side
 *  has the same rules. */
export function searchTypeHasPosition(searchType: GscSearchType): boolean {
  return searchType !== "discover" && searchType !== "googleNews";
}

/** No keywords for the feeds, nor for Google Lens (image searches). */
export function searchTypeHasQueries(searchType: GscSearchType): boolean {
  return searchTypeHasPosition(searchType) && searchType !== "webMultimodal";
}

/** Google gives Discover no device data. */
export function searchTypeHasDevices(searchType: GscSearchType): boolean {
  return searchType !== "discover";
}

/** The tabs a search type can show. Keywords, Brand and Opportunities need
 *  keywords. */
export function visibleTabs(searchType: GscSearchType): SearchPerformanceTab[] {
  const hasQueries = searchTypeHasQueries(searchType);
  const hasDevices = searchTypeHasDevices(searchType);
  return SEARCH_PERFORMANCE_TABS.filter(
    (tab) =>
      (hasQueries ||
        (tab !== "queries" && tab !== "brand" && tab !== "opportunities")) &&
      (hasDevices || tab !== "devices"),
  );
}

/** The chosen tab, or the first one this search type can show. */
export function resolveTab(
  tab: SearchPerformanceTab | undefined,
  searchType: GscSearchType,
): SearchPerformanceTab {
  if (tab && visibleTabs(searchType).includes(tab)) return tab;
  return searchTypeHasQueries(searchType) ? "queries" : "pages";
}

export const SEARCH_TYPE_LABELS: Record<GscSearchType, string> = {
  web: "Web",
  image: "Images",
  video: "Videos",
  news: "News",
  discover: "Discover",
  googleNews: "Google News",
  webMultimodal: "Google Lens",
};

/**
 * True when Google has nothing of this search type for the site: a type other
 * than Web, zero impressions in this period and the one before (a drop to
 * zero is news and keeps the normal screen), and no page, keyword, country
 * or device filter that could be the reason. Then the totals, the chart and the
 * tabs would all be empty, so the page says so once instead.
 */
export function hasNoDataForSearchType(
  searchType: GscSearchType,
  impressions: number,
  previousImpressions: number,
  narrowedByFilters: boolean,
): boolean {
  return (
    searchType !== "web" &&
    impressions === 0 &&
    previousImpressions === 0 &&
    !narrowedByFilters
  );
}

/** Why a report came back with no impressions at all: a brand filter on a
 *  property Google gives no brand split for, or a search type the site has
 *  no data in. Null when filters simply narrowed it to nothing. */
export function emptyReportReason(
  searchType: GscSearchType,
  impressions: number,
  previousImpressions: number,
  filters: {
    pageFilter?: unknown;
    queryFilter?: unknown;
    country?: string;
    device?: string;
    brand?: string;
  },
): "brand" | "type" | null {
  if (impressions !== 0 || previousImpressions !== 0) return null;
  if (filters.brand) return "brand";
  const narrowed = Boolean(
    filters.pageFilter ||
    filters.queryFilter ||
    filters.country ||
    filters.device,
  );
  return hasNoDataForSearchType(
    searchType,
    impressions,
    previousImpressions,
    narrowed,
  )
    ? "type"
    : null;
}

export function noDataForSearchTypeMessage(searchType: GscSearchType): string {
  return `Google has no ${SEARCH_TYPE_LABELS[searchType]} data for this site in this period.`;
}
