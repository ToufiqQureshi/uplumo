import type { Ga4SearchPage, Ga4SearchPages } from "./ga4Api";
import { RULES } from "./ga4Insights";

/** Why a page is worth a look. Each one is judged only on pages with real
 *  traffic (RULES.minRowVolume clicks and visits), never on a handful. */
export type SearchPageNote =
  | "no_key_events"
  | "converts_well"
  | "low_engagement"
  | "not_in_analytics";

type SearchPagesAnalysis = {
  notes: Map<string, SearchPageNote>;
  /** One line per finding, with the real numbers. */
  summary: string[];
};

type SiteRates = {
  keyEventRate: number;
  engagementRate: number;
  keyEvents: number;
};

function siteRates(pages: Ga4SearchPage[]): SiteRates {
  let sessions = 0;
  let engaged = 0;
  let keyEvents = 0;
  for (const page of pages) {
    if (!page.visits) continue;
    sessions += page.visits.sessions;
    engaged += page.visits.engagementRate * page.visits.sessions;
    keyEvents += page.visits.keyEvents;
  }
  return {
    keyEvents,
    keyEventRate: sessions > 0 ? keyEvents / sessions : 0,
    engagementRate: sessions > 0 ? engaged / sessions : 0,
  };
}

function noteFor(page: Ga4SearchPage, site: SiteRates): SearchPageNote | null {
  if (page.clicks < RULES.minRowVolume) return null;
  const visits = page.visits;
  if (!visits) return "not_in_analytics";
  if (visits.sessions < RULES.minRowVolume) return null;
  // "No key events" means something only when the site records them.
  if (site.keyEvents > 0 && visits.keyEvents === 0) return "no_key_events";
  if (
    site.keyEventRate > 0 &&
    visits.sessionKeyEventRate >= 2 * site.keyEventRate
  ) {
    return "converts_well";
  }
  if (visits.engagementRate < site.engagementRate - RULES.ratePointsWorse) {
    return "low_engagement";
  }
  return null;
}

const plural = (n: number, one: string, many: string) =>
  `${n} ${n === 1 ? one : many}`;

/** Reads the joined table: which search pages bring results, which bring
 *  clicks and nothing else, and which Analytics never sees. */
export function analyseSearchPages(data: Ga4SearchPages): SearchPagesAnalysis {
  const site = siteRates(data.pages);
  const notes = new Map<string, SearchPageNote>();
  for (const page of data.pages) {
    const note = noteFor(page, site);
    if (note) notes.set(page.page, note);
  }
  const counts = {
    no_key_events: 0,
    converts_well: 0,
    low_engagement: 0,
    not_in_analytics: 0,
  };
  let lostClicks = 0;
  for (const [page, note] of notes) {
    counts[note]++;
    if (note === "no_key_events") {
      lostClicks += data.pages.find((p) => p.page === page)?.clicks ?? 0;
    }
  }
  const summary: string[] = [];
  if (counts.no_key_events > 0) {
    summary.push(
      `${plural(counts.no_key_events, "page gets", "pages get")} ${Math.round(lostClicks).toLocaleString()} search clicks but no key events: check their call to action.`,
    );
  }
  if (counts.converts_well > 0) {
    summary.push(
      `${plural(counts.converts_well, "page turns", "pages turn")} search visits into key events at twice your site's rate or more: these are worth ranking higher.`,
    );
  }
  if (counts.not_in_analytics > 0) {
    summary.push(
      `${plural(counts.not_in_analytics, "page has", "pages have")} search clicks but no organic visits in Analytics: check the Analytics tag on ${counts.not_in_analytics === 1 ? "it" : "them"}.`,
    );
  }
  if (counts.low_engagement > 0) {
    summary.push(
      `${plural(counts.low_engagement, "page loses", "pages lose")} search visitors much faster than your other search pages.`,
    );
  }
  return { notes, summary };
}

export const NOTE_LABELS: Record<SearchPageNote, string> = {
  no_key_events: "Clicks, no key events",
  converts_well: "Converts well",
  low_engagement: "Visitors leave fast",
  not_in_analytics: "Not seen in Analytics",
};
