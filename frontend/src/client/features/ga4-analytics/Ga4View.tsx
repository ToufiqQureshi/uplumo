import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { QueryError } from "@/client/components/QueryState";
import { Skeleton } from "@/client/components/ui/skeleton";
import { Spinner } from "@/client/components/ui/spinner";
import { GoogleConnectionCard } from "@/client/features/integrations/GoogleConnectionCard";
import { ApiError } from "@/client/lib/uplumoApi";
import {
  GA4_DISCONNECTED_CODES,
  ga4OverviewQueryOptions,
  type Ga4Dates,
} from "./ga4Api";
import { Ga4DateRange } from "./Ga4DateRange";
import { Ga4Explore } from "./Ga4Explore";
import { buildOverviewInsights } from "./ga4Insights";
import { InsightsCard } from "./Ga4InsightsCard";
import {
  AudienceCard,
  ChannelsCard,
  ProblemPagesCard,
  Totals,
  Trend,
} from "./Ga4OverviewCards";

export function Ga4View({
  projectId,
  dates,
  onDatesChange,
}: {
  projectId: string;
  dates: Ga4Dates;
  onDatesChange: (dates: Ga4Dates) => void;
}) {
  const query = useQuery({
    ...ga4OverviewQueryOptions(projectId, dates),
    placeholderData: keepPreviousData,
  });
  const overview = query.data;
  const disconnected =
    query.error instanceof ApiError &&
    GA4_DISCONNECTED_CODES.includes(query.error.code);

  if (disconnected) {
    return (
      <div className="max-w-2xl">
        <GoogleConnectionCard provider="ga4" projectId={projectId} />
      </div>
    );
  }
  if (query.isPending) return <OverviewSkeleton />;
  if (!overview) {
    return (
      <QueryError
        error={query.error}
        fallback="Failed to load Google Analytics data"
        onRetry={() => void query.refetch()}
        isRetrying={query.isFetching}
      />
    );
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end gap-3 rounded-xl border bg-card px-3 py-2">
        <Ga4DateRange
          value={dates}
          applied={overview.range.current}
          onChange={onDatesChange}
        />
        {query.isFetching ? (
          <Spinner className="mb-2 size-4 text-muted-foreground" />
        ) : null}
        <p className="mb-2 text-xs text-muted-foreground sm:ml-auto">
          Compared with {overview.range.previous.startDate} to{" "}
          {overview.range.previous.endDate}
        </p>
      </div>
      {query.isError ? (
        <QueryError
          error={query.error}
          fallback="Failed to refresh Google Analytics data"
          onRetry={() => void query.refetch()}
          isRetrying={query.isFetching}
        />
      ) : null}
      {overview.limitedData ? (
        <p className="text-xs text-muted-foreground" role="status">
          Google hid or sampled part of this data (privacy thresholds or
          sampling), so small numbers may be missing.
        </p>
      ) : null}

      {!overview.totals.totalUsers ? (
        <p className="rounded-xl border px-4 py-6 text-sm text-muted-foreground">
          Google Analytics recorded no visitors in this period.
        </p>
      ) : (
        <>
          <Totals overview={overview} />
          <Trend overview={overview} />
          <InsightsCard insights={buildOverviewInsights(overview)} />
          <div className="grid gap-4 lg:grid-cols-2">
            <ChannelsCard overview={overview} />
            <AudienceCard overview={overview} />
          </div>
          <ProblemPagesCard overview={overview} />
        </>
      )}
      <Ga4Explore projectId={projectId} dates={dates} />
    </div>
  );
}

function OverviewSkeleton() {
  return (
    <div className="space-y-4" aria-busy>
      <Skeleton className="h-12" />
      <Skeleton className="h-28" />
      <Skeleton className="h-64" />
    </div>
  );
}
