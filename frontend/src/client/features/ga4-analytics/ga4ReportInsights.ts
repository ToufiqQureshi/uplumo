import type { Ga4Field, Ga4Report } from "./ga4Api";
import {
  fieldLabel,
  fieldType,
  formatDimension,
  formatMetric,
  isAdditive,
  isQualityMetric,
  lowerIsBetter,
  metricKind,
} from "./ga4Fields";
import {
  change,
  isUnknownValue,
  n,
  pct,
  rowVolumeFloor,
  RULES,
  type Insight,
} from "./ga4Insights";

/** What stands out in a report the user built in Explore. */

type ReportAnalysis = { insights: Insight[]; flaggedRows: Set<number> };

function rowName(report: Ga4Report, index: number): string {
  const row = report.rows[index];
  return report.dimensions
    .map((d) => formatDimension(d, row.dimensions[d] ?? ""))
    .join(" · ");
}

type Ctx = {
  report: Ga4Report;
  fields: Ga4Field[] | undefined;
  label: (name: string) => string;
  fmt: (value: number, name: string) => string;
};

function totalInsight(ctx: Ctx, primary: string): Insight | null {
  const total = ctx.report.totals[primary];
  const before = ctx.report.previousTotals[primary];
  const delta = change(total, before);
  if (
    total == null ||
    delta === null ||
    Math.abs(delta) < RULES.minChangePercent
  )
    return null;
  const good = lowerIsBetter(primary) ? delta < 0 : delta > 0;
  return {
    tone: good ? "good" : "bad",
    text: `${fieldLabel(ctx.fields, primary)} ${delta > 0 ? "up" : "down"} ${Math.abs(Math.round(delta))}%: ${ctx.fmt(before ?? 0, primary)} → ${ctx.fmt(total, primary)}.`,
  };
}

function rankedBy(report: Ga4Report, metric: string): boolean {
  return report.rows.every(
    (row, i) =>
      i === 0 ||
      (row.current[metric] ?? 0) <= (report.rows[i - 1].current[metric] ?? 0),
  );
}

/** The top row's share, only when rows are ranked by the counted metric. */
function shareInsight(ctx: Ctx, primary: string): Insight | null {
  const { rows, totals } = ctx.report;
  const total = totals[primary];
  const top = rows[0]?.current[primary];
  if (!total || rows.length < 2 || top == null || top <= 0) return null;
  if (ctx.report.offset !== 0 || !rankedBy(ctx.report, primary)) return null;
  return {
    tone: "info",
    text: `${rowName(ctx.report, 0)} brings ${pct(top / total)} of all ${ctx.label(primary)}.`,
  };
}

type Mover = { index: number; delta: number };

function moverInsights(ctx: Ctx, primary: string): Insight[] {
  const { report } = ctx;
  let gain: Mover | null = null;
  let loss: Mover | null = null;
  for (const [index, row] of report.rows.entries()) {
    const now = row.current[primary];
    const then = row.previous?.[primary];
    if (now == null || then == null) continue;
    const delta = now - then;
    if (delta > 0 && (!gain || delta > gain.delta)) gain = { index, delta };
    if (delta < 0 && (!loss || delta < loss.delta)) loss = { index, delta };
  }
  const floor = rowVolumeFloor(report.totals[primary] ?? 0);
  const describe = (mover: Mover, word: string) => {
    const then = report.rows[mover.index].previous?.[primary] ?? 0;
    const percent =
      then > 0
        ? ` (${mover.delta > 0 ? "+" : ""}${Math.round((mover.delta / then) * 100)}%)`
        : "";
    return `${rowName(report, mover.index)} ${word} ${ctx.fmt(Math.abs(mover.delta), primary)} ${ctx.label(primary)}${percent}.`;
  };
  const out: Insight[] = [];
  if (gain && gain.delta >= floor) {
    out.push({
      tone: "good",
      text: `Biggest gain: ${describe(gain, "gained")}`,
    });
  }
  if (loss && -loss.delta >= floor) {
    out.push({ tone: "bad", text: `Biggest drop: ${describe(loss, "lost")}` });
  }
  return out;
}

