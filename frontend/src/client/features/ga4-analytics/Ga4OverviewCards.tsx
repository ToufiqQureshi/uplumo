import { useState } from "react";
import { Line, LineChart } from "recharts";
import { MousePointerClick, UserPlus, Users } from "lucide-react";
import {
  ChartGrid,
  ChartXAxis,
  ChartYAxis,
} from "@/client/components/ChartAxes";
import { SegmentedToggle } from "@/client/components/SegmentedToggle";
import { StatTile } from "@/client/components/StatTile";
import {
  Card,
  CardAction,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/client/components/ui/card";
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from "@/client/components/ui/chart";
import type { Ga4Overview } from "./ga4Api";
import { formatDuration, formatMetric } from "./ga4Fields";
import { audienceSplit, fillTrend, findProblemPages, num } from "./ga4Insights";

const countFormat = new Intl.NumberFormat(undefined, {
  maximumFractionDigits: 0,
});
const count = (value: number | null | undefined) =>
  value == null ? "—" : countFormat.format(value);
const percent = (value: number | null | undefined) =>
  value == null ? "—" : `${(value * 100).toFixed(1)}%`;

/** The Analytics (GA4) view of the Google Search page: what happened on the
 *  whole site, why, and a report builder for everything else GA4 holds. */

export function Totals({ overview }: { overview: Ga4Overview }) {
  const { totals: t, previousTotals: p, range } = overview;
  const split = audienceSplit(overview);
  const tiles = [
    {
      label: "Visitors",
      value: count(t.totalUsers),
      delta: { current: t.totalUsers, previous: p.totalUsers },
      hint:
        split.total > 0
          ? `${count(split.newUsers)} new · ${count(split.returning)} returning`
          : undefined,
    },
    {
      label: "New visitors",
      value: count(t.newUsers),
      delta: { current: t.newUsers, previous: p.newUsers },
    },
    {
      label: "Visits",
      value: count(t.sessions),
      delta: { current: t.sessions, previous: p.sessions },
      hint: `${count(t.screenPageViews)} page views`,
    },
    {
      label: "Bounce rate",
      value: percent(t.bounceRate),
      delta: { current: t.bounceRate, previous: p.bounceRate },
      lowerIsBetter: true,
      hint: "Visits that left without engaging",
    },
    {
      label: "Avg. visit time",
      value:
        t.averageSessionDuration == null
          ? "—"
          : formatDuration(t.averageSessionDuration),
      delta: {
        current: t.averageSessionDuration,
        previous: p.averageSessionDuration,
      },
    },
    {
      label: "Key events",
      value: count(t.keyEvents),
      delta: { current: t.keyEvents, previous: p.keyEvents },
      hint: "Sign-ups, leads or sales you marked in GA4",
    },
  ];
  if (t.totalRevenue) {
    tiles.push({
      label: "Revenue",
      value: formatMetric(
        t.totalRevenue,
        "totalRevenue",
        "TYPE_CURRENCY",
        range.currency,
      ),
      delta: { current: t.totalRevenue, previous: p.totalRevenue },
    });
  }
  return (
    <div className="grid grid-cols-2 gap-x-4 gap-y-6 rounded-xl border bg-card p-4 md:grid-cols-3 xl:grid-cols-6">
      {tiles.map((tile) => (
        <StatTile key={tile.label} {...tile} />
      ))}
    </div>
  );
}

const TREND_METRICS = [
  { value: "activeUsers", label: "Visitors", icon: <Users /> },
  { value: "newUsers", label: "New visitors", icon: <UserPlus /> },
  { value: "sessions", label: "Visits", icon: <MousePointerClick /> },
] as const;
type TrendMetric = (typeof TREND_METRICS)[number]["value"];
const TREND_CONFIG = {
  activeUsers: { label: "Visitors", color: "var(--chart-1)" },
  newUsers: { label: "New visitors", color: "var(--chart-2)" },
  sessions: { label: "Visits", color: "var(--chart-3)" },
} satisfies ChartConfig;

function dayLabel(value: string): string {
  return new Date(`${value}T00:00:00Z`).toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
    timeZone: "UTC",
  });
}

