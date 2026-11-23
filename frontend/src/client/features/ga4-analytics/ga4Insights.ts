import type { Ga4Overview, Ga4Row } from "./ga4Api";
import { formatDuration } from "./ga4Fields";

export type Insight = { tone: "good" | "bad" | "info"; text: string };

/** Rules that decide when a number is worth a line. One place, so the
 *  analysis stays consistent and testable. */
export const RULES = {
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
  /** A day is a spike when it has this many visits and this many times a
   *  usual (median) day. */
  minSpikeVisits: 20,
  spikeFactor: 3,
  /** Visits up this much while the average visit got this much shorter
   *  means the new traffic is mostly not real interest. */
  qualityGrowthPercent: 50,
  qualityDurationDrop: 0.5,
  /** A share of visits leaving at once that suggests bots. */
  botBounce: 0.8,
};

/** GA4's placeholders for "no value": nobody can act on these rows. */
export function isUnknownValue(value: unknown): boolean {
  return (
    value === "" ||
    value === "(not set)" ||
    value === "(other)" ||
    value === "(not provided)"
  );
}

const countFormat = new Intl.NumberFormat(undefined, {
  maximumFractionDigits: 0,
});
export const n = (value: number) => countFormat.format(value);
export const pct = (value: number) => `${Math.round(value * 100)}%`;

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

/** A tile's comparison, or undefined when the previous period is too small
 *  to compare with. `base` is the previous count, or previous visits for a
 *  rate or an average. */
export function tileDelta(
  current: number | null | undefined,
  previous: number | null | undefined,
  base: number | null | undefined,
) {
  if (base == null || base < RULES.minCompareBase) return undefined;
  return { current: current ?? null, previous: previous ?? null };
}

export function rowVolumeFloor(total: number): number {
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
    if (isUnknownValue(page) || sessions < floor) continue;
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
    if (
      sessions < floor ||
      events <= 0 ||
      typeof row.landingPage !== "string" ||
      isUnknownValue(row.landingPage)
    )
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

function median(values: number[]): number {
  if (!values.length) return 0;
  const sorted = [...values];
  sorted.sort((a, b) => a - b);
  const mid = Math.floor(sorted.length / 2);
  return sorted.length % 2 ? sorted[mid] : (sorted[mid - 1] + sorted[mid]) / 2;
}

function shortDay(compact: string): string {
  const iso = `${compact.slice(0, 4)}-${compact.slice(4, 6)}-${compact.slice(6, 8)}`;
  return new Date(`${iso}T00:00:00Z`).toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
    timeZone: "UTC",
  });
}

/** The busiest day when it stands far above a usual day, with the channel
 *  that caused it, so a spike in the chart comes with its reason. */
export function spikeInsight(overview: Ga4Overview): Insight | null {
  const byDate = new Map<string, number>();
  for (const row of overview.channelTrend) {
    const date = String(row.date ?? "");
    byDate.set(date, (byDate.get(date) ?? 0) + (num(row, "sessions") ?? 0));
  }
  const days = fillTrend(overview).map((day) => {
    const date = day.date.replaceAll("-", "");
    return { date, sessions: byDate.get(date) ?? 0 };
  });
  if (days.length < 7) return null;
  const usual = median(days.map((day) => day.sessions));
  let peak = days[0];
  for (const day of days) if (day.sessions > peak.sessions) peak = day;
  if (
    peak.sessions < RULES.minSpikeVisits ||
    peak.sessions < RULES.spikeFactor * Math.max(usual, 1)
  )
    return null;
  let top: Ga4Row | undefined;
  for (const row of overview.channelTrend) {
    if (row.date !== peak.date) continue;
    if (!top || (num(row, "sessions") ?? 0) > (num(top, "sessions") ?? 0))
      top = row;
  }
  const lead = `${shortDay(peak.date)} had ${n(peak.sessions)} visits, about ${Math.round(peak.sessions / Math.max(usual, 1))}× a usual day (${n(usual)}).`;
  const sessions = num(top, "sessions") ?? 0;
  if (!top || !sessions) return { tone: "info", text: lead };
  const bounce = 1 - (num(top, "engagedSessions") ?? 0) / sessions;
  const from = `${n(sessions)} of them came from ${String(top.sessionDefaultChannelGroup)}`;
  if (bounce >= RULES.botBounce) {
    return {
      tone: "bad",
      text: `${lead} ${from}, and ${pct(bounce)} of those left without engaging, so they look like bots rather than real visitors.`,
    };
  }
  return { tone: "info", text: `${lead} ${from}.` };
}

/** More visits that are each much shorter: growth that is not real
 *  interest yet (bots, wrong audience). */
function qualityInsight(overview: Ga4Overview): Insight | null {
  const { totals, previousTotals: prev } = overview;
  const growth = change(totals.sessions, prev.sessions);
  const now = totals.averageSessionDuration;
  const before = prev.averageSessionDuration;
  if (
    growth === null ||
    growth < RULES.qualityGrowthPercent ||
    now == null ||
    before == null ||
    before <= 0 ||
    now > before * (1 - RULES.qualityDurationDrop)
  )
    return null;
  return {
    tone: "bad",
    text: `Visits grew ${Math.round(growth)}%, but the average visit fell from ${formatDuration(before)} to ${formatDuration(now)}. Much of the new traffic is likely bots or people who did not find what they wanted, so do not count it as real growth yet.`,
  };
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

  const quality = qualityInsight(overview);
  if (quality) out.push(quality);
  const spike = spikeInsight(overview);
  if (spike) out.push(spike);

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

type StackSeries = { key: string; label: string };

/** Visits per day split into the biggest channels plus "Other", for the
 *  stacked chart. Series keys are c0, c1… so they work as CSS names. */
export function channelStack(overview: Ga4Overview, maxChannels = 4) {
  const totals = new Map<string, number>();
  for (const row of overview.channelTrend) {
    const name = String(row.sessionDefaultChannelGroup ?? "");
    totals.set(name, (totals.get(name) ?? 0) + (num(row, "sessions") ?? 0));
  }
  const ranked = [...totals.entries()].filter(([, sessions]) => sessions > 0);
  ranked.sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]));
  const top = ranked.slice(0, maxChannels).map(([name]) => name);
  const series: StackSeries[] = top.map((label, i) => ({
    key: `c${i}`,
    label,
  }));
  const otherKey = `c${top.length}`;
  if (ranked.length > top.length)
    series.push({ key: otherKey, label: "Other" });

  const byDate = new Map<string, Record<string, number>>();
  for (const row of overview.channelTrend) {
    const date = String(row.date ?? "");
    const index = top.indexOf(String(row.sessionDefaultChannelGroup ?? ""));
    const key = index === -1 ? otherKey : `c${index}`;
    const values = byDate.get(date) ?? {};
    values[key] = (values[key] ?? 0) + (num(row, "sessions") ?? 0);
    byDate.set(date, values);
  }
  const days = fillTrend(overview).map((day) => {
    const values = byDate.get(day.date.replaceAll("-", "")) ?? {};
    const point: Record<string, string | number> = { date: day.date };
    for (const item of series) point[item.key] = values[item.key] ?? 0;
    return point;
  });
  return { series, days };
}
