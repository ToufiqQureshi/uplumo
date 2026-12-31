import { ComparedPeriods } from "@/client/components/ComparedPeriods";
import { Card } from "@/client/components/ui/card";
import { formatDateRange } from "@/client/lib/dateWindows";
import {
  formatCount,
  formatCtr,
  formatPosition,
  type Report,
} from "@/client/features/search-performance/SearchPerformanceColumns";

type Delta = { text: string; improved: boolean } | null;

export function percentDelta(current: number, previous: number): Delta {
  if (previous <= 0) return null;
  const change = (current - previous) / previous;
  const pct = (change * 100).toFixed(1);
  return { text: `${change >= 0 ? "+" : ""}${pct}%`, improved: change >= 0 };
}

/** Position falls as rankings improve, so the delta is inverted. */
function positionDelta(current: number, previous: number): Delta {
  if (previous <= 0 || current <= 0) return null;
  const change = previous - current;
  return {
    text: `${change >= 0 ? "+" : ""}${change.toFixed(1)}`,
    improved: change >= 0,
  };
}

export function SearchPerformanceTotals({
  report,
  hasPosition,
}: {
  report: Report;
  hasPosition: boolean;
}) {
  const { totals, prevTotals, range } = report;
  const now = formatDateRange(range);
  const earlier = range.comparisonAvailable
    ? formatDateRange({
        startDate: range.prevStartDate,
        endDate: range.prevEndDate,
      })
    : null;
  // A rate or position over zero impressions says nothing: no earlier data.
  const noSearches = prevTotals.impressions === 0;
  const deltaTitle = `vs ${earlier}`;
  const compare = (value: string | null) =>
    earlier === null
      ? undefined
      : { period: now, earlierValue: value, earlierPeriod: earlier };
  const getDelta = (current: number, previous: number) =>
    range.comparisonAvailable ? percentDelta(current, previous) : null;
  const position = range.comparisonAvailable
    ? positionDelta(totals.position, prevTotals.position)
    : null;

  return (
    <>
      <div
        className={`grid grid-cols-2 gap-3 ${hasPosition ? "lg:grid-cols-4" : "lg:grid-cols-3"}`}
      >
        <TotalCard
          label="Clicks from Google"
          value={formatCount(totals.clicks)}
          delta={getDelta(totals.clicks, prevTotals.clicks)}
          deltaTitle={deltaTitle}
          color="var(--chart-1)"
          compare={compare(formatCount(prevTotals.clicks))}
        />
        <TotalCard
          label="Times shown on Google"
          value={formatCount(totals.impressions)}
          delta={getDelta(totals.impressions, prevTotals.impressions)}
          deltaTitle={deltaTitle}
          color="var(--chart-2)"
          compare={compare(formatCount(prevTotals.impressions))}
        />
        <TotalCard
          label="Share of views that got a click"
          value={formatCtr(totals.ctr)}
          delta={getDelta(totals.ctr, prevTotals.ctr)}
          deltaTitle={deltaTitle}
          compare={compare(noSearches ? null : formatCtr(prevTotals.ctr))}
        />
        {hasPosition ? (
          <TotalCard
            label="Average place in results"
            value={formatPosition(totals.position)}
            delta={position}
            deltaTitle={deltaTitle}
            compare={compare(
              noSearches ? null : formatPosition(prevTotals.position),
            )}
          />
        ) : null}
      </div>
      {!range.comparisonAvailable ? (
        <p className="text-xs text-muted-foreground" role="status">
          Google has no comparison data for those dates. Pick more recent dates
          to compare.
        </p>
      ) : null}
    </>
  );
}

function TotalCard({
  label,
  value,
  delta,
  deltaTitle,
  color,
  compare,
}: {
  label: string;
  value: string;
  delta: Delta;
  deltaTitle: string;
  /** The chart line colour this metric has, for the marks. */
  color?: string;
  compare?: {
    period: string;
    earlierValue: string | null;
    earlierPeriod: string;
  };
}) {
  return (
    <Card className="gap-0 p-4">
      <div className="text-xs uppercase tracking-wide text-muted-foreground">
        {label}
      </div>
      <div className="mt-1 flex items-baseline gap-2">
        <span className="text-2xl font-semibold">{value}</span>
        {delta ? (
          <span
            className={`text-xs ${delta.improved ? "text-success" : "text-destructive"}`}
            title={deltaTitle}
          >
            {delta.text}
          </span>
        ) : null}
      </div>
      {compare ? <ComparedPeriods {...compare} color={color} /> : null}
    </Card>
  );
}
