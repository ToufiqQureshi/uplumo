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
  weak_page: "Page ranks too low",
  dropped_page: "Page dropped out of Google",
  foreign_hosts: "Traffic on other subdomains",
};

export const KIND_HINTS: Record<OpportunityKind, string> = {
  striking_distance: "Improve the page you already have.",
  ctr_gap: "Rewrite the title and description.",
  cannibalization: "Pick one main page for the search.",
  decay: "Refresh a page that is fading.",
  content_gap: "Write a new article.",
  weak_page: "Expand a page that ranks far down for this question.",
  dropped_page: "Check why Google no longer shows this page.",
  foreign_hosts: "Check these subdomains are yours.",
};

const KIND_ORDER: OpportunityKind[] = [
  "striking_distance",
  "ctr_gap",
  "cannibalization",
  "decay",
  "weak_page",
  "dropped_page",
  "content_gap",
];

/** The free warning card that goes above everything else, if there is one. */
export function subdomainWarning(items: Opportunity[]): Opportunity | null {
  return items.find((item) => item.kind === "foreign_hosts") ?? null;
}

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
