import { queryOptions } from "@tanstack/react-query";
import type { z } from "zod";
import {
  getSearchPerformanceBreakdown,
  getSearchPerformanceTable,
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
