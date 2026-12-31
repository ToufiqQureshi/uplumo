import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { SlidersHorizontal } from "lucide-react";
import { toast } from "sonner";
import { QueryError } from "@/client/components/QueryState";
import { SectionHeader } from "@/client/components/PageHeader";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import { Spinner } from "@/client/components/ui/spinner";
import { Tabs, TabsList, TabsTrigger } from "@/client/components/ui/tabs";
import {
  ga4DatesFromSearch,
  ga4SearchFromDates,
} from "@/client/features/ga4-analytics/Ga4DateRange";
import { Ga4View } from "@/client/features/ga4-analytics/Ga4View";
import { IndexNowCard } from "@/client/features/indexnow/IndexNowCard";
import { GoogleConnectionCard } from "@/client/features/integrations/GoogleConnectionCard";
import {
  ChangePropertyButton,
  isPropertyAccessError,
  NoBrandDataCard,
  NoDataForTypeCard,
} from "@/client/features/search-performance/SearchPerformanceNotices";
import { SearchPerformanceLoadingState } from "@/client/features/search-performance/SearchPerformanceLoadingState";
import {
  exportDimensionRows,
  type ExportTarget,
} from "@/client/features/search-performance/SearchPerformanceParts";
import { SearchPerformanceSelects } from "@/client/features/search-performance/SearchPerformanceSelects";
import {
  SearchPerformanceTextFilters,
  type TextFilters,
} from "@/client/features/search-performance/SearchPerformanceTextFilters";
import { SearchPerformanceTotals } from "@/client/features/search-performance/SearchPerformanceTotals";
import { SearchPerformanceTrend } from "@/client/features/search-performance/SearchPerformanceTrend";
import { SearchPerformanceTabs } from "@/client/features/search-performance/SearchPerformanceTabs";
import {
  exportSearchPerformanceTable,
  getSearchPerformanceReport,
} from "@/client/features/search-performance/searchPerformanceApi";
import {
  buildFilterInput,
  tableQueryOptions,
  withoutComparison,
} from "@/client/features/search-performance/searchPerformanceQueries";
import { buildSearchInsights } from "@/client/features/search-performance/searchInsights";
import {
  emptyReportReason,
  resolveTab,
  searchTypeHasPosition,
  searchTypeHasQueries,
} from "@/client/features/search-performance/searchTypeRules";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import {
  SEARCH_PERFORMANCE_DEFAULT_PAGE_SIZE,
  type SearchPerformanceSearch,
} from "@/types/schemas/search-performance";

function activeFilterCount(
  search: SearchPerformanceSearch,
  filters: TextFilters,
): number {
  const { country, device, searchType, range, startDate, endDate } = search;
  // A comparison other than the previous period is part of the date filter.
  const compared = Boolean(search.compare && search.compare !== "previous");
  return (
    Number(Boolean(filters.pageFilter)) +
    Number(Boolean(filters.queryFilter)) +
    Number(Boolean(country)) +
    Number(Boolean(device)) +
    Number(Boolean(search.brand && !search.queryText)) +
    Number(Boolean(searchType && searchType !== "web")) +
    Number(
      Boolean(startDate && endDate) ||
        Boolean(range && range !== "last_28_days") ||
        compared,
    )
  );
}

