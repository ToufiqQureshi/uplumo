import { useState } from "react";
import { Eye, MousePointerClick } from "lucide-react";
import { Line, LineChart } from "recharts";
import { z } from "zod";
import {
  addDays,
  daysBetween,
  formatDateRange,
} from "@/client/lib/dateWindows";
import {
  ChartGrid,
  ChartXAxis,
  ChartYAxis,
} from "@/client/components/ChartAxes";
import { SegmentedToggle } from "@/client/components/SegmentedToggle";
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from "@/client/components/ui/chart";
import {
  Card,
  CardAction,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/client/components/ui/card";
import { formatCount } from "@/client/features/search-performance/SearchPerformanceColumns";
import type { Report } from "@/client/features/search-performance/SearchPerformanceColumns";

const METRICS = [
  { value: "clicks", label: "Clicks", icon: <MousePointerClick /> },
  { value: "impressions", label: "Times shown", icon: <Eye /> },
] as const;
type Metric = (typeof METRICS)[number]["value"];
const CONFIG = {
  clicks: { label: "Clicks", color: "var(--chart-1)" },
  impressions: { label: "Times shown", color: "var(--chart-2)" },
} satisfies ChartConfig;

const earlierDay = z.object({ earlierDate: z.string() });

type Day = { date: string; clicks: number; impressions: number };

/** The chart's rows: each day of the period, with the same day of the
 *  earlier window (the first day against the first day) when it has data. */
export function trendRows(
  report: Pick<Report, "daily" | "prevDaily" | "range">,
  metric: Metric,
) {
  const { range } = report;
  const earlier = new Map<string, Day>(
    report.prevDaily.map((row) => [row.date, row]),
  );
  return report.daily.map((row) => {
    const paired = range.comparisonAvailable
      ? earlier.get(
          addDays(range.prevStartDate, daysBetween(range.startDate, row.date)),
        )
      : undefined;
    return {
      date: row.date,
      clicks: row.clicks,
      impressions: row.impressions,
      earlier: paired?.[metric],
      earlierDate: paired?.date,
    };
  });
}

function formatDay(date: string): string {
  return new Date(`${date}T00:00:00Z`).toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
    year: "numeric",
    timeZone: "UTC",
  });
}

export function SearchPerformanceTrend({ report }: { report: Report }) {
  const [metric, setMetric] = useState<Metric>("clicks");
  const rows = trendRows(report, metric);
  const compared = rows.some((row) => row.earlier !== undefined);
  const config: ChartConfig = {
    ...CONFIG,
    // The earlier window is drawn dashed in the same colour as its metric.
    earlier: { label: "Earlier period", color: CONFIG[metric].color },
  };
  return (
    <Card className="gap-0">
      <CardHeader className="flex-row items-center justify-between border-b py-3">
        <div>
          <CardTitle>Google Search by day</CardTitle>
          <p className="mt-1 text-xs text-muted-foreground">
            {formatDateRange(report.range)}
          </p>
        </div>
        <CardAction>
          <SegmentedToggle
            items={[...METRICS]}
            value={metric}
            onChange={setMetric}
            showLabels
          />
        </CardAction>
      </CardHeader>
      <CardContent className="pt-4">
        {compared ? (
          <p className="mb-3 text-xs text-muted-foreground">
            Dashed line shows{" "}
            {formatDateRange({
              startDate: report.range.prevStartDate,
              endDate: report.range.prevEndDate,
            })}
            .
          </p>
        ) : null}
        {report.daily.length ? (
          <ChartContainer config={config} className="h-56">
            <LineChart data={rows} margin={{ top: 8, right: 8, left: 0 }}>
              <ChartGrid />
              <ChartXAxis dataKey="date" tickFormatter={formatDay} />
              <ChartYAxis allowDecimals={false} tickFormatter={formatCount} />
              <ChartTooltip
                content={
                  <ChartTooltipContent
                    labelFormatter={(label: unknown, payload) => {
                      if (typeof label !== "string") return "";
                      const earlier = earlierDay.safeParse(
                        payload?.[0]?.payload,
                      );
                      return earlier.success
                        ? `${formatDay(label)} (earlier: ${formatDay(earlier.data.earlierDate)})`
                        : formatDay(label);
                    }}
                    valueFormatter={(value) => formatCount(Number(value))}
                  />
                }
              />
              <Line
                type="monotone"
                dataKey={metric}
                stroke={`var(--color-${metric})`}
                strokeWidth={2}
                dot={false}
                activeDot={{ r: 4 }}
                isAnimationActive={false}
              />
              {compared ? (
                <Line
                  type="monotone"
                  dataKey="earlier"
                  stroke="var(--color-earlier)"
                  strokeWidth={2}
                  strokeDasharray="5 4"
                  dot={false}
                  activeDot={{ r: 4 }}
                  connectNulls={false}
                  isAnimationActive={false}
                />
              ) : null}
            </LineChart>
          </ChartContainer>
        ) : (
          <p className="py-10 text-center text-sm text-muted-foreground">
            No daily search data for this range.
          </p>
        )}
      </CardContent>
    </Card>
  );
}
