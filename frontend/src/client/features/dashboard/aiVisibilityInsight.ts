import { sortBy } from "remeda";
import { countOf } from "@/client/features/analytics/presentation";
import type { TrackingAnswer } from "@/client/features/ai-search/trackingApi";

type Run = {
  id: string;
  status: string;
  answered: number;
  mentioned: number;
  cited: number;
};

/**
 * The newest check with answers, and the one before it. A partial check (one
 * engine failed) still holds real answers, so it counts.
 */
export function latestChecks<T extends Run>(runs: T[]): [T?, T?] {
  const usable = runs.filter(
    (run) =>
      (run.status === "completed" || run.status === "partial") &&
      run.answered > 0,
  );
  return [usable[0], usable[1]];
}

/** A check is queued or running, so its result is on the way. */
export function checkPending(runs: { status: string }[]): boolean {
  return runs.some((r) => r.status === "queued" || r.status === "running");
}

/**
 * Why there is no check with answers yet: nothing saved ("setup"), questions
 * saved but never checked ("saved"), a check on its way ("running"), or the
 * last check got no answers ("failed").
 */
export function noCheckYet(
  configuration: { prompts: unknown[] } | null,
  runs: { status: string }[],
): "setup" | "saved" | "running" | "failed" {
  if (!configuration || configuration.prompts.length === 0) return "setup";
  if (checkPending(runs)) return "running";
  return runs.length > 0 ? "failed" : "saved";
}

/** The domains AI cited instead of you, most cited first. */
export function citedInstead(answers: TrackingAnswer[], limit = 3) {
  const counts = new Map<string, number>();
  for (const answer of answers) {
    if (answer.status !== "completed") continue;
    const domains = new Set(
      answer.citations
        .filter((c) => !c.matchedBrand && c.domain)
        .map((c) => c.domain!.replace(/^www\./, "")),
    );
    for (const domain of domains)
      counts.set(domain, (counts.get(domain) ?? 0) + 1);
  }
  return sortBy(
    [...counts].map(([domain, answersCiting]) => ({ domain, answersCiting })),
    [(row) => row.answersCiting, "desc"],
    (row) => row.domain,
  ).slice(0, limit);
}

/** What to do next, and where in Uplumo to do it. */
export function aiNextStep(mentionRate: number, citationRate: number) {
  if (mentionRate === 0)
    return {
      text: "AI did not name you in any answer. Write a page that answers these questions directly.",
      label: "Write the page",
      to: "content-editor",
    } as const;
  if (citationRate === 0)
    return {
      text: "AI names you but links to other sites. Add a clear answer and FAQ on your own page so AI can cite it.",
      label: "Improve a page",
      to: "content-editor",
    } as const;
  return {
    text: "AI names and cites you. Keep these pages fresh and track more questions.",
    label: "Track more questions",
    to: "prompt-tracking",
  } as const;
}

/** "↑ from 20%" style change against the previous check, or "". */
export function shareChange(now: number, before: number | undefined) {
  if (
    before === undefined ||
    Math.round(now * 100) === Math.round(before * 100)
  )
    return "";
  return `${now > before ? "↑" : "↓"} from ${Math.round(before * 100)}%`;
}

/** "1 answer" or "3 answers". */
export function answersLabel(count: number) {
  return countOf(count, "answer", "answers");
}

/**
 * The tile's small line: the change against the previous check, or else
 * the count behind the share, so "0%" from one answer reads as "0 of 1".
 */
export function shareHint(part: number, answered: number, change: string) {
  return (
    change || `${part.toLocaleString("en-US")} of ${answersLabel(answered)}`
  );
}

/**
 * Where a "why AI does not cite you" reason is fixed: the content editor
 * with the question as its keyword, or AI visibility setup to track the
 * businesses AI names instead. Opening either spends nothing.
 */
export function gapFix(
  action:
    | { kind: "write"; label: string; keyword: string }
    | { kind: "track"; label: string },
) {
  return action.kind === "write"
    ? { screen: "content-editor" as const, keyword: action.keyword }
    : { screen: "setup" as const, keyword: undefined };
}