export function SearchPerformancePage({
  projectId,
  search,
  onSearchChange,
}: {
  projectId: string;
  search: SearchPerformanceSearch;
  onSearchChange: (update: Partial<SearchPerformanceSearch>) => void;
}) {
  const searchType = search.searchType ?? "web";
  const hasQueries = searchTypeHasQueries(searchType);
  const hasPosition = searchTypeHasPosition(searchType);
  const textFilters = useMemo<TextFilters>(
    () => ({
      pageFilter: search.pageText
        ? {
            operator: search.pageMatch ?? "contains",
            expression: search.pageText,
          }
        : undefined,
      // Discover and Google News have no keywords, so Google would refuse
      // a keyword filter: it is left out (the URL keeps it for other types).
      queryFilter:
        hasQueries && search.queryText
          ? {
              operator: search.queryMatch ?? "contains",
              expression: search.queryText,
            }
          : undefined,
    }),
    [
      search.pageText,
      search.pageMatch,
      search.queryText,
      search.queryMatch,
      hasQueries,
    ],
  );
  const [showFilters, setShowFilters] = useState(false);
  const [isExporting, setIsExporting] = useState(false);
  const filterCount = activeFilterCount(search, textFilters);
  const tab = resolveTab(search.tab, searchType);
  const view = search.view ?? "gsc";
  const page = search.page ?? 1;
  const pageSize = search.size ?? SEARCH_PERFORMANCE_DEFAULT_PAGE_SIZE;
  const filterInput = { ...buildFilterInput(search), ...textFilters };
  const rowsInput = withoutComparison(filterInput);

  const reportQuery = useQuery({
    queryKey: ["searchPerformance", projectId, filterInput],
    queryFn: () =>
      getSearchPerformanceReport({ data: { projectId, ...filterInput } }),
    placeholderData: keepPreviousData,
    enabled: view === "gsc",
  });
  const report = reportQuery.data;

  const dimension = tab === "pages" ? "page" : "query";
  const tableQuery = useQuery({
    ...tableQueryOptions(projectId, dimension, page, pageSize, rowsInput),
    enabled:
      view === "gsc" &&
      report?.connected === true &&
      (tab === "queries" || tab === "pages"),
    // Hold rows while paging or filtering, never across Keywords/Pages.
    placeholderData: (previous, previousQuery) =>
      previousQuery?.queryKey[1] === projectId &&
      previousQuery.queryKey[2] === dimension
        ? previous
        : undefined,
  });

  const handleExport = async (target: ExportTarget) => {
    if (!report?.connected || reportQuery.isPlaceholderData || isExporting)
      return;
    setIsExporting(true);
    try {
      const data = await exportSearchPerformanceTable({
        data: { projectId, dimension, ...rowsInput },
      });
      await exportDimensionRows(
        dimension,
        data.rows,
        report.range,
        target,
        hasPosition,
      );
    } catch (error) {
      toast.error(getStandardErrorMessage(error, "Export failed"));
    } finally {
      setIsExporting(false);
    }
  };

  const resetFilters = () =>
    onSearchChange({
      page: undefined,
      pageText: undefined,
      pageMatch: undefined,
      queryText: undefined,
      queryMatch: undefined,
      country: undefined,
      device: undefined,
      brand: undefined,
      range: undefined,
      startDate: undefined,
      endDate: undefined,
      compare: undefined,
      compareStart: undefined,
      compareEnd: undefined,
      searchType: undefined,
    });

  const reportError = (
    <QueryError
      error={reportQuery.error}
      fallback="Failed to load Search Console data"
      onRetry={() => void reportQuery.refetch()}
      isRetrying={reportQuery.isFetching}
    />
  );

  const filtersPanel = (
    <SearchPerformanceTextFilters
      // Remount on URL changes (back/forward) so the draft matches.
      key={JSON.stringify(textFilters)}
      value={textFilters}
      activeFilterCount={filterCount}
      showQuery={hasQueries}
      onApply={(filters) => {
        onSearchChange({
          page: undefined,
          pageText: filters.pageFilter?.expression,
          pageMatch: filters.pageFilter?.operator,
          queryText: filters.queryFilter?.expression,
          queryMatch: filters.queryFilter?.operator,
        });
      }}
      onReset={resetFilters}
    />
  );

  const indexNow = (
    <section className="space-y-3">
      <SectionHeader title="Ask Bing and other engines to index your pages (IndexNow)" />
      <IndexNowCard projectId={projectId} />
    </section>
  );

  const emptyReason = report?.connected
    ? emptyReportReason(
        searchType,
        report.totals.impressions,
        report.prevTotals.impressions,
        filterInput,
      )
    : null;

  const insights = report?.connected
    ? buildSearchInsights(report, {
        countryFiltered: Boolean(search.country),
        hasPosition,
      })
    : [];

  return (
    <div className="overflow-auto px-4 py-4 pb-24 md:px-6 md:py-6 md:pb-8">
      <div className="mx-auto max-w-7xl space-y-4">
        <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
          <div>
            <h1 className="text-2xl font-semibold">
              {view === "ga4" ? "Website visits" : "Google Search"}
            </h1>
            <p className="text-sm text-muted-foreground">
              {view === "ga4"
                ? "See how people reached your website and what they did after they arrived."
                : "See what people searched for and which pages they clicked in Google."}
            </p>
          </div>
          {view === "ga4" || report?.connected ? (
            <Link
              to="/p/$projectId/settings/integrations"
              params={{ projectId }}
              className="shrink-0 self-start text-sm font-medium text-muted-foreground underline-offset-4 hover:text-foreground hover:underline sm:mt-1"
            >
              Manage Google connection
            </Link>
          ) : null}
        </div>

        <Tabs
          value={view}
          onValueChange={(value) =>
            onSearchChange({ view: value === "ga4" ? "ga4" : undefined })
          }
        >
          <TabsList>
            <TabsTrigger value="gsc">Google Search results</TabsTrigger>
            <TabsTrigger value="ga4">Website visits</TabsTrigger>
          </TabsList>
        </Tabs>

        {view === "ga4" ? (
          <Ga4View
            projectId={projectId}
            dates={ga4DatesFromSearch(search)}
            onDatesChange={(dates) => onSearchChange(ga4SearchFromDates(dates))}
          />
        ) : reportQuery.isPending ? (
          <SearchPerformanceLoadingState />
        ) : !report ? (
          <div className="space-y-3">
            {reportError}
            {isPropertyAccessError(reportQuery.error) ? (
              <ChangePropertyButton projectId={projectId} />
            ) : null}
          </div>
        ) : !report.connected ? (
          // IndexNow needs no Search Console connection, so it stays
          // reachable before Google is connected.
          <div className="max-w-2xl space-y-6">
            <GoogleConnectionCard provider="gsc" projectId={projectId} />
            {indexNow}
          </div>
        ) : (
          <>
            {reportQuery.isError ? reportError : null}
            <div className="flex flex-col gap-2 rounded-xl border bg-card px-3 py-2 sm:flex-row sm:items-start">
              <Button
                type="button"
                variant={showFilters ? "secondary" : "ghost"}
                size="sm"
                aria-expanded={showFilters}
                onClick={() => setShowFilters((current) => !current)}
                title="Show results for specific searches or pages"
              >
                <SlidersHorizontal data-icon="inline-start" />
                Filters
                {filterCount > 0 ? (
                  <Badge size="sm">{filterCount}</Badge>
                ) : null}
              </Button>
              {reportQuery.isFetching ? (
                <Spinner className="size-4 text-muted-foreground" />
              ) : null}
              <SearchPerformanceSelects
                search={search}
                countries={report.countries}
                onSearchChange={onSearchChange}
              />
            </div>
            <p className="text-xs text-muted-foreground">
              Google Search data is usually ready a few days later than website
              visit data.
            </p>
            {showFilters ? (
              <div className="overflow-hidden rounded-xl border">
                {filtersPanel}
              </div>
            ) : null}

            {reportQuery.isPlaceholderData ? (
              <SearchPerformanceLoadingState />
            ) : emptyReason === "brand" ? (
              <NoBrandDataCard
                onShowAll={() =>
                  onSearchChange({ page: undefined, brand: undefined })
                }
              />
            ) : emptyReason === "type" ? (
              <NoDataForTypeCard
                searchType={searchType}
                onBackToWeb={() =>
                  onSearchChange({ page: undefined, searchType: undefined })
                }
              />
            ) : (
              <>
                <SearchPerformanceTotals
                  report={report}
                  hasPosition={hasPosition}
                />
                {insights.length > 0 ? (
                  <section className="space-y-2 rounded-xl border bg-card p-4">
                    <SectionHeader title="What changed" />
                    <ul className="space-y-1.5">
                      {insights.map((insight) => (
                        <li key={insight.text}>
                          <button
                            type="button"
                            className="text-left text-sm underline-offset-4 hover:underline"
                            onClick={() =>
                              onSearchChange({
                                page: undefined,
                                ...insight.open,
                              })
                            }
                          >
                            {insight.text}
                          </button>
                        </li>
                      ))}
                    </ul>
                  </section>
                ) : null}
                <SearchPerformanceTrend report={report} />

                <SearchPerformanceTabs
                  projectId={projectId}
                  tab={tab}
                  searchType={searchType}
                  search={search}
                  report={report}
                  filterInput={filterInput}
                  tableQuery={tableQuery}
                  page={page}
                  pageSize={pageSize}
                  isFiltered={filterCount > 0}
                  isExporting={isExporting}
                  indexNow={indexNow}
                  onSearchChange={onSearchChange}
                  onClearFilters={resetFilters}
                  onExport={(target) => void handleExport(target)}
                />
              </>
            )}
          </>
        )}
      </div>
    </div>
  );
}
