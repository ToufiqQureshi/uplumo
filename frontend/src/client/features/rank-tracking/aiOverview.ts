import type {
  RankTrackingAIOverview,
  RankTrackingRow,
} from "@/types/schemas/rank-tracking";

type AIOverviewSummary = {
  /** Keywords whose latest SERP had an AI Overview. */
  shown: number;
  /** Of those, keywords whose citations could be read. */
  read: number;
  /** Of those read, keywords where the overview cites the tracked domain. */
  cited: number;
  /** Other domains the overviews cite most, most frequent first. */
  topSources: { domain: string; keywords: number }[];
};

const TOP_SOURCES = 3;

/**
 * summarizeAIOverviews counts, for one device, the keywords that show a
 * Google AI Overview, how many cite the tracked domain, and which other sites
 * it cites most. Built only from the latest checks: no provider call.
 */
export function summarizeAIOverviews(
  rows: RankTrackingRow[],
  device: "desktop" | "mobile",
  domain: string,
): AIOverviewSummary {
  const target = domain.toLowerCase();
  const counts = new Map<string, number>();
  let shown = 0;
  let read = 0;
  let cited = 0;
  for (const row of rows) {
    const { aiOverview: overview, serpFeatures } = row[device];
    if (overview || serpFeatures.includes("ai_overview")) shown++;
    if (!overview) continue;
    read++;
    if (overview.cited) cited++;
    const domains = new Set(
      overview.sources
        .map((s) => s.domain.toLowerCase())
        .filter((d) => d && !isTarget(d, target)),
    );
    for (const d of domains) counts.set(d, (counts.get(d) ?? 0) + 1);
  }
  const ranked = [...counts.entries()];
  ranked.sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]));
  const topSources = ranked
    .slice(0, TOP_SOURCES)
    .map(([d, keywords]) => ({ domain: d, keywords }));
  return { shown, read, cited, topSources };
}

/**
 * AI_OVERVIEW_UNREAD explains an overview whose citations are unknown: Google
 * loaded it after the page, or the check predates citation tracking.
 */
export const AI_OVERVIEW_UNREAD =
  "Google showed an AI Overview, but its sources could not be read in this check, so whether it cites your site is unknown.";

/** aiOverviewTitle is the hover text listing the pages an overview cites. */
export function aiOverviewTitle(overview: RankTrackingAIOverview): string {
  const head = overview.citedListing
    ? "Google's AI Overview cites your Google Maps listing"
    : overview.cited
      ? "Google's AI Overview cites your site"
      : "Google's AI Overview does not cite your site";
  if (overview.sources.length === 0) return head;
  return [
    `${head}. It cites:`,
    ...overview.sources.map(
      (s) => `• ${s.domain}${s.title ? ` — ${s.title}` : ""}`,
    ),
  ].join("\n");
}

function isTarget(d: string, target: string): boolean {
  return d === target || d.endsWith(`.${target}`);
}
