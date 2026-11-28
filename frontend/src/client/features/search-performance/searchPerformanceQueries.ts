import { queryOptions } from "@tanstack/react-query";
import type { z } from "zod";
import {
  getSearchIndexing,
  getSearchPerformanceBreakdown,
  getSearchPerformanceTable,
  getSearchSitemaps,
} from "@/client/features/search-performance/searchPerformanceApi";
import type {
  searchPerformanceInputSchema,
  SearchPerformanceBreakdown,
  SearchPerformanceTableDimension,
} from "@/types/schemas/search-performance";

export type FilterInput = Omit<
  z.input<typeof searchPerformanceInputSchema>,
  "projectId"
>;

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
