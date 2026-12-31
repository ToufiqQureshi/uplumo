import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Lock } from "lucide-react";
import { QueryError } from "@/client/components/QueryState";
import { Button } from "@/client/components/ui/button";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from "@/client/components/ui/empty";
import { GoogleConnectionCard } from "@/client/features/integrations/GoogleConnectionCard";
import { OpportunityCard } from "@/client/features/search-performance/OpportunityCard";
import { OpportunityPreview } from "@/client/features/search-performance/OpportunityPreview";
import { OpportunityProof } from "@/client/features/search-performance/OpportunityProof";
import { OpportunitySchedule } from "@/client/features/search-performance/OpportunitySchedule";
import { SearchPerformanceLoadingState } from "@/client/features/search-performance/SearchPerformanceLoadingState";
import {
  groupByKind,
  KIND_HINTS,
  KIND_LABELS,
  subdomainWarning,
} from "@/client/features/search-performance/opportunities";
import { opportunitiesOptions } from "@/client/features/search-performance/opportunitiesApi";
import { BILLING_ROUTE } from "@/shared/billing";

/**
 * The Opportunities tab. Opening it reads stored rows and one free Search
 * Console connection check: it never calls a paid provider. Paid work starts
 * only from the weekly schedule the customer switched on, or from the single
 * free "Run now" button, and the screen says the exact most it can charge.
 */
export function OpportunitiesTab({ projectId }: { projectId: string }) {
  const query = useQuery(opportunitiesOptions(projectId));
  if (query.isPending) return <SearchPerformanceLoadingState />;
  if (!query.data) {
    return (
      <QueryError
        error={query.error}
        fallback="Failed to load opportunities"
        onRetry={() => void query.refetch()}
        isRetrying={query.isFetching}
      />
    );
  }
  const overview = query.data;
  if (!overview.allowed) {
    return (
      <Empty variant="card">
        <EmptyHeader>
          <Lock className="size-5 text-muted-foreground" aria-hidden />
          <EmptyTitle>Weekly SEO opportunities are on paid plans</EmptyTitle>
          <EmptyDescription>
            Each week Uplumo picks the best things to do on your website from
            your own Search Console data, adds keyword data and what the top
            results do, and tells you the steps.
          </EmptyDescription>
        </EmptyHeader>
        <Button
          size="sm"
          nativeButton={false}
          render={<Link to={BILLING_ROUTE} />}
        >
          See plans
        </Button>
      </Empty>
    );
  }
  if (!overview.gscConnected) {
    return (
      <div className="max-w-2xl space-y-3">
        <p className="text-sm text-muted-foreground">
          Opportunities are found in your own Search Console data. Connect it to
          start.
        </p>
        <GoogleConnectionCard provider="gsc" projectId={projectId} />
      </div>
    );
  }
  const groups = groupByKind(overview.opportunities);
  const warning = subdomainWarning(overview.opportunities);
  const hasRun = overview.latestRun !== null;
  return (
    <div className="space-y-4">
      {warning ? (
        <OpportunityCard projectId={projectId} item={warning} />
      ) : null}
      <OpportunityPreview key={projectId} projectId={projectId} />
      <OpportunitySchedule projectId={projectId} overview={overview} />
      {groups.map((group) => (
        <section key={group.kind} className="space-y-2">
          <div>
            <h2 className="text-base font-semibold">
              {KIND_LABELS[group.kind]}
            </h2>
            <p className="text-sm text-muted-foreground">
              {KIND_HINTS[group.kind]}
            </p>
          </div>
          <div className="space-y-3">
            {group.items.map((item) => (
              <OpportunityCard
                key={item.id}
                projectId={projectId}
                item={item}
              />
            ))}
          </div>
        </section>
      ))}
      {groups.length === 0 && !warning && hasRun ? (
        <p className="text-sm text-muted-foreground">
          No opportunities yet. The last run found nothing it could suggest.
        </p>
      ) : null}
      {groups.length === 0 && !warning && !hasRun ? (
        <p className="text-sm text-muted-foreground">
          Nothing has run yet. Switch the schedule on, or use the free run above
          if it is available.
        </p>
      ) : null}
      {overview.hasProofs ? <OpportunityProof projectId={projectId} /> : null}
    </div>
  );
}
