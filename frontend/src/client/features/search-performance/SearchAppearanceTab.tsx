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
import { formatDateRange } from "@/client/lib/dateWindows";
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
        fallback="Could not load Google result types"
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
        Google reported no special result types, such as translated results, for
        these dates.
      </p>
    );
  }
  return (
    <div className="overflow-hidden rounded-xl border">
      <p className="px-4 py-3 text-sm text-muted-foreground">
        See which special formats Google used to show your pages, such as
        translated results. The same result can appear under more than one type.
        {data.range.comparisonAvailable ? (
          <span className="mt-1 block">
            Earlier numbers are from{" "}
            {formatDateRange({
              startDate: data.range.prevStartDate,
              endDate: data.range.prevEndDate,
            })}
            .
          </span>
        ) : null}
      </p>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Result type</TableHead>
            <TableHead className="text-right">Clicks</TableHead>
            <TableHead className="text-right">Times shown</TableHead>
            <TableHead className="text-right">Click rate</TableHead>
            {showPosition ? (
              <TableHead className="text-right">Average place</TableHead>
            ) : null}
          </TableRow>
        </TableHeader>
        <TableBody>
          {data.rows.map((row) => {
            const before = row.previous;
            return (
              <TableRow key={row.key}>
                <TableCell className="font-medium" title={row.key}>
                  {humanizeKey(row.key)}
                </TableCell>
                <AppearanceValue
                  current={formatCount(row.clicks)}
                  earlier={before ? formatCount(before.clicks) : undefined}
                />
                <AppearanceValue
                  current={formatCount(row.impressions)}
                  earlier={before ? formatCount(before.impressions) : undefined}
                />
                <AppearanceValue
                  current={row.impressions ? formatCtr(row.ctr) : "—"}
                  earlier={
                    before?.impressions ? formatCtr(before.ctr) : undefined
                  }
                />
                {showPosition ? (
                  <AppearanceValue
                    current={
                      row.position === null ? "—" : formatPosition(row.position)
                    }
                    earlier={
                      before?.position == null
                        ? undefined
                        : formatPosition(before.position)
                    }
                  />
                ) : null}
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
    </div>
  );
}

function AppearanceValue({
  current,
  earlier,
}: {
  current: string;
  earlier?: string;
}) {
  return (
    <TableCell className="text-right tabular-nums">
      {current}
      {earlier !== undefined ? (
        <span className="block text-xs text-muted-foreground">
          Earlier {earlier}
        </span>
      ) : null}
    </TableCell>
  );
}
