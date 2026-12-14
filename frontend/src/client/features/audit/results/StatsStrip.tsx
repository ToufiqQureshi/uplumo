import { useMemo, type ReactNode } from "react";
import type { AuditResultsData } from "@/client/features/audit/results/types";
import { resolveIssueSeverity } from "@/client/features/audit/results/IssuesView";
import {
  SCORE_TEXT_CLASS,
  scoreTone,
  SeverityBadge,
} from "@/client/features/audit/shared";

interface StatItem {
  label: string;
  value: string;
  valueClass?: string;
  sub?: ReactNode;
}

export function StatsStrip({
  pagesCrawled,
  crawlComplete,
  pageLimit,
  issues,
  totalLighthouse,
  averageResponseMs,
  lighthouseSummary,
}: {
  pagesCrawled: number;
  /** Null on audits from before the crawl recorded it. */
  crawlComplete: boolean | null;
  pageLimit: number;
  issues: AuditResultsData["issues"];
  totalLighthouse: number;
  averageResponseMs: number | null;
  lighthouseSummary: {
    failed: number;
    avgPerformance: number | null;
    avgSeo: number | null;
    avgAccessibility: number | null;
  };
}) {
  const severityCounts = useMemo(() => {
    const counts = { critical: 0, warning: 0, info: 0 };
    for (const issue of issues) {
      counts[resolveIssueSeverity(issue)] += 1;
    }
    return counts;
  }, [issues]);

  const items: StatItem[] = [
    {
      label: "URLs crawled",
      value: String(pagesCrawled),
      sub:
        crawlComplete === true
          ? "All URLs found in this crawl"
          : crawlComplete === false
            ? `Stopped before the end (limit ${pageLimit})`
            : undefined,
    },
    {
      label: "Issue types",
      value: String(new Set(issues.map((issue) => issue.issueType)).size),
      sub: issues.length > 0 && (
        <span className="flex flex-wrap items-center gap-1">
          <span>{issues.length} findings ·</span>
          {(["critical", "warning", "info"] as const).map((severity) =>
            severityCounts[severity] > 0 ? (
              <SeverityBadge
                key={severity}
                severity={severity}
                title={severity}
              >
                {severityCounts[severity]}
              </SeverityBadge>
            ) : null,
          )}
        </span>
      ),
    },
    {
      label: "Avg server response",
      value:
        averageResponseMs === null ? "Not measured" : `${averageResponseMs} ms`,
    },
  ];

  if (totalLighthouse > 0) {
    items.push(
      { label: "Lighthouse tests", value: String(totalLighthouse) },
      {
        label: "Avg Lighthouse perf",
        value:
          lighthouseSummary.avgPerformance == null
            ? "-"
            : String(lighthouseSummary.avgPerformance),
        valueClass: scoreClass(lighthouseSummary.avgPerformance),
      },
      {
        label: "Avg Lighthouse SEO",
        value:
          lighthouseSummary.avgSeo == null
            ? "-"
            : String(lighthouseSummary.avgSeo),
        valueClass: scoreClass(lighthouseSummary.avgSeo),
      },
      {
        label: "Avg Lighthouse a11y",
        value:
          lighthouseSummary.avgAccessibility == null
            ? "-"
            : String(lighthouseSummary.avgAccessibility),
        valueClass: scoreClass(lighthouseSummary.avgAccessibility),
      },
      {
        label: "Lighthouse failures",
        value: String(lighthouseSummary.failed),
        valueClass:
          lighthouseSummary.failed > 0 ? "text-destructive" : "text-success",
      },
    );
  }

  const columnsClass =
    items.length === 3
      ? "grid-cols-1 sm:grid-cols-3"
      : "grid-cols-2 md:grid-cols-4";

  return (
    <div
      className={`grid ${columnsClass} gap-px rounded-lg border border-border bg-border overflow-hidden`}
    >
      {items.map((item) => (
        <div key={item.label} className="bg-card px-4 py-3">
          <p className="text-[11px] uppercase tracking-wider text-muted-foreground">
            {item.label}
          </p>
          <p
            className={`text-xl font-semibold mt-0.5 tabular-nums ${item.valueClass ?? ""}`}
          >
            {item.value}
          </p>
          {item.sub && (
            <div className="text-xs text-muted-foreground mt-1">{item.sub}</div>
          )}
        </div>
      ))}
    </div>
  );
}

function scoreClass(score: number | null) {
  const tone = scoreTone(score);
  return tone ? SCORE_TEXT_CLASS[tone] : "";
}
