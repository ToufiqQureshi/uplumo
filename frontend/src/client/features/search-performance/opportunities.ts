import { sortBy } from "remeda";
import type {
  Opportunity,
  OpportunityKind,
  OpportunityRun,
} from "@/client/features/search-performance/opportunitiesApi";

/** Weekdays as the server counts them: 0 is Sunday, in UTC. Monday first. */
export const WEEKDAYS = [
  { value: 1, label: "Monday" },
  { value: 2, label: "Tuesday" },
  { value: 3, label: "Wednesday" },
  { value: 4, label: "Thursday" },
  { value: 5, label: "Friday" },
  { value: 6, label: "Saturday" },
  { value: 0, label: "Sunday" },
] as const;

export function weekdayLabel(value: number): string {
  return WEEKDAYS.find((day) => day.value === value)?.label ?? "Monday";
}

export const KIND_LABELS: Record<OpportunityKind, string> = {
  striking_distance: "Almost on page one",
  ctr_gap: "Searched but not clicked",
  cannibalization: "Two pages compete",
  decay: "Losing clicks",
  content_gap: "No page for this yet",
};

export const KIND_HINTS: Record<OpportunityKind, string> = {
  striking_distance: "Improve the page you already have.",
  ctr_gap: "Rewrite the title and description.",
  cannibalization: "Pick one main page for the search.",
  decay: "Refresh a page that is fading.",
  content_gap: "Write a new article.",
};

const KIND_ORDER: OpportunityKind[] = [
  "striking_distance",
  "ctr_gap",
  "cannibalization",
  "decay",
  "content_gap",
];

/** Cards grouped by kind, each group's cards by impact, groups by their
 *  biggest card. Empty kinds are left out. */
export function groupByKind(
  items: Opportunity[],
): { kind: OpportunityKind; items: Opportunity[] }[] {
  const groups = KIND_ORDER.flatMap((kind) => {
    const inKind = sortBy(
      items.filter((item) => item.kind === kind),
      [(item) => item.impactClicks, "desc"],
    );
    return inKind.length > 0 ? [{ kind, items: inKind }] : [];
  });
  return sortBy(groups, [(group) => group.items[0].impactClicks, "desc"]);
}

const numberFormat = new Intl.NumberFormat("en", { maximumFractionDigits: 0 });

export function formatCount(value: number): string {
  return numberFormat.format(Math.round(value));
}

/** Extra clicks a month: one decimal under 10, whole numbers above. */
export function formatClicks(value: number): string {
  return value < 10 ? value.toFixed(1) : formatCount(value);
}

export function formatPosition(value: number): string {
  return value.toFixed(1);
}

export function formatPercent(value: number): string {
  return `${(value * 100).toFixed(1)}%`;
}

/** "2026-12-08" as "Tue 8 Dec". The date is a UTC day: no zone shifts it. */
export function formatRunDate(day: string): string {
  const date = new Date(`${day}T00:00:00Z`);
  if (Number.isNaN(date.getTime())) return day;
  return new Intl.DateTimeFormat("en", {
    weekday: "short",
    day: "numeric",
    month: "short",
    timeZone: "UTC",
  }).format(date);
}

/** Why the last run produced nothing, in words for the customer. */
export function runNotice(run: OpportunityRun): string | null {
  switch (run.status) {
    case "running":
      return "Running now. This takes about ten minutes, and nothing else is charged.";
    case "failed":
      return "The last run could not finish. It will not start again on its own.";
    case "skipped":
      switch (run.skipReason) {
        case "not_enough_credits":
          return `The last run was skipped: it needed up to ${run.maxCredits} credits and you had fewer. Nothing was charged.`;
        case "gsc_not_connected":
          return "The last run was skipped: Search Console is not connected.";
        case "not_enough_data":
          return "The last run was skipped: Search Console does not have enough searches for this site yet.";
        case "plan_required":
          return "The last run was skipped: your plan no longer includes weekly opportunities.";
        default:
          return "The last run was skipped. Nothing was charged.";
      }
    default:
      return null;
  }
}

/** One line under the schedule: what the next run can cost against what the
 *  workspace has. The maximum is the server's exact figure, never "about". */
export function nextRunLine(input: {
  nextRun?: string;
  maxCredits: number;
  credits: number | null;
}): string | null {
  if (!input.nextRun) return null;
  const day = formatRunDate(input.nextRun);
  if (input.maxCredits <= 0) return `Next run: ${day}. It uses no credits.`;
  const have =
    input.credits === null
      ? ""
      : `; you have ${formatCount(input.credits)} credits`;
  return `Next run: ${day}, at most ${input.maxCredits} credits${have}.`;
}

export function lacksCreditsForNextRun(
  maxCredits: number,
  credits: number | null,
): boolean {
  return credits !== null && maxCredits > 0 && credits < maxCredits;
}

const MAX_OUTLINE_HEADINGS = 8;

/** A new article's first draft, built from what the run already bought:
 *  People Also Ask questions and the sections most top results share. It is
 *  only headings; no paid call is made to make it. */
export function newArticleDraft(item: Opportunity): {
  title: string;
  targetKeyword: string;
  slug: string;
  metaDescription: string;
  content: string;
} {
  const keyword = item.query.trim();
  const title = keyword.charAt(0).toLocaleUpperCase() + keyword.slice(1);
  const headings: string[] = [];
  const seen = new Set<string>();
  const add = (text: string) => {
    const clean = text.replace(/\s+/g, " ").trim();
    const key = clean.toLocaleLowerCase();
    if (!clean || seen.has(key) || headings.length >= MAX_OUTLINE_HEADINGS)
      return;
    seen.add(key);
    headings.push(clean);
  };
  for (const question of item.enrichment?.questions ?? []) add(question);
  const counts = new Map<string, { text: string; pages: number }>();
  for (const page of item.enrichment?.competitors ?? []) {
    for (const heading of new Set(
      page.headings.map((h) => h.replace(/\s+/g, " ").trim()),
    )) {
      const key = heading.toLocaleLowerCase();
      counts.set(key, {
        text: heading,
        pages: (counts.get(key)?.pages ?? 0) + 1,
      });
    }
  }
  sortBy(
    [...counts.values()].filter((entry) => entry.pages >= 2),
    [(entry) => entry.pages, "desc"],
  ).forEach((entry) => add(entry.text));
  const slug = keyword
    .toLocaleLowerCase()
    .replace(/[^\p{L}\p{M}\p{N}]+/gu, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 80);
  return {
    title,
    targetKeyword: keyword,
    slug,
    metaDescription: "",
    content: headings.map((heading) => `## ${heading}\n\n`).join(""),
  };
}