function isWorse(metric: string, kind: string, value: number, site: number) {
  if (kind !== "percent") {
    return site > 0 && value < site * RULES.durationShareWorse;
  }
  return lowerIsBetter(metric)
    ? value - site >= RULES.ratePointsWorse
    : site - value >= RULES.ratePointsWorse;
}

/** Rows with enough volume whose quality metric is clearly worse than the
 *  site's own value for the same period. */
function qualityInsights(
  ctx: Ctx,
  volume: string,
  flaggedRows: Set<number>,
): Insight[] {
  const { report, fields } = ctx;
  const floor = rowVolumeFloor(report.totals[volume] ?? 0);
  const out: Insight[] = [];
  for (const metric of report.metrics.filter(isQualityMetric)) {
    const site = report.totals[metric];
    if (site == null) continue;
    const kind = metricKind(metric, fieldType(fields, metric));
    let worst: { index: number; value: number } | null = null;
    for (const [index, row] of report.rows.entries()) {
      const value = row.current[metric];
      if (value == null || (row.current[volume] ?? 0) < floor) continue;
      if (report.dimensions.every((d) => isUnknownValue(row.dimensions[d])))
        continue;
      if (!isWorse(metric, kind, value, site)) continue;
      flaggedRows.add(index);
      if (!worst || Math.abs(value - site) > Math.abs(worst.value - site)) {
        worst = { index, value };
      }
    }
    if (worst) {
      out.push({
        tone: "bad",
        text: `Weakest ${ctx.label(metric)}: ${rowName(report, worst.index)} at ${ctx.fmt(worst.value, metric)} (whole site: ${ctx.fmt(site, metric)}).`,
      });
    }
  }
  return out;
}

/** The first counted metric (sessions, users…) in a report: how much
 *  traffic a row has, so tiny rows are not judged. */
export function volumeMetric(
  report: Ga4Report,
  fields: Ga4Field[] | undefined,
): string | undefined {
  return report.metrics.find(
    (m) =>
      isAdditive(m, fieldType(fields, m)) &&
      metricKind(m, fieldType(fields, m)) === "count",
  );
}

/** Whether a row had enough traffic last period for its changes to mean
 *  anything; a jump from 1 visit to 44 is not a "+4300%" story. */
export function comparable(previousVolume: number | null | undefined) {
  return previousVolume != null && previousVolume >= RULES.minCompareBase;
}

/** Lines about a report the user built: the period change, which rows
 *  carry the total, the biggest movers and rows that do clearly worse
 *  than the whole site. Only metrics in the report are used. */
export function analyseReport(
  report: Ga4Report,
  fields: Ga4Field[] | undefined,
): ReportAnalysis {
  const ctx: Ctx = {
    report,
    fields,
    label: (name) => fieldLabel(fields, name).toLowerCase(),
    fmt: (value, name) =>
      formatMetric(value, name, fieldType(fields, name), report.range.currency),
  };
  const additive = report.metrics.filter((m) =>
    isAdditive(m, fieldType(fields, m)),
  );
  const primary = additive[0] ?? report.metrics[0];
  const flaggedRows = new Set<number>();
  const insights: Insight[] = [];
  const total = totalInsight(ctx, primary);
  if (total) insights.push(total);
  // Gains, drops and weak rows compare rows with each other, so they need
  // every row; one page of a longer report would name the wrong row.
  const allRows =
    report.offset === 0 && report.rows.length >= report.totalRowCount;
  if (additive.length) {
    const share = shareInsight(ctx, primary);
    if (share) insights.push(share);
    if (allRows) insights.push(...moverInsights(ctx, primary));
  }
  const volume = volumeMetric(report, fields);
  if (volume) {
    const quality = qualityInsights(ctx, volume, flaggedRows);
    if (allRows) insights.push(...quality);
  }
  if (!allRows && report.rows.length) {
    insights.push({
      tone: "info",
      text: `This report has ${n(report.totalRowCount)} rows, more than one page, so biggest gains, drops and weak rows are not named. Add a filter to see them for fewer rows.`,
    });
  }
  return { insights, flaggedRows };
}
