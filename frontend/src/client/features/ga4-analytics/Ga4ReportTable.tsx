import { ArrowDown, ArrowUp } from "lucide-react";
import { cn } from "cn";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/client/components/ui/table";
import type { Ga4Field, Ga4Report } from "./ga4Api";
import {
  fieldLabel,
  fieldType,
  formatDimension,
  formatMetric,
  lowerIsBetter,
} from "./ga4Fields";
import { change } from "./ga4Insights";
import { analyseReport, comparable, volumeMetric } from "./ga4ReportInsights";
import { InsightsCard } from "./Ga4InsightsCard";

/** Rows per page of an Explore report. */
export const PAGE_SIZE = 50;

export function ReportResult({
  report,
  fields,
  filtered,
  sort,
  onSort,
  onPage,
}: {
  report: Ga4Report;
  /** The report has a row filter, so its totals are not the whole site. */
  filtered: boolean;
  fields: { dimensions: Ga4Field[]; metrics: Ga4Field[] } | undefined;
  sort: { orderBy?: string; ascending: boolean };
  onSort: (name: string) => void;
  onPage: (offset: number) => void;
}) {
  const metricFields = fields?.metrics;
  const currency = report.range.currency;
  const { insights, flaggedRows } = analyseReport(report, metricFields);
  const fmt = (value: number | null | undefined, name: string) =>
    formatMetric(value, name, fieldType(metricFields, name), currency);
  const sortedBy = sort.orderBy ?? report.metrics[0];
  const volume = volumeMetric(report, metricFields);
  // Without a counted metric there is no way to tell a tiny row, so changes
  // are shown as they are.
  const trusted = (previous: Record<string, number | null> | null) =>
    !volume || comparable(previous?.[volume]);
  const header = (name: string, label: string, numeric: boolean) => (
    <TableHead key={name} className={cn(numeric && "text-right")}>
      <button
        type="button"
        className="inline-flex items-center gap-1 hover:underline"
        onClick={() => onSort(name)}
      >
        {label}
        {sortedBy === name ? (
          sort.ascending ? (
            <ArrowUp className="size-3" />
          ) : (
            <ArrowDown className="size-3" />
          )
        ) : null}
      </button>
    </TableHead>
  );

  if (report.rows.length === 0) {
    return (
      <p className="rounded-xl border px-4 py-6 text-sm text-muted-foreground">
        Google Analytics has no data for this report in this period.
      </p>
    );
  }
  const end = report.offset + report.rows.length;
  return (
    <div className="space-y-3">
      <InsightsCard insights={insights} title="What stands out" />
      {report.limitedData ? (
        <p className="text-xs text-muted-foreground" role="status">
          Google hid or sampled part of this report, so small rows may be
          missing.
        </p>
      ) : null}
      <div className="overflow-x-auto rounded-xl border">
        <Table>
          <TableHeader>
            <TableRow>
              {report.dimensions.map((name) =>
                header(name, fieldLabel(fields?.dimensions, name), false),
              )}
              {report.metrics.map((name) =>
                header(name, fieldLabel(metricFields, name), true),
              )}
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow className="bg-muted/40 font-medium">
              <TableCell colSpan={report.dimensions.length}>
                {filtered ? "Total of matching rows" : "Whole site"}
              </TableCell>
              {report.metrics.map((name) => (
                <TableCell key={name} className="text-right tabular-nums">
                  {fmt(report.totals[name], name)}
                  {trusted(report.previousTotals) ? (
                    <Change
                      name={name}
                      current={report.totals[name]}
                      previous={report.previousTotals[name]}
                    />
                  ) : null}
                </TableCell>
              ))}
            </TableRow>
            {report.rows.map((row, index) => (
              <TableRow key={JSON.stringify(row.dimensions)}>
                {report.dimensions.map((name, column) => (
                  <TableCell key={name} className="max-w-80 truncate">
                    {formatDimension(name, row.dimensions[name] ?? "")}
                    {column === 0 && flaggedRows.has(index) ? (
                      <Badge size="sm" variant="destructive" className="ml-2">
                        Needs attention
                      </Badge>
                    ) : null}
                  </TableCell>
                ))}
                {report.metrics.map((name) => (
                  <TableCell key={name} className="text-right tabular-nums">
                    {fmt(row.current[name], name)}
                    {trusted(row.previous) ? (
                      <Change
                        name={name}
                        current={row.current[name]}
                        previous={row.previous?.[name]}
                      />
                    ) : null}
                  </TableCell>
                ))}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <div className="flex items-center justify-between text-xs text-muted-foreground">
        <span>
          Rows {report.offset + 1}–{end} of {report.totalRowCount}. Small
          numbers show the change from the previous period, for rows that had
          enough traffic then to compare.
        </span>
        <div className="flex gap-2">
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={report.offset === 0}
            onClick={() => onPage(Math.max(0, report.offset - PAGE_SIZE))}
          >
            Previous
          </Button>
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={end >= report.totalRowCount}
            onClick={() => onPage(end)}
          >
            Next
          </Button>
        </div>
      </div>
    </div>
  );
}

function Change({
  name,
  current,
  previous,
}: {
  name: string;
  current: number | null | undefined;
  previous: number | null | undefined;
}) {
  // Rates are 0-1 fractions: show the move in points, not a percent of a
  // percent.
  const rate = name.endsWith("Rate");
  const value =
    rate && current != null && previous != null
      ? (current - previous) * 100
      : change(current, previous, 1);
  if (value === null || Math.round(value) === 0) return null;
  const good = lowerIsBetter(name) ? value < 0 : value > 0;
  const unit = rate ? " pts" : "%";
  return (
    <span
      className={cn(
        "ml-1.5 text-[11px]",
        good ? "text-success" : "text-destructive",
      )}
    >
      {value > 0 ? "+" : ""}
      {Math.round(value)}
      {unit}
    </span>
  );
}
