import type { ReactNode } from "react";
import type { UseQueryResult } from "@tanstack/react-query";
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@/client/components/ui/tabs";
import { OpportunitiesTab } from "@/client/features/search-performance/OpportunitiesTab";
import { SearchAppearanceTab } from "@/client/features/search-performance/SearchAppearanceTab";
import { SearchBrandTab } from "@/client/features/search-performance/SearchBrandTab";
import { SearchBreakdownTable } from "@/client/features/search-performance/SearchBreakdownTable";
import { SearchIndexingTab } from "@/client/features/search-performance/SearchIndexingTab";
import { SearchSitemapsTab } from "@/client/features/search-performance/SearchSitemapsTab";
import type { Report } from "@/client/features/search-performance/SearchPerformanceColumns";
import type { ExportTarget } from "@/client/features/search-performance/SearchPerformanceParts";
import { SearchRowsTable } from "@/client/features/search-performance/SearchRowsTable";
import type { getSearchPerformanceTable } from "@/client/features/search-performance/searchPerformanceApi";
import type { FilterInput } from "@/client/features/search-performance/searchPerformanceQueries";
import {
  searchTypeHasPosition,
  visibleTabs,
  type SearchPerformanceTab,
} from "@/client/features/search-performance/searchTypeRules";
import {
  GSC_DEVICES,
  SEARCH_PERFORMANCE_TABS,
  type GscSearchType,
  type SearchPerformanceSearch,
} from "@/types/schemas/search-performance";

const TAB_LABELS: Record<SearchPerformanceTab, string> = {
  queries: "Keywords",
  pages: "Pages",
  opportunities: "Opportunities",
  countries: "Countries",
  devices: "Devices",
  brand: "Brand",
  appearance: "Search appearance",
  indexing: "Indexing",
  sitemaps: "Sitemaps",
  indexnow: "IndexNow",
};

/** The tab strip under the totals: tables, splits and IndexNow. Which tabs
 *  and columns show depends on the search type (see searchTypeRules.ts). */
export function SearchPerformanceTabs({
  projectId,
  tab,
  searchType,
  search,
  report,
  filterInput,
  tableQuery,
  page,
  pageSize,
  isFiltered,
  isExporting,
  indexNow,
  onSearchChange,
  onClearFilters,
  onExport,
}: {
  projectId: string;
  tab: SearchPerformanceTab;
  searchType: GscSearchType;
  search: SearchPerformanceSearch;
  report: Report;
  filterInput: FilterInput;
  tableQuery: UseQueryResult<
    Awaited<ReturnType<typeof getSearchPerformanceTable>>
  >;
  page: number;
  pageSize: number;
  isFiltered: boolean;
  isExporting: boolean;
  indexNow: ReactNode;
  onSearchChange: (update: Partial<SearchPerformanceSearch>) => void;
  onClearFilters: () => void;
  onExport: (target: ExportTarget) => void;
}) {
  const showPosition = searchTypeHasPosition(searchType);
  return (
    <Tabs
      value={tab}
      onValueChange={(value) => {
        const next = SEARCH_PERFORMANCE_TABS.find((item) => item === value);
        if (next) onSearchChange({ tab: next, page: undefined });
      }}
      className="space-y-3"
    >
      <TabsList>
        {visibleTabs(searchType).map((item) => (
          <TabsTrigger key={item} value={item}>
            {TAB_LABELS[item]}
          </TabsTrigger>
        ))}
      </TabsList>
      {tab === "queries" || tab === "pages" ? (
        <TabsContent value={tab}>
          <SearchRowsTable
            projectId={projectId}
            dimension={tab === "pages" ? "page" : "query"}
            filterInput={filterInput}
            tableQuery={tableQuery}
            page={page}
            pageSize={pageSize}
            isFiltered={isFiltered}
            isExporting={isExporting}
            showPosition={showPosition}
            onPageChange={(next) => onSearchChange({ page: next })}
            onPageSizeChange={(size) =>
              onSearchChange({ page: undefined, size })
            }
            onClearFilters={onClearFilters}
            onExport={onExport}
          />
        </TabsContent>
      ) : null}
      {/* Reads only while its tab is open, and never buys: see OpportunitiesTab. */}
      {tab === "opportunities" ? (
        <TabsContent value="opportunities">
          <OpportunitiesTab projectId={projectId} />
        </TabsContent>
      ) : null}
      <TabsContent value="countries">
        <SearchBreakdownTable
          breakdown="country"
          rows={report.countries}
          showPosition={showPosition}
          // Country rows ignore the country filter; the totals follow it, so
          // a chosen country shares of its rows.
          totalClicks={
            search.country
              ? report.countries.reduce((sum, r) => sum + r.clicks, 0)
              : report.totals.clicks
          }
          onSelect={(country) => onSearchChange({ page: undefined, country })}
        />
      </TabsContent>
      <TabsContent value="devices">
        <SearchBreakdownTable
          breakdown="device"
          rows={report.devices}
          showPosition={showPosition}
          totalClicks={report.devices.reduce((sum, r) => sum + r.clicks, 0)}
          onSelect={(key) => {
            const device = GSC_DEVICES.find(
              (item) => item === key.toUpperCase(),
            );
            if (device) onSearchChange({ page: undefined, device });
          }}
        />
      </TabsContent>
      {tab === "brand" ? (
        <TabsContent value="brand">
          <SearchBrandTab projectId={projectId} filterInput={filterInput} />
        </TabsContent>
      ) : null}
      {tab === "appearance" ? (
        <TabsContent value="appearance">
          <SearchAppearanceTab
            projectId={projectId}
            filterInput={filterInput}
            showPosition={showPosition}
          />
        </TabsContent>
      ) : null}
      {/* Both read only while their tab is open (see searchPerformanceQueries). */}
      {tab === "indexing" ? (
        <TabsContent value="indexing">
          <SearchIndexingTab
            projectId={projectId}
            onOpenSitemaps={() =>
              onSearchChange({ tab: "sitemaps", page: undefined })
            }
          />
        </TabsContent>
      ) : null}
      {tab === "sitemaps" ? (
        <TabsContent value="sitemaps">
          <SearchSitemapsTab projectId={projectId} />
        </TabsContent>
      ) : null}
      <TabsContent value="indexnow" className="max-w-2xl">
        {indexNow}
      </TabsContent>
    </Tabs>
  );
}
