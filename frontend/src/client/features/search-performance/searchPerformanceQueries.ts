import { queryOptions } from "@tanstack/react-query";
import type { z } from "zod";
import {
  getSearchIndexing,
  getSearchPerformanceBreakdown,
  getSearchPerformanceTable,
  getSearchSitemaps,
} from "@/client/features/search-performance/searchPerformanceApi";
import { compareDatesFromSearch } from "@/client/features/search-performance/searchDateRange";
import {
  searchTypeHasDevices,
  searchTypeHasQueries,
} from "@/client/features/search-performance/searchTypeRules";
import type {
  searchPerformanceInputSchema,
  SearchPerformanceBreakdown,
  SearchPerformanceSearch,
  SearchPerformanceTableDimension,
} from "@/types/schemas/search-performance";

export type FilterInput = Omit<
  z.input<typeof searchPerformanceInputSchema>,
  "projectId"
>;

/** What the URL asks Search Console for. The earlier window is sent only
 *  when it is not the days just before the period, so "previous" adds no
 *  dates and the server works it out as it always did. */
export function buildFilterInput(
  search: SearchPerformanceSearch,
  now = new Date(),
): FilterInput {
  const searchType = search.searchType ?? "web";
  return {
    dateRange: search.range ?? "last_28_days",
    searchType,
    ...(search.startDate && search.endDate
      ? { startDate: search.startDate, endDate: search.endDate }
      : {}),
    ...compareDatesFromSearch(search, now),
    // Discover has no device data: a device left in the URL is not sent.
    ...(search.device && searchTypeHasDevices(searchType)
      ? { device: search.device }
      : {}),
    ...(search.country ? { country: search.country } : {}),
    // Google has no brand split without keywords, and refuses it together
    // with a keyword filter: the brand is not sent then.
    ...(search.brand && searchTypeHasQueries(searchType) && !search.queryText
      ? { brand: search.brand }
      : {}),
  };
}

/** The same input without the comparison window: the keyword and page tables
 *  and their export hold this period only, so changing the comparison must
 *  not read them again. */
export function withoutComparison(input: FilterInput): FilterInput {
  const { compareStartDate: _start, compareEndDate: _end, ...rest } = input;
  return rest;
}

// Shared by the live table and prefetch so the query key and request agree.
export function tableQueryOptions(
  projectId: string,
  dimension: SearchPerformanceTableDimension,
  page: number,
  pageSize: number,
  filterInput: FilterInput,
) {
  return queryOptions({
    queryKey: [
      "searchPerformanceTable",
      projectId,
      dimension,
      page,
      pageSize,
      filterInput,
    ],
    queryFn: () =>
      getSearchPerformanceTable({
        data: { projectId, dimension, page, pageSize, ...filterInput },
      }),
  });
}

/** The Brand or Search appearance split: 2 free Search Console reads, run
 *  only while that tab is open, and never retried on their own. */
export function breakdownQueryOptions(
  projectId: string,
  dimension: SearchPerformanceBreakdown,
  filterInput: FilterInput,
) {
  return queryOptions({
    queryKey: ["searchPerformanceBreakdown", projectId, dimension, filterInput],
    queryFn: () =>
      getSearchPerformanceBreakdown({
        data: { projectId, dimension, ...filterInput },
      }),
    retry: false,
  });
}

/** The Indexing tab's read: free, cached an hour on the server, run only
 *  while the tab is open, never retried or refetched on focus. */
export function indexingQueryOptions(projectId: string) {
  return queryOptions({
    queryKey: ["searchIndexing", projectId],
    queryFn: () => getSearchIndexing(projectId),
    retry: false,
    refetchOnWindowFocus: false,
    staleTime: 5 * 60_000,
  });
}

/** Submitted sitemaps (1 free read), only while the Sitemaps tab is open. */
export function sitemapsQueryOptions(projectId: string) {
  return queryOptions({
    queryKey: ["searchSitemaps", projectId],
    queryFn: () => getSearchSitemaps(projectId),
    retry: false,
    refetchOnWindowFocus: false,
  });
}

/** The search that brings one page the most clicks in the same period and
 *  filters as the Pages table: one free Search Console read, made only when
 *  the customer presses Edit, so the editor opens with a target topic. */
export async function topQueryForPage(
  projectId: string,
  page: string,
  filterInput: FilterInput,
): Promise<string | undefined> {
  const table = await getSearchPerformanceTable({
    data: {
      projectId,
      dimension: "query",
      page: 1,
      pageSize: 25,
      ...withoutComparison(filterInput),
      pageFilter: { operator: "equals", expression: page },
    },
  });
  return table.connected ? table.rows[0]?.key : undefined;
}
