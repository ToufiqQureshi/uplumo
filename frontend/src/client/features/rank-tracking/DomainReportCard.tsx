import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Area, AreaChart } from "recharts";
import { toast } from "sonner";
import { MapPin, Sparkles, TrendingDown, TrendingUp } from "lucide-react";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from "@/client/components/ui/chart";
import {
  ChartGrid,
  ChartXAxis,
  ChartYAxis,
} from "@/client/components/ChartAxes";
import { ApiError } from "@/client/lib/uplumoApi";
import { captureClientEvent } from "@/client/lib/posthog";
import { addTrackingKeywords } from "./rankTrackingApi";
import {
  generateDomainReport,
  getDomainReport,
  type DomainReport,
} from "./domainReportApi";
import {
  DROP_ALERT,
  hasNoRankings,
  monthLabel,
  summarizeTrend,
  untrackedKeywords,
} from "./domainReport";

const SHOWN_KEYWORDS = 15;
const TRACK_BATCH = 10;
const chartConfig: ChartConfig = {
  traffic: { label: "Est. monthly visits", color: "#2563eb" },
};

/**
 * DomainReportCard is the Day-1 report: what the domain already ranks for on
 * Google, its 12-month traffic trend and its competitors, bought once on a
 * click and kept 30 days. Hidden where Labs has no data for the market.
 */
export function DomainReportCard({
  projectId,
  configId,
  domain,
  trackedKeywords,
  onKeywordsAdded,
}: {
  projectId: string;
  configId: string;
  domain: string;
  trackedKeywords: ReadonlySet<string>;
  onKeywordsAdded: (result: {
    added: number;
    checkTriggered: boolean;
    checkScheduledSoon: boolean;
  }) => void;
}) {
  const queryClient = useQueryClient();
  const queryKey = ["rankDomainReport", projectId, configId];
  const stateQuery = useQuery({
    queryKey,
    queryFn: () => getDomainReport({ data: { projectId, configId } }),
    // Free read; while another tab is buying, look again shortly.
    refetchInterval: (q) => (q.state.data?.status === "pending" ? 3000 : false),
  });
  const generate = useMutation({
    mutationFn: (maxCostCredits: number) =>
      generateDomainReport({ data: { projectId, configId, maxCostCredits } }),
    retry: false, // Buys three Labs tasks.
    onSuccess: (state) => {
      queryClient.setQueryData(queryKey, state);
      captureClientEvent("rank_tracking:domain_report");
    },
    onError: (error) => {
      toast.error(
        error instanceof ApiError
          ? error.message
          : "The report could not be loaded",
      );
      void queryClient.invalidateQueries({ queryKey });
    },
  });
  const track = useMutation({
    mutationFn: (keywords: string[]) =>
      addTrackingKeywords({ data: { projectId, configId, keywords } }),
    onSuccess: onKeywordsAdded,
    onError: (error) =>
      toast.error(
        error instanceof ApiError
          ? error.message
          : "Keywords could not be added",
      ),
  });

  const state = stateQuery.data;
  if (!state || !state.available) return null;
  const report = state.report;
  const busy = generate.isPending || state.status === "pending";
  const buyLabel = `${report ? "Refresh report" : "Get domain report"} · up to ${state.costCredits} credits`;

  return (
    <div className="px-4 pt-4">
      <div className="space-y-3 rounded-lg border border-border p-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <div className="text-sm font-medium">Domain report</div>
            <div className="text-xs text-muted-foreground">
              {report && state.fetchedAt
                ? `Google estimates for ${domain}, updated ${new Date(state.fetchedAt).toLocaleDateString()}. Refreshes after 30 days.`
                : `What ${domain} already ranks for on Google, its traffic over the last 12 months, and who it competes with.`}
            </div>
          </div>
          {(!report || !state.fresh) && (
            <Button
              size="sm"
              disabled={busy}
              onClick={() => generate.mutate(state.costCredits)}
            >
              {busy ? "Preparing report…" : buyLabel}
            </Button>
          )}
        </div>
        {state.error && !busy && (
          <p className="text-sm text-destructive">{state.error}</p>
        )}
        {report && (
          <ReportBody
            report={report}
            trackedKeywords={trackedKeywords}
            tracking={track.isPending}
            onTrack={(keywords) => track.mutate(keywords)}
          />
        )}
      </div>
    </div>
  );
}

