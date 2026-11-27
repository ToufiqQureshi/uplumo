import { useQuery } from "@tanstack/react-query";
import { QueryError } from "@/client/components/QueryState";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/client/components/ui/table";
import {
  formatCount,
  formatCtr,
  formatPosition,
} from "@/client/features/search-performance/SearchPerformanceColumns";
import { SearchPerformanceLoadingState } from "@/client/features/search-performance/SearchPerformanceLoadingState";
import { percentDelta } from "@/client/features/search-performance/SearchPerformanceTotals";
import { humanizeKey } from "@/client/features/search-performance/searchBreakdown";
import {
  breakdownQueryOptions,
  type FilterInput,
} from "@/client/features/search-performance/searchPerformanceQueries";

/** Clicks by search appearance (rich results, video, FAQ, AMP...). Rows can
 *  overlap, so there is no share column. */
export function SearchAppearanceTab({
  projectId,
  filterInput,
  showPosition,
}: {
  projectId: string;
  filterInput: FilterInput;
  showPosition: boolean;
}) {
  const query = useQuery(
    breakdownQueryOptions(projectId, "searchAppearance", filterInput),
  );
  if (query.isPending) return <SearchPerformanceLoadingState />;
  if (query.isError) {
    return (
      <QueryError
        error={query.error}
        fallback="Failed to load search appearance"
        onRetry={() => void query.refetch()}
        isRetrying={query.isFetching}
      />
    );
  }
  const data = query.data;
  if (!data.connected) return null;
  if (data.rows.length === 0) {
    return (
      <p className="rounded-xl border px-4 py-6 text-sm text-muted-foreground">
        No rich results or special search features recorded for this period.
      </p>
    );
  }
  return (
    <div className="overflow-hidden rounded-xl border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Appearance</TableHead>
            <TableHead className="text-right">Clicks</TableHead>
            <TableHead className="text-right">Impressions</TableHead>
            <TableHead className="text-right">CTR</TableHead>
            {showPosition ? (
              <TableHead className="text-right">Position</TableHead>
            ) : null}
          </TableRow>
        </TableHeader>
        <TableBody>
          {data.rows.map((row) => {
            const delta =
              data.range.comparisonAvailable && row.previous
                ? percentDelta(row.clicks, row.previous.clicks)
                : null;
            return (
              <TableRow key={row.key}>
                <TableCell className="font-medium" title={row.key}>
                  {humanizeKey(row.key)}
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {formatCount(row.clicks)}
                  {delta ? (
                    <span
                      className={`ml-2 text-xs ${delta.improved ? "text-success" : "text-destructive"}`}
                    >
                      {delta.text}
                    </span>
                  ) : null}
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {formatCount(row.impressions)}
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {formatCtr(row.ctr)}
                </TableCell>
                {showPosition ? (
                  <TableCell className="text-right tabular-nums">
                    {row.position === null ? "—" : formatPosition(row.position)}
                  </TableCell>
                ) : null}
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
    </div>
  );
}
