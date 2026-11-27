import { useQuery } from "@tanstack/react-query";
import { QueryError } from "@/client/components/QueryState";
import { Card } from "@/client/components/ui/card";
import {
  formatCount,
  formatCtr,
} from "@/client/features/search-performance/SearchPerformanceColumns";
import { SearchPerformanceLoadingState } from "@/client/features/search-performance/SearchPerformanceLoadingState";
import { percentDelta } from "@/client/features/search-performance/SearchPerformanceTotals";
import {
  brandShareLine,
  shareOf,
  type BreakdownRow,
} from "@/client/features/search-performance/searchBreakdown";
import {
  breakdownQueryOptions,
  type FilterInput,
} from "@/client/features/search-performance/searchPerformanceQueries";

const BRAND_LABELS: Record<string, string> = {
  BRANDED: "Branded",
  NON_BRANDED: "Non-branded",
};

function Note({ text }: { text: string }) {
  return (
    <p className="rounded-xl border px-4 py-6 text-sm text-muted-foreground">
      {text}
    </p>
  );
}

/** Branded and non-branded clicks, as Google classifies them. Google gives
 *  no split together with a keyword filter, so none is requested then. */
export function SearchBrandTab({
  projectId,
  filterInput,
}: {
  projectId: string;
  filterInput: FilterInput;
}) {
  const hasKeywordFilter = Boolean(filterInput.queryFilter);
  const query = useQuery({
    ...breakdownQueryOptions(projectId, "brandedClassification", filterInput),
    enabled: !hasKeywordFilter,
  });

  if (hasKeywordFilter) {
    return (
      <Note text="Brand split can't be combined with a keyword filter. Clear the keyword filter to see it." />
    );
  }
  if (query.isPending) return <SearchPerformanceLoadingState />;
  if (query.isError) {
    return (
      <QueryError
        error={query.error}
        fallback="Failed to load the brand split"
        onRetry={() => void query.refetch()}
        isRetrying={query.isFetching}
      />
    );
  }
  const data = query.data;
  if (!data.connected) return null;
  if (data.rows.length === 0) {
    return (
      <Note text="Google shows the brand split only for domain properties with enough searches, and only from 21 Feb 2026." />
    );
  }
  const line = brandShareLine(data.rows);
  return (
    <div className="space-y-3">
      {line ? <p className="text-sm">{line}</p> : null}
      <div className="grid gap-3 sm:grid-cols-2">
        {data.rows.map((row) => (
          <BrandCard
            key={row.key}
            row={row}
            totalClicks={data.totals.clicks}
            compare={data.range.comparisonAvailable}
          />
        ))}
      </div>
    </div>
  );
}

function BrandCard({
  row,
  totalClicks,
  compare,
}: {
  row: BreakdownRow;
  totalClicks: number;
  compare: boolean;
}) {
  const delta =
    compare && row.previous
      ? percentDelta(row.clicks, row.previous.clicks)
      : null;
  const share = shareOf(row.clicks, totalClicks);
  return (
    <Card className="gap-1 p-4">
      <div className="text-xs uppercase tracking-wide text-muted-foreground">
        {BRAND_LABELS[row.key] ?? row.key}
      </div>
      <div className="flex items-baseline gap-2">
        <span className="text-2xl font-semibold">
          {formatCount(row.clicks)}
        </span>
        <span className="text-sm text-muted-foreground">clicks</span>
        {delta ? (
          <span
            className={`text-xs ${delta.improved ? "text-success" : "text-destructive"}`}
            title="vs the period just before"
          >
            {delta.text}
          </span>
        ) : null}
      </div>
      <p className="text-sm text-muted-foreground">
        {share === null ? "" : `${share}% of clicks · `}
        {formatCount(row.impressions)} impressions · CTR {formatCtr(row.ctr)}
      </p>
    </Card>
  );
}
