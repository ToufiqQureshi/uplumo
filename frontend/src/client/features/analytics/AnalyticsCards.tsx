import { Area, AreaChart } from "recharts";
import {
  ChartGrid,
  ChartXAxis,
  ChartYAxis,
} from "@/client/components/ChartAxes";
import { CardShell } from "@/client/components/CardShell";
import { EmptyState } from "@/client/components/EmptyState";
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from "@/client/components/ui/chart";
import { formatCount } from "@/client/features/search-performance/SearchPerformanceColumns";
import type { AnalyticsSummary } from "./analyticsApi";
import { DEVICE_LABELS } from "./presentation";

const trafficChartConfig = {
  visitors: { label: "Visitors", color: "var(--chart-1)" },
} satisfies ChartConfig;

function formatDay(date: string): string {
  // The API's days are UTC: format in UTC so a day never shifts by one.
  return new Date(`${date}T00:00:00Z`).toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
    timeZone: "UTC",
  });
}

export function TrafficChartCard({
  series,
}: {
  series: AnalyticsSummary["series"];
}) {
  return (
    <CardShell title="Visitors over time">
      <ChartContainer config={trafficChartConfig} className="h-64">
        <AreaChart data={series} margin={{ top: 8, right: 8, left: 0 }}>
          <ChartGrid />
          <ChartXAxis dataKey="date" tickFormatter={formatDay} />
          <ChartYAxis allowDecimals={false} tickFormatter={formatCount} />
          <ChartTooltip
            content={
              <ChartTooltipContent
                labelFormatter={(label: unknown) =>
                  typeof label === "string" ? formatDay(label) : ""
                }
                valueFormatter={(value) => formatCount(Number(value))}
              />
            }
          />
          <Area
            type="monotone"
            dataKey="visitors"
            stroke="var(--color-visitors)"
            strokeWidth={2}
            fill="var(--color-visitors)"
            fillOpacity={0.08}
          />
        </AreaChart>
      </ChartContainer>
    </CardShell>
  );
}

/** A two-column list: a name and a count, for pages, referrers and devices. */
export function CountListCard({
  title,
  unit,
  rows,
  emptyTitle,
}: {
  title: string;
  unit: string;
  rows: { key: string; label: string; count: number }[];
  emptyTitle: string;
}) {
  return (
    <CardShell title={title}>
      {rows.length === 0 ? (
        <EmptyState variant="plain" size="sm" title={emptyTitle} />
      ) : (
        <table className="w-full text-sm">
          <thead className="sr-only">
            <tr>
              <th>Name</th>
              <th>{unit}</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr
                key={row.key}
                className="border-b border-border last:border-0"
              >
                <td className="max-w-0 truncate py-2 pr-3" title={row.label}>
                  {row.label}
                </td>
                <td className="py-2 text-right tabular-nums">
                  {formatCount(row.count)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </CardShell>
  );
}

export function deviceRows(devices: AnalyticsSummary["devices"]) {
  return devices.map((row) => ({
    key: row.device,
    label: DEVICE_LABELS[row.device],
    count: row.visitors,
  }));
}