/** Every day of the period, with 0 for days Google returned no row. */
export function Trend({ overview }: { overview: Ga4Overview }) {
  const [metric, setMetric] = useState<TrendMetric>("activeUsers");
  return (
    <Card className="gap-0">
      <CardHeader className="flex-row items-center justify-between border-b py-3">
        <CardTitle>Day by day</CardTitle>
        <CardAction>
          <SegmentedToggle
            items={[...TREND_METRICS]}
            value={metric}
            onChange={setMetric}
            showLabels
          />
        </CardAction>
      </CardHeader>
      <CardContent className="pt-4">
        <ChartContainer config={TREND_CONFIG} className="h-56">
          <LineChart
            data={fillTrend(overview)}
            margin={{ top: 8, right: 8, left: 0 }}
          >
            <ChartGrid />
            <ChartXAxis dataKey="date" tickFormatter={dayLabel} />
            <ChartYAxis allowDecimals={false} tickFormatter={count} />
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
            <Line
              type="monotone"
              dataKey={metric}
              stroke={`var(--color-${metric})`}
              strokeWidth={2}
              dot={false}
            />
          </LineChart>
        </ChartContainer>
      </CardContent>
    </Card>
  );
}

function ShareBar({ share }: { share: number }) {
  return (
    <div className="h-1.5 w-full rounded-full bg-muted">
      <div
        className="h-1.5 rounded-full bg-primary"
        style={{ width: `${Math.min(100, Math.max(0, share * 100))}%` }}
      />
    </div>
  );
}

export function ChannelsCard({ overview }: { overview: Ga4Overview }) {
  const sessions = overview.totals.sessions ?? 0;
  const rows = overview.channels.filter((row) => Number(row.sessions) > 0);
  if (!rows.length || !sessions) return null;
  return (
    <Card>
      <CardHeader>
        <CardTitle>Where visitors come from</CardTitle>
      </CardHeader>
      <CardContent className="space-y-3">
        {rows.slice(0, 8).map((row) => {
          const share = Number(row.sessions) / sessions;
          return (
            <div
              key={String(row.sessionDefaultChannelGroup)}
              className="space-y-1"
            >
              <div className="flex justify-between gap-2 text-sm">
                <span className="truncate">
                  {String(row.sessionDefaultChannelGroup)}
                </span>
                <span className="shrink-0 text-muted-foreground tabular-nums">
                  {count(Number(row.sessions))} visits ·{" "}
                  {(share * 100).toFixed(0)}% · bounce{" "}
                  {percent(num(row, "bounceRate"))}
                </span>
              </div>
              <ShareBar share={share} />
            </div>
          );
        })}
      </CardContent>
    </Card>
  );
}

export function AudienceCard({ overview }: { overview: Ga4Overview }) {
  const split = audienceSplit(overview);
  if (!split.total) return null;
  const rows = overview.audience.filter(
    (row) => row.newVsReturning === "new" || row.newVsReturning === "returning",
  );
  return (
    <Card>
      <CardHeader>
        <CardTitle>New vs returning visitors</CardTitle>
      </CardHeader>
      <CardContent className="space-y-4">
        {rows.map((row) => {
          const users = Number(row.activeUsers ?? 0);
          const label = row.newVsReturning === "new" ? "New" : "Returning";
          return (
            <div key={label} className="space-y-1">
              <div className="flex justify-between gap-2 text-sm">
                <span>
                  {label}: <strong>{count(users)}</strong> (
                  {((users / split.total) * 100).toFixed(0)}%)
                </span>
                <span className="text-muted-foreground tabular-nums">
                  engaged {percent(num(row, "engagementRate"))} · key events{" "}
                  {count(num(row, "keyEvents"))}
                </span>
              </div>
              <ShareBar share={users / split.total} />
            </div>
          );
        })}
      </CardContent>
    </Card>
  );
}

export function ProblemPagesCard({ overview }: { overview: Ga4Overview }) {
  const problems = findProblemPages(overview);
  if (!problems.length) return null;
  return (
    <Card>
      <CardHeader>
        <CardTitle>Pages that need attention</CardTitle>
        <p className="text-xs text-muted-foreground">
          Landing pages with real traffic that lose visitors much faster than
          the rest of your site.
        </p>
      </CardHeader>
      <CardContent>
        <ul className="divide-y">
          {problems.map((problem) => (
            <li key={problem.page} className="space-y-0.5 py-2 text-sm">
              <div className="flex justify-between gap-2">
                <span className="truncate font-medium">{problem.page}</span>
                <span className="shrink-0 text-muted-foreground tabular-nums">
                  {count(problem.sessions)} visits
                </span>
              </div>
              <p className="text-muted-foreground">
                {problem.reasons.join("; ")}
              </p>
            </li>
          ))}
        </ul>
      </CardContent>
    </Card>
  );
}
