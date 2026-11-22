import type { Ga4Overview, Ga4Report, Ga4Row } from "./ga4Api";
import {
  fieldLabel,
  fieldType,
  formatDimension,
  formatDuration,
  formatMetric,
  isAdditive,
  isQualityMetric,
  lowerIsBetter,
  metricKind,
} from "./ga4Fields";
import type { Ga4Field } from "./ga4Api";

export type Insight = { tone: "good" | "bad" | "info"; text: string };

/** Rules that decide when a number is worth a line. One place, so the
 *  analysis stays consistent and testable. */
const RULES = {
  /** Changes smaller than this, in percent, are noise. */
  minChangePercent: 10,
  /** A previous period needs this many users or sessions to compare with. */
  minCompareBase: 20,
  /** A page or row needs this many sessions, and this share of the site,
   *  before its rates are judged. */
  minRowVolume: 10,
  minRowShare: 0.01,
  /** A rate this many points worse than the site's is a problem. */
  ratePointsWorse: 0.15,
  /** A duration this much shorter than the site's is a problem. */
  durationShareWorse: 0.5,
  maxProblemRows: 5,
};

const countFormat = new Intl.NumberFormat(undefined, {
  maximumFractionDigits: 0,
});
const n = (value: number) => countFormat.format(value);
const pct = (value: number) => `${Math.round(value * 100)}%`;

export function num(row: Ga4Row | undefined, name: string): number | null {
  const value = row?.[name];
  return typeof value === "number" ? value : null;
}

/** Percent change, or null when the base is too small to trust. */
export function change(
  current: number | null | undefined,
  previous: number | null | undefined,
  minBase = RULES.minCompareBase,
): number | null {
  if (current == null || previous == null || previous < minBase) return null;
  return ((current - previous) / previous) * 100;
}

function rowVolumeFloor(total: number): number {
  return Math.max(RULES.minRowVolume, total * RULES.minRowShare);
}

type ProblemPage = {
  page: string;
  sessions: number;
  reasons: string[];
};

/** Landing pages with enough visits whose bounce rate or time on site is
 *  clearly worse than the site's own average. */
export function findProblemPages(overview: Ga4Overview): ProblemPage[] {
  const siteBounce = overview.totals.bounceRate;
  const siteDuration = overview.totals.averageSessionDuration;
  const siteSessions = overview.totals.sessions ?? 0;
  const floor = rowVolumeFloor(siteSessions);
  const problems: ProblemPage[] = [];
  for (const row of overview.landingPages) {
    const page = typeof row.landingPage === "string" ? row.landingPage : "";
    const sessions = num(row, "sessions") ?? 0;
    if (!page || sessions < floor) continue;
    const reasons: string[] = [];
    const bounce = num(row, "bounceRate");
    if (
      bounce !== null &&
      siteBounce != null &&
      bounce - siteBounce >= RULES.ratePointsWorse
    ) {
      reasons.push(
        `${pct(bounce)} leave without doing anything (site: ${pct(siteBounce)})`,
      );
    }
    const duration = num(row, "averageSessionDuration");
    if (
      duration !== null &&
      siteDuration != null &&
      siteDuration > 0 &&
      duration < siteDuration * RULES.durationShareWorse
    ) {
      reasons.push(
        `visits last ${formatDuration(duration)} (site: ${formatDuration(siteDuration)})`,
      );
    }
    if (reasons.length) problems.push({ page, sessions, reasons });
  }
  problems.sort((a, b) => b.sessions - a.sessions);
  return problems.slice(0, RULES.maxProblemRows);
}

/** The best landing page for key events among pages with enough visits. */
function bestConvertingPage(overview: Ga4Overview) {
  const floor = rowVolumeFloor(overview.totals.sessions ?? 0);
  let best: { page: string; rate: number } | null = null;
  for (const row of overview.landingPages) {
    const sessions = num(row, "sessions") ?? 0;
    const events = num(row, "keyEvents") ?? 0;
    if (sessions < floor || events <= 0 || typeof row.landingPage !== "string")
      continue;
    const rate = events / sessions;
    if (!best || rate > best.rate) best = { page: row.landingPage, rate };
  }
  return best;
}

export function audienceSplit(overview: Ga4Overview) {
  let newUsers = 0;
  let returning = 0;
  for (const row of overview.audience) {
    const users = num(row, "activeUsers") ?? 0;
    if (row.newVsReturning === "new") newUsers += users;
    if (row.newVsReturning === "returning") returning += users;
  }
  return { newUsers, returning, total: newUsers + returning };
}