function ReportBody({
  report,
  trackedKeywords,
  tracking,
  onTrack,
}: {
  report: DomainReport;
  trackedKeywords: ReadonlySet<string>;
  tracking: boolean;
  onTrack: (keywords: string[]) => void;
}) {
  const [showAll, setShowAll] = useState(false);
  const summary = summarizeTrend(report.trend);
  const untracked = useMemo(
    () => untrackedKeywords(report, trackedKeywords),
    [report, trackedKeywords],
  );
  const keywords = report.keywords ?? [];
  const shown = showAll ? keywords : keywords.slice(0, SHOWN_KEYWORDS);

  if (hasNoRankings(report)) {
    return (
      <p className="rounded-md border border-border px-3 py-2 text-sm text-muted-foreground">
        Google does not show {report.domain} in its top 100 results for any
        keyword in this country yet, so there is no traffic or competitor data.
        New sites appear here once they start ranking. Add the keywords you want
        to win and run rank checks to follow them.
      </p>
    );
  }

  return (
    <div className="space-y-4">
      {summary && (
        <div className="grid gap-3 sm:grid-cols-3">
          <Stat
            label={`Est. Google visits, ${monthLabel(summary.last.month)}`}
            value={summary.last.traffic.toLocaleString()}
            change={summary.trafficChange}
            suffix="%"
          />
          <Stat
            label="Keywords ranking"
            value={summary.last.keywords.toLocaleString()}
            change={summary.keywordsChange}
          />
          <Stat
            label="In the top 10"
            value={summary.last.top10.toLocaleString()}
          />
        </div>
      )}
      {summary?.trafficChange != null &&
        summary.trafficChange <= DROP_ALERT &&
        summary.previous && (
          <p className="rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-sm">
            Estimated Google traffic fell {Math.abs(summary.trafficChange)}%
            from {monthLabel(summary.previous.month)} to{" "}
            {monthLabel(summary.last.month)}, and {summary.last.lost} keywords
            dropped out. Track the keywords below to see which positions moved.
          </p>
        )}
      {report.trend && report.trend.length > 1 && (
        <ChartContainer config={chartConfig} className="h-[160px]">
          <AreaChart
            data={report.trend.map((m) => ({
              month: monthLabel(m.month),
              traffic: m.traffic,
            }))}
            margin={{ top: 8, right: 8, bottom: 0, left: 0 }}
          >
            <ChartGrid />
            <ChartXAxis dataKey="month" />
            <ChartYAxis width={44} />
            <ChartTooltip content={<ChartTooltipContent />} />
            <Area
              type="monotone"
              dataKey="traffic"
              stroke="var(--color-traffic)"
              fill="var(--color-traffic)"
              fillOpacity={0.25}
              isAnimationActive={false}
            />
          </AreaChart>
        </ChartContainer>
      )}

      {keywords.length > 0 && (
        <div className="space-y-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-sm font-medium">
              Keywords it ranks for
              {report.totalKeywords != null && (
                <span className="font-normal text-muted-foreground">
                  {" "}
                  · top {keywords.length} of{" "}
                  {report.totalKeywords.toLocaleString()} by search volume
                </span>
              )}
            </span>
            {untracked.length > 0 && (
              <Button
                size="sm"
                variant="outline"
                disabled={tracking}
                onClick={() => onTrack(untracked.slice(0, TRACK_BATCH))}
              >
                Track top {Math.min(TRACK_BATCH, untracked.length)} untracked
              </Button>
            )}
          </div>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead className="text-left text-xs uppercase text-muted-foreground">
                <tr>
                  <th className="py-1 pr-2 font-medium">Keyword</th>
                  <th className="py-1 pr-2 font-medium">Searches/mo</th>
                  <th className="py-1 pr-2 font-medium">Position</th>
                  <th className="py-1 pr-2 font-medium">Also in</th>
                  <th className="py-1 font-medium" />
                </tr>
              </thead>
              <tbody>
                {shown.map((k) => {
                  const isTracked = trackedKeywords.has(
                    k.keyword.toLowerCase(),
                  );
                  return (
                    <tr key={k.keyword} className="border-t border-border">
                      <td
                        className="max-w-[260px] truncate py-1.5 pr-2"
                        title={k.url || k.keyword}
                      >
                        {k.keyword}
                      </td>
                      <td className="py-1.5 pr-2 font-mono text-xs">
                        {k.searchVolume?.toLocaleString() ?? "-"}
                      </td>
                      <td className="py-1.5 pr-2 font-mono text-xs">
                        <span className="inline-flex items-center gap-1">
                          {k.position ?? "-"}
                          {k.change === "up" && (
                            <TrendingUp className="size-3 text-success" />
                          )}
                          {k.change === "down" && (
                            <TrendingDown className="size-3 text-warning" />
                          )}
                          {k.change === "new" && (
                            <span className="text-success">new</span>
                          )}
                        </span>
                      </td>
                      <td className="py-1.5 pr-2">
                        <span className="flex gap-1">
                          {k.mapPack != null && (
                            <Badge
                              variant="secondary"
                              size="sm"
                              title="Google Maps pack position"
                            >
                              <MapPin />
                              Maps #{k.mapPack}
                            </Badge>
                          )}
                          {k.aiOverview && (
                            <Badge
                              variant="success"
                              size="sm"
                              title="Cited in Google's AI Overview"
                            >
                              <Sparkles />
                              AI cited
                            </Badge>
                          )}
                        </span>
                      </td>
                      <td className="py-1.5 text-right">
                        {isTracked ? (
                          <span className="text-xs text-muted-foreground">
                            Tracked
                          </span>
                        ) : (
                          <Button
                            size="sm"
                            variant="ghost"
                            disabled={tracking}
                            onClick={() => onTrack([k.keyword])}
                          >
                            Track
                          </Button>
                        )}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
          {keywords.length > SHOWN_KEYWORDS && (
            <Button
              size="sm"
              variant="link"
              onClick={() => setShowAll((v) => !v)}
            >
              {showAll ? "Show fewer" : `Show all ${keywords.length}`}
            </Button>
          )}
        </div>
      )}

      {report.competitors && report.competitors.length > 0 && (
        <div className="space-y-2">
          <span className="text-sm font-medium">
            Competing on the same keywords
          </span>
          <ul className="grid gap-1 text-sm sm:grid-cols-2">
            {report.competitors.map((c) => (
              <li
                key={c.domain}
                className="flex justify-between gap-2 rounded border border-border px-2 py-1"
              >
                <span className="truncate">{c.domain}</span>
                <span className="shrink-0 text-xs text-muted-foreground">
                  {c.sharedKeywords} shared · avg #{c.avgPosition} · {c.top10}{" "}
                  in top 10
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}

      {report.errors.length > 0 && (
        <p className="text-xs text-muted-foreground">
          Not loaded this time: {report.errors.join(", ")}.
        </p>
      )}
      <p className="text-xs text-muted-foreground">
        Estimates from DataForSEO Labs, updated about monthly. Live positions
        come from your rank checks.
      </p>
    </div>
  );
}

function Stat({
  label,
  value,
  change,
  suffix = "",
}: {
  label: string;
  value: string;
  change?: number | null;
  suffix?: string;
}) {
  return (
    <div className="rounded-md border border-border px-3 py-2">
      <div className="text-xs text-muted-foreground">{label}</div>
      <div className="flex items-baseline gap-2">
        <span className="text-lg font-semibold">{value}</span>
        {change != null && change !== 0 && (
          <span
            className={`text-xs font-medium ${change > 0 ? "text-success" : "text-warning"}`}
          >
            {change > 0 ? "+" : ""}
            {change}
            {suffix}
          </span>
        )}
      </div>
    </div>
  );
}
