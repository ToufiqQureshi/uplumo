import { CardShell } from "@/client/components/CardShell";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { Area, AreaChart, XAxis, YAxis } from "recharts";
import {
  moreDetailsClass,
  StatGridSkeleton,
} from "@/client/features/dashboard/cardParts";
import { StatTile } from "@/client/components/StatTile";
import { Ga4ConnectCard } from "@/client/features/dashboard/Ga4ConnectCard";
import {
  GA4_DISCONNECTED_CODES,
  ga4OverviewQueryOptions,
} from "@/client/features/ga4-analytics/ga4Api";
import {
  audienceSplit,
  fillTrend,
  tileDelta,
} from "@/client/features/ga4-analytics/ga4Insights";
import { ApiError } from "@/client/lib/uplumoApi";
import { Skeleton } from "@/client/components/ui/skeleton";
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from "@/client/components/ui/chart";

const chartConfig = {
  activeUsers: { label: "Visitors", color: "var(--color-primary)" },
} satisfies ChartConfig;

const countFormat = new Intl.NumberFormat(undefined, {
  maximumFractionDigits: 0,
});
const count = (value: number | null | undefined) =>
  value == null ? "—" : countFormat.format(value);

function dayLabel(date: string): string {
  return new Date(`${date}T00:00:00Z`).toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
    timeZone: "UTC",
  });
}

/** A glance at the whole site from Google Analytics for the last 28 days.
 *  It shares its query with the Analytics tab, so opening the tab costs no
 *  second read. */
export function Ga4Card({
  projectId,
  connected,
}: {
  projectId: string;
  connected: boolean;
}) {
  const query = useQuery({
    ...ga4OverviewQueryOptions(projectId, {}),
    enabled: connected,
  });
  const overview = query.data;
  const disconnected =
    query.error instanceof ApiError &&
    GA4_DISCONNECTED_CODES.includes(query.error.code);

  if (!connected || disconnected) {
    return <Ga4ConnectCard projectId={projectId} connected={connected} />;
  }

  const t = overview?.totals;
  const p = overview?.previousTotals;
  const split = overview ? audienceSplit(overview) : null;
  return (
    <CardShell
      title="Website visitors"
      stamp="Google Analytics · last 28 days"
      action={
        <Link
          to="/p/$projectId/search-performance"
          params={{ projectId }}
          search={{ view: "ga4" }}
          className={moreDetailsClass}
        >
          Open Analytics
        </Link>
      }
    >
      {query.isError ? (
        <p className="text-sm text-muted-foreground">
          Couldn&rsquo;t load Google Analytics data. Try again shortly.
        </p>
      ) : !overview || !t || !p ? (
        <div className="space-y-3" aria-busy>
          <StatGridSkeleton tileClassName="h-16" />
          <Skeleton className="h-24" />
        </div>
      ) : !t.totalUsers ? (
        <p className="text-sm text-muted-foreground">
          No visitors recorded in the last 28 days yet.
        </p>
      ) : (
        <div className="space-y-4">
          <div className="grid grid-cols-2 gap-3">
            <StatTile
              label="Visitors"
              value={count(t.totalUsers)}
              delta={tileDelta(t.totalUsers, p.totalUsers, p.totalUsers)}
              hint={
                split && split.total > 0
                  ? `${count(split.newUsers)} new · ${count(split.returning)} returning`
                  : undefined
              }
            />
            <StatTile
              label="Visits"
              value={count(t.sessions)}
              delta={tileDelta(t.sessions, p.sessions, p.sessions)}
            />
            <StatTile
              label="Bounce rate"
              value={
                t.bounceRate == null
                  ? "—"
                  : `${(t.bounceRate * 100).toFixed(1)}%`
              }
              delta={tileDelta(t.bounceRate, p.bounceRate, p.sessions)}
              deltaUnit="points"
              lowerIsBetter
            />
            <StatTile
              label="Key events"
              value={count(t.keyEvents)}
              delta={tileDelta(t.keyEvents, p.keyEvents, p.keyEvents)}
            />
          </div>
          <ChartContainer config={chartConfig} className="h-24">
            <AreaChart
              data={fillTrend(overview)}
              margin={{ top: 4, right: 0, bottom: 0, left: 0 }}
            >
              <XAxis dataKey="date" hide />
              <YAxis hide domain={[0, "auto"]} />
              <ChartTooltip
                content={
                  <ChartTooltipContent
                    labelFormatter={(label: unknown) =>
                      typeof label === "string" ? dayLabel(label) : ""
                    }
                    valueFormatter={(value) => count(Number(value))}
                  />
                }
              />
              <Area
                type="monotone"
                dataKey="activeUsers"
                stroke="var(--color-activeUsers)"
                strokeWidth={2}
                fill="var(--color-activeUsers)"
                fillOpacity={0.08}
              />
            </AreaChart>
          </ChartContainer>
        </div>
      )}
    </CardShell>
  );
}