/** Plain-language lines about the whole site, each backed by its numbers. */
export function buildOverviewInsights(overview: Ga4Overview): Insight[] {
  const { totals, previousTotals: prev } = overview;
  const out: Insight[] = [];
  const users = totals.totalUsers;
  if (!users) return out;

  const userChange = change(users, prev.totalUsers);
  if (userChange !== null && Math.abs(userChange) >= RULES.minChangePercent) {
    out.push({
      tone: userChange > 0 ? "good" : "bad",
      text: `Visitors ${userChange > 0 ? "up" : "down"} ${Math.abs(Math.round(userChange))}%: ${n(prev.totalUsers ?? 0)} → ${n(users)} compared with the previous period.`,
    });
  }

  const split = audienceSplit(overview);
  if (split.total > 0) {
    out.push({
      tone: "info",
      text: `${pct(split.newUsers / split.total)} of visitors were new (${n(split.newUsers)}) and ${pct(split.returning / split.total)} came back (${n(split.returning)}).`,
    });
  }

  const sessions = totals.sessions ?? 0;
  const channels = overview.channels
    .map((row) => ({
      name: String(row.sessionDefaultChannelGroup ?? ""),
      sessions: num(row, "sessions") ?? 0,
    }))
    .filter((row) => row.name && row.sessions > 0);
  if (sessions > 0 && channels.length) {
    const [top, next] = channels;
    out.push({
      tone: "info",
      text: `Most visits come from ${top.name} (${pct(top.sessions / sessions)})${next ? `, then ${next.name} (${pct(next.sessions / sessions)})` : ""}.`,
    });
  }

  const bounce = totals.bounceRate;
  if (bounce != null && sessions > 0) {
    const before = prev.bounceRate;
    const points =
      before != null && (prev.sessions ?? 0) >= RULES.minCompareBase
        ? (bounce - before) * 100
        : null;
    const moved = points !== null && Math.abs(points) >= 3;
    out.push({
      tone: moved ? (points > 0 ? "bad" : "good") : "info",
      text: `${pct(bounce)} of visits left without engaging (bounce rate)${moved ? `, ${points > 0 ? "up" : "down"} ${Math.abs(Math.round(points))} points` : ""}.`,
    });
  }

  const keyEvents = totals.keyEvents ?? 0;
  const keyChange = change(keyEvents, prev.keyEvents, 5);
  if (keyEvents > 0) {
    if (keyChange !== null && Math.abs(keyChange) >= RULES.minChangePercent) {
      out.push({
        tone: keyChange > 0 ? "good" : "bad",
        text: `Key events ${keyChange > 0 ? "up" : "down"} ${Math.abs(Math.round(keyChange))}%: ${n(prev.keyEvents ?? 0)} → ${n(keyEvents)}.`,
      });
    }
    const best = bestConvertingPage(overview);
    if (best) {
      out.push({
        tone: "good",
        text: `${best.page} turns visits into key events best: ${(best.rate * 100).toFixed(1)}% of its visits.`,
      });
    }
  } else if (sessions >= RULES.minCompareBase) {
    out.push({
      tone: "bad",
      text: "No key events were recorded, so Analytics cannot show which visits lead to sign-ups or sales. Mark your important actions as key events in Google Analytics.",
    });
  }

  const problems = findProblemPages(overview);
  if (problems.length) {
    out.push({
      tone: "bad",
      text: `${problems.length} landing ${problems.length === 1 ? "page loses" : "pages lose"} visitors much faster than the rest of the site. See "Pages that need attention".`,
    });
  }
  return out;
}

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

/** The top row's share, only when rows are ranked by the counted metric. */
function shareInsight(ctx: Ctx, primary: string): Insight | null {
  const { rows, totals } = ctx.report;
  const total = totals[primary];
  const top = rows[0]?.current[primary];
  if (!total || rows.length < 2 || top == null || top <= 0) return null;
  const ordered = rows.every(
    (row, i) =>
      i === 0 ||
      (row.current[primary] ?? 0) <= (rows[i - 1].current[primary] ?? 0),
  );
  if (!ordered) return null;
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
  if (additive.length) {
    const share = shareInsight(ctx, primary);
    if (share) insights.push(share);
    insights.push(...moverInsights(ctx, primary));
  }
  const volume = additive.find(
    (m) => metricKind(m, fieldType(fields, m)) === "count",
  );
  if (volume) insights.push(...qualityInsights(ctx, volume, flaggedRows));
  return { insights, flaggedRows };
}

type TrendPoint = { activeUsers: number; newUsers: number; sessions: number };

export function fillTrend(overview: Ga4Overview) {
  const byDay = new Map<string, TrendPoint>();
  for (const row of overview.trend) {
    const match = /^(\d{4})(\d{2})(\d{2})$/.exec(String(row.date ?? ""));
    if (!match) continue;
    byDay.set(`${match[1]}-${match[2]}-${match[3]}`, {
      activeUsers: Number(row.activeUsers ?? 0),
      newUsers: Number(row.newUsers ?? 0),
      sessions: Number(row.sessions ?? 0),
    });
  }
  const days: Array<{ date: string } & TrendPoint> = [];
  const end = overview.range.current.endDate;
  for (
    let day = new Date(`${overview.range.current.startDate}T00:00:00Z`);
    day.toISOString().slice(0, 10) <= end;
    day.setUTCDate(day.getUTCDate() + 1)
  ) {
    const date = day.toISOString().slice(0, 10);
    days.push({
      date,
      ...(byDay.get(date) ?? { activeUsers: 0, newUsers: 0, sessions: 0 }),
    });
  }
  return days;
}
