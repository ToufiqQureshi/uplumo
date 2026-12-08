import type { DomainReport } from "./domainReportApi";

type Month = NonNullable<DomainReport["trend"]>[number];

type TrendSummary = {
  last: Month;
  previous: Month | null;
  /** Percent change of estimated traffic from the previous month. */
  trafficChange: number | null;
  keywordsChange: number | null;
};

/** DROP_ALERT is the traffic fall, in percent, worth a warning. */
export const DROP_ALERT = -20;

const percentChange = (now: number, before: number) =>
  before > 0 ? Math.round(((now - before) / before) * 100) : null;

/** summarizeTrend compares the latest month with the one before it. */
export function summarizeTrend(trend: Month[] | null): TrendSummary | null {
  if (!trend || trend.length === 0) return null;
  const last = trend[trend.length - 1];
  const previous = trend.length > 1 ? trend[trend.length - 2] : null;
  return {
    last,
    previous,
    trafficChange: previous
      ? percentChange(last.traffic, previous.traffic)
      : null,
    keywordsChange: previous ? last.keywords - previous.keywords : null,
  };
}

/** untrackedKeywords lists report keywords not yet tracked, in report order. */
export function untrackedKeywords(
  report: DomainReport,
  tracked: ReadonlySet<string>,
): string[] {
  return (report.keywords ?? [])
    .map((k) => k.keyword)
    .filter((k) => !tracked.has(k.toLowerCase()));
}

/**
 * hasNoRankings says Google showed the domain for nothing in this market, so
 * there is no trend or keyword list worth drawing.
 */
export function hasNoRankings(report: DomainReport): boolean {
  if (report.noData) return true;
  // A section that failed to load is unknown, not empty.
  if (report.errors.length > 0 || !report.keywords || !report.trend) {
    return false;
  }
  return (
    report.keywords.length === 0 && report.trend.every((m) => m.keywords === 0)
  );
}

/** monthLabel turns "2026-11" into "Nov 2026". */
export function monthLabel(month: string): string {
  const [year, m] = month.split("-").map(Number);
  if (!year || !m) return month;
  return new Date(Date.UTC(year, m - 1, 1)).toLocaleString(undefined, {
    month: "short",
    year: "numeric",
    timeZone: "UTC",
  });
}
