import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Code } from "lucide-react";
import {
  AiVisitorsCard,
  AnalyticsOverview,
  LeadPagesCard,
  LeadSourcesCard,
  TrackingProblemCard,
} from "./AnalyticsOverview";
import { LEAD_ACTIONS_ID, LeadActionsCard } from "./LeadActionsCard";
import { mergeEvents, trackingProblem } from "./visitSummary";
import { QueryError } from "@/client/components/QueryState";
import { SegmentedToggle } from "@/client/components/SegmentedToggle";
import { SkeletonStatGrid } from "@/client/components/SkeletonPresets";
import { Button } from "@/client/components/ui/button";
import { Skeleton } from "@/client/components/ui/skeleton";
import { ProjectPageHeader } from "@/client/features/projects/ProjectPageHeader";
import {
  analyticsSummaryQueryOptions,
  RANGE_DAYS,
  rangeForDays,
  type AnalyticsSummary,
  type RangeDays,
} from "./analyticsApi";
import { CountListCard, deviceRows, TrafficChartCard } from "./AnalyticsCards";
import { actionLabel, displayPath, formatDuration } from "./presentation";
import { TrackingCodeCard } from "./TrackingCodeCard";
import { CountriesCard } from "./CountriesCard";
import { ClickDestinationsCard } from "./AudienceJourneyCards";

const RANGE_ITEMS = RANGE_DAYS.map((days) => ({
  value: `${days}` as const,
  icon: null,
  label: `${days} days`,
}));

export function AnalyticsPage({
  projectId,
  days,
  onDaysChange,
}: {
  projectId: string;
  days: RangeDays;
  onDaysChange: (days: RangeDays) => void;
}) {
  // Day strings: the query key stays the same until the date changes.
  const summaryQuery = useQuery(
    analyticsSummaryQueryOptions(projectId, rangeForDays(days, new Date())),
  );
  const [showCode, setShowCode] = useState(false);
  const summary = summaryQuery.data;
  const hasVisits = summary !== undefined && summary.pageviews > 0;

  return (
    <div className="h-full overflow-auto px-4 py-4 pb-24 md:px-6 md:py-6 md:pb-8">
      <div className="mx-auto max-w-7xl space-y-6">
        <ProjectPageHeader
          projectId={projectId}
          title="Analytics"
          actions={
            <>
              <SegmentedToggle
                items={RANGE_ITEMS}
                value={`${days}`}
                onChange={(value) => {
                  const picked = RANGE_DAYS.find((d) => `${d}` === value);
                  if (picked) onDaysChange(picked);
                }}
                showLabels
              />
              {hasVisits ? (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => setShowCode((shown) => !shown)}
                  aria-expanded={showCode}
                >
                  <Code />
                  Tracking code
                </Button>
              ) : null}
            </>
          }
        />
        <p className="text-sm text-muted-foreground">
          Who came to your website, where from, what they did and where they
          went.
        </p>
        {summaryQuery.isPending ? (
          <DashboardSkeleton />
        ) : summaryQuery.isError && !summary ? (
          <QueryError
            error={summaryQuery.error}
            fallback="We couldn't load your analytics."
            onRetry={() => void summaryQuery.refetch()}
            isRetrying={summaryQuery.isFetching}
          />
        ) : !hasVisits ? (
          <SetupState
            projectId={projectId}
            days={days}
            onCheckAgain={() => void summaryQuery.refetch()}
            isChecking={summaryQuery.isFetching}
          />
        ) : (
          <>
            {summaryQuery.isError ? (
              <QueryError
                error={summaryQuery.error}
                fallback="Showing the last loaded analytics. Refresh failed."
                onRetry={() => void summaryQuery.refetch()}
                isRetrying={summaryQuery.isFetching}
              />
            ) : null}
            <TrackingProblemCard
              summary={summary}
              onOpenTracking={() => setShowCode(true)}
            />
            {showCode ? (
              <TrackingCodeCard key={projectId} projectId={projectId} />
            ) : null}
            {trackingProblem(summary) ? null : (
              <Report summary={summary} projectId={projectId} days={days} />
            )}
          </>
        )}
      </div>
    </div>
  );
}

export function SetupState({
  projectId,
  days,
  onCheckAgain,
  isChecking,
}: {
  projectId: string;
  days: RangeDays;
  onCheckAgain: () => void;
  isChecking: boolean;
}) {
  // The page switches to the report once a visit arrives, so a finished
  // check that leaves this screen up found none: say so.
  const [checkedAt, setCheckedAt] = useState<Date | null>(null);
  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">
        No visits recorded in the last {days} days. Add this code to your
        website once, then open your site: visits show here within a minute.
        This is separate from Google Analytics, which has its own tab under
        Google Search.
      </p>
      <TrackingCodeCard key={projectId} projectId={projectId} />
      <Button
        variant="outline"
        onClick={() => {
          onCheckAgain();
          setCheckedAt(new Date());
        }}
        disabled={isChecking}
      >
        {isChecking ? "Checking…" : "I've installed it, check again"}
      </Button>
      {checkedAt && !isChecking ? (
        <p role="status" className="text-sm text-muted-foreground">
          Still no visits at{" "}
          {checkedAt.toLocaleTimeString([], {
            hour: "2-digit",
            minute: "2-digit",
          })}
          . Open your site in a new tab, wait a minute, then check again.
        </p>
      ) : null}
    </div>
  );
}

