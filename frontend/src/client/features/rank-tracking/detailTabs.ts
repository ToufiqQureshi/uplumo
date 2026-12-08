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

/** Lowercased keywords already tracked in this config. */
export function trackedKeywordSet(
  rows: readonly { keyword: string }[] | undefined,
): ReadonlySet<string> {
  return new Set((rows ?? []).map((row) => normalizeKeyword(row.keyword)));
}

export function isKeywordTracked(
  tracked: ReadonlySet<string>,
  keyword: string,
): boolean {
  return tracked.has(normalizeKeyword(keyword));
}

/** The text of a paid-load button, with the credits when they are known. */
export function loadButtonLabel(what: string, credits: string | null): string {
  return credits ? `Load ${what} · ~${credits} credits` : `Load ${what}`;
}

export function normalizeKeyword(keyword: string): string {
  return keyword.trim().replace(/\s+/g, " ").toLowerCase();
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
