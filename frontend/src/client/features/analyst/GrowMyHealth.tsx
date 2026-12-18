import { useNavigate } from "@tanstack/react-router";
import { ArrowRight } from "lucide-react";
import { Bar, BarChart } from "recharts";
import {
  ChartGrid,
  ChartXAxis,
  ChartYAxis,
} from "@/client/components/ChartAxes";
import { Button } from "@/client/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/client/components/ui/card";
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from "@/client/components/ui/chart";
import { formatCount } from "./analystApi";
import type { Report } from "./growmyAgentApi";
import { shortDate } from "./growmyView";

const trendConfig = {
  clicks: { label: "Clicks", color: "var(--chart-1)" },
} satisfies ChartConfig;

/** "Nov 9" from "2026-11-09". */
function day(date: string) {
  return new Date(`${date}T00:00:00Z`).toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
    timeZone: "UTC",
  });
}

/**
 * The data behind the report: daily Google clicks and the site audit it
 * read. Titled by what it shows; one part takes the full width.
 */
export function Health({
  projectId,
  report,
}: {
  projectId: string;
  report: Report;
}) {
  const navigate = useNavigate();
  const audit = report.audit;
  const trend = report.trend.length >= 2;
  if (!trend && !audit) return null;
  const both = trend && audit;
  return (
    <Card>
      <CardHeader>
        <CardTitle>
          {both
            ? "Website health"
            : trend
              ? "Google clicks per day"
              : "Site audit"}
        </CardTitle>
        <CardDescription>
          From the data GrowMy read for this report.
        </CardDescription>
      </CardHeader>
      <CardContent className={both ? "grid gap-6 md:grid-cols-2" : ""}>
        {trend ? (
          <div className="min-w-0 space-y-2">
            {both ? (
              <h3 className="text-sm font-medium">Google clicks per day</h3>
            ) : null}
            <ChartContainer config={trendConfig} className="h-48 w-full">
              <BarChart
                data={report.trend}
                margin={{ top: 8, right: 8, left: 0, bottom: 0 }}
              >
                <ChartGrid />
                <ChartXAxis dataKey="date" tickFormatter={day} />
                <ChartYAxis allowDecimals={false} />
                <ChartTooltip
                  content={
                    <ChartTooltipContent
                      labelFormatter={(label: unknown) =>
                        typeof label === "string" ? day(label) : ""
                      }
                    />
                  }
                />
                <Bar
                  dataKey="clicks"
                  fill="var(--color-clicks)"
                  radius={[3, 3, 0, 0]}
                />
              </BarChart>
            </ChartContainer>
          </div>
        ) : null}
        {audit ? (
          <div className="min-w-0 space-y-3">
            <h3 className="text-sm font-medium">
              Site audit, {shortDate(audit.completedAt)}:{" "}
              {formatCount(audit.pages)} pages, {formatCount(audit.critical)}{" "}
              critical
            </h3>
            {audit.issues.length > 0 ? (
              // A list, not a chart: issue names are long and must be read.
              <ul className="divide-y rounded-md border text-sm">
                {audit.issues.slice(0, 6).map((issue) => (
                  <li
                    key={issue.title}
                    className="flex items-center justify-between gap-3 px-3 py-2"
                  >
                    <span className="flex min-w-0 items-center gap-2">
                      <span
                        aria-hidden
                        className={
                          issue.severity === "critical"
                            ? "size-2 shrink-0 rounded-full bg-destructive"
                            : "size-2 shrink-0 rounded-full bg-muted-foreground/50"
                        }
                      />
                      <span className="truncate" title={issue.title}>
                        {issue.title}
                      </span>
                    </span>
                    <span className="shrink-0 font-mono text-xs text-muted-foreground tabular-nums">
                      {formatCount(issue.pages)} page
                      {issue.pages === 1 ? "" : "s"}
                    </span>
                  </li>
                ))}
              </ul>
            ) : (
              <p className="text-sm text-muted-foreground">No issues found.</p>
            )}
            <Button
              size="sm"
              variant="outline"
              onClick={() =>
                void navigate({
                  to: "/p/$projectId/audit",
                  params: { projectId },
                })
              }
            >
              Open Site Audit <ArrowRight className="size-4" aria-hidden />
            </Button>
          </div>
        ) : null}
      </CardContent>
    </Card>
  );
}
