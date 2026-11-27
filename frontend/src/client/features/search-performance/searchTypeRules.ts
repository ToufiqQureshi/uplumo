import {
  SEARCH_PERFORMANCE_TABS,
  type GscSearchType,
} from "@/types/schemas/search-performance";

export type SearchPerformanceTab = (typeof SEARCH_PERFORMANCE_TABS)[number];

/** Discover and Google News are feeds: Google gives no keywords and no
 *  ranking position for them (the Go side has the same rule). */
export function searchTypeHasQueries(searchType: GscSearchType): boolean {
  return searchType !== "discover" && searchType !== "googleNews";
}

export function searchTypeHasPosition(searchType: GscSearchType): boolean {
  return searchTypeHasQueries(searchType);
}

/** The tabs a search type can show. Keywords and Brand need keywords. */
export function visibleTabs(searchType: GscSearchType): SearchPerformanceTab[] {
  const hasQueries = searchTypeHasQueries(searchType);
  return SEARCH_PERFORMANCE_TABS.filter(
    (tab) => hasQueries || (tab !== "queries" && tab !== "brand"),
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