/**
 * The report, one page, in the order an owner asks: how many came, where
 * from, why (the page that brought them in), what they did, where they went.
 * A list with nothing in it is not shown.
 */
function Report({
  summary,
  projectId,
  days,
}: {
  summary: AnalyticsSummary;
  projectId: string;
  days: RangeDays;
}) {
  const range = rangeForDays(days, new Date());
  const actions = mergeEvents(summary.events);
  return (
    <>
      <AnalyticsOverview
        summary={summary}
        days={days}
        onPickLeads={() =>
          document
            .getElementById(LEAD_ACTIONS_ID)
            ?.scrollIntoView({ behavior: "smooth" })
        }
      />
      <TrafficChartCard series={summary.series} />

      <Section title="Where they came from">
        <LeadSourcesCard summary={summary} />
        <AiVisitorsCard summary={summary} />
        {summary.referrers.length > 0 ? (
          <CountListCard
            title="Websites that sent visitors"
            unit="Visitors"
            emptyTitle=""
            rows={summary.referrers.map((row) => ({
              key: row.host,
              label: row.host,
              count: row.visitors,
            }))}
          />
        ) : null}
        {summary.campaigns.length > 0 ? (
          <CountListCard
            title="Campaigns (UTM links)"
            unit="Visits"
            emptyTitle=""
            rows={summary.campaigns.map((row) => ({
              key: [
                row.source,
                row.medium,
                row.campaign,
                row.term,
                row.content,
              ].join("\u0000"),
              label: [
                row.campaign || row.source || "Tagged link",
                row.medium,
                row.term,
              ]
                .filter(Boolean)
                .join(" · "),
              count: row.sessions,
            }))}
          />
        ) : null}
      </Section>

      <Section title="Why they came">
        {summary.entries.length > 0 ? (
          <CountListCard
            title="Pages that brought them in"
            unit="Visits"
            emptyTitle=""
            rows={summary.entries.map((row) => pathRow(row, row.sessions))}
          />
        ) : null}
        <CountriesCard projectId={projectId} range={range} />
      </Section>

      <Section title="What they did">
        {summary.topPages.length > 0 ? (
          <CountListCard
            title="Pages they read"
            unit="Views"
            emptyTitle=""
            rows={summary.topPages.map((row) => pathRow(row, row.pageviews))}
          />
        ) : null}
        {actions.length > 0 ? (
          <CountListCard
            title="Actions they took"
            unit="Times"
            emptyTitle=""
            rows={actions.map((row) => ({
              key: row.name,
              label: actionLabel(row.name),
              count: row.count,
            }))}
          />
        ) : null}
        <LeadPagesCard summary={summary} />
      </Section>

      <Section title="Where they went">
        <ClickDestinationsCard projectId={projectId} range={range} />
        {summary.exits.length > 0 ? (
          <CountListCard
            title="Last page before leaving"
            unit="Visits"
            emptyTitle=""
            rows={summary.exits.map((row) => pathRow(row, row.sessions))}
          />
        ) : null}
        {summary.devices.length > 0 ? (
          <CountListCard
            title="Their devices"
            unit="Visitors"
            emptyTitle=""
            rows={deviceRows(summary.devices)}
          />
        ) : null}
      </Section>

      <LeadActionsCard projectId={projectId} events={summary.events} />
    </>
  );
}

/** A page as a list row: its path, average time on it, and a count. */
function pathRow(
  row: { path: string; avgEngagementMs: number },
  count: number,
) {
  return {
    key: row.path,
    label: `${displayPath(row.path)} · ${formatDuration(row.avgEngagementMs)} avg`,
    count,
  };
}

/** One question's heading and its cards, two to a row on wide screens. */
function Section({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
  return (
    <section className="space-y-3">
      <h2 className="font-serif text-2xl">{title}</h2>
      <div className="grid gap-6 lg:grid-cols-2">{children}</div>
    </section>
  );
}

function DashboardSkeleton() {
  return (
    <div className="space-y-6" aria-busy>
      <SkeletonStatGrid count={5} className="md:grid-cols-3 xl:grid-cols-5" />
      <div className="grid gap-6 lg:grid-cols-3">
        <Skeleton className="h-80 lg:col-span-2" />
        <Skeleton className="h-80" />
      </div>
      <div className="grid gap-6 lg:grid-cols-2">
        {Array.from({ length: 4 }, (_, index) => (
          <Skeleton key={index} className="h-56" />
        ))}
      </div>
    </div>
  );
}
