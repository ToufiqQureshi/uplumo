import type { RankTrackingRow } from "@/types/schemas/rank-tracking";

export type CompetitorKeyword = {
  keyword: string;
  /** The competitor's best rank for this keyword. */
  rank: number;
  /** The tracked domain's rank, null when it is not in the results. */
  yourRank: number | null;
};

export type CompetitorSummary = {
  domain: string;
  /** Tracked keywords where this domain appears in the results. */
  keywords: number;
  /** Of those, keywords where it ranks above you (or you are absent). */
  aboveYou: number;
  bestRank: number;
  /** Average of its best rank per keyword, one decimal. */
  avgRank: number;
  /** Keywords whose AI Overview cites this domain. */
  aiCited: number;
  details: CompetitorKeyword[];
};

type CompetitorsSummary = {
  /** Tracked keywords with stored results for this device. */
  checked: number;
  competitors: CompetitorSummary[];
};

/**
 * isGoogleRedirect spots results stored before checks read the site from the
 * breadcrumb: their domain is google.com and their URL a /goto redirect, so
 * they name no competitor.
 */
function isGoogleRedirect(url: string): boolean {
  try {
    const u = new URL(url);
    return /^(www\.)?google\./.test(u.hostname) && u.pathname === "/goto";
  } catch {
    return false;
  }
}

/**
 * normalizeDomain lowercases a host and strips a leading "www." or "m.", so a
 * site's mobile host counts as the same competitor.
 */
function normalizeDomain(d: string): string {
  return d
    .trim()
    .toLowerCase()
    .replace(/^(www|m)\./, "");
}

type Acc = {
  ranks: number[];
  above: number;
  aiCited: number;
  details: CompetitorKeyword[];
};

/**
 * summarizeCompetitors lists the sites that share the tracked keywords' search
 * results, from the latest stored checks only (no provider call). The tracked
 * domain and its subdomains are excluded. A keyword where you are not in the
 * results counts every competitor as above you.
 */
export function summarizeCompetitors(
  rows: RankTrackingRow[],
  device: "desktop" | "mobile",
  domain: string,
): CompetitorsSummary {
  const target = normalizeDomain(domain);
  const byDomain = new Map<string, Acc>();
  let checked = 0;
  for (const row of rows) {
    const result = row[device];
    const results = result.competitors ?? [];
    if (results.length === 0) continue;
    checked++;
    const yourRank = result.position;
    const best = new Map<string, number>();
    for (const c of results) {
      const d = normalizeDomain(c.domain);
      if (
        !d ||
        d === target ||
        d.endsWith(`.${target}`) ||
        isGoogleRedirect(c.url)
      ) {
        continue;
      }
      const prev = best.get(d);
      if (prev === undefined || c.rank < prev) best.set(d, c.rank);
    }
    const cited = new Set(
      (result.aiOverview?.sources ?? []).map((s) => normalizeDomain(s.domain)),
    );
    for (const [d, rank] of best) {
      const acc = byDomain.get(d) ?? {
        ranks: [],
        above: 0,
        aiCited: 0,
        details: [],
      };
      acc.ranks.push(rank);
      if (yourRank === null || rank < yourRank) acc.above++;
      if (cited.has(d)) acc.aiCited++;
      acc.details.push({ keyword: row.keyword, rank, yourRank });
      byDomain.set(d, acc);
    }
  }
  const competitors = [...byDomain.entries()].map(([d, a]) => ({
    domain: d,
    keywords: a.ranks.length,
    aboveYou: a.above,
    bestRank: Math.min(...a.ranks),
    avgRank:
      Math.round((a.ranks.reduce((s, r) => s + r, 0) / a.ranks.length) * 10) /
      10,
    aiCited: a.aiCited,
    details: sortDetails(a.details),
  }));
  competitors.sort(
    (a, b) =>
      b.aboveYou - a.aboveYou ||
      b.keywords - a.keywords ||
      a.domain.localeCompare(b.domain),
  );
  return { checked, competitors };
}

function sortDetails<T extends { rank: number; keyword: string }>(
  list: T[],
): T[] {
  const sorted = [...list];
  sorted.sort((x, y) => x.rank - y.rank || x.keyword.localeCompare(y.keyword));
  return sorted;
}
