import type { DomainSearchParams } from "@/types/schemas/domain";

/** The tabs of a tracked domain's page; the first is the default. */
export const RANK_TRACKING_TABS = [
  "rankings",
  "keywords",
  "pages",
  "competitors",
  "backlinks",
] as const;

export type RankTrackingTab = (typeof RANK_TRACKING_TABS)[number];

/** Reads the `?tab=` value; anything unknown opens Rankings. */
export function parseRankTrackingTab(value: unknown): RankTrackingTab {
  return RANK_TRACKING_TABS.find((tab) => tab === value) ?? "rankings";
}

/** The `?tab=` value to store: Rankings is the default, so it stays out of the URL. */
export function tabToSearchParam(
  tab: RankTrackingTab,
): Exclude<RankTrackingTab, "rankings"> | undefined {
  return tab === "rankings" ? undefined : tab;
}

/**
 * The keywords already tracked in this config, keyed like the backend stores
 * them: a match-case keyword exactly (trimmed), any other one lowercased.
 */
export function trackedKeywordSet(
  rows: readonly { keyword: string; matchCase?: boolean }[] | undefined,
): ReadonlySet<string> {
  return new Set(
    (rows ?? []).map((row) =>
      row.matchCase
        ? `=${row.keyword.trim()}`
        : `~${row.keyword.trim().toLowerCase()}`,
    ),
  );
}

/** Whether adding this keyword (without match case) would repeat a tracked one. */
export function isKeywordTracked(
  tracked: ReadonlySet<string>,
  keyword: string,
): boolean {
  return tracked.has(`~${keyword.trim().toLowerCase()}`);
}

/** The text of a paid-load button, with the credits when they are known. */
export function loadButtonLabel(what: string, credits: string | null): string {
  return credits ? `Load ${what} · ~${credits} credits` : `Load ${what}`;
}

/**
 * Applies one change to the in-memory table state of a domain research tab.
 * An undefined value removes the key, like the URL update the Domain Overview
 * screen sends.
 */
export function mergeDomainParams(
  current: DomainSearchParams,
  updates: Partial<DomainSearchParams>,
): DomainSearchParams {
  const next: Record<string, unknown> = { ...current, ...updates };
  for (const key of Object.keys(next)) {
    if (next[key] === undefined) delete next[key];
  }
  return next as DomainSearchParams;
}
