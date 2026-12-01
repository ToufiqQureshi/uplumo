import { sortBy } from "remeda";
import type { ScoreCheck } from "./scoring";
/** Only applicable unfinished checks can become a paid writing task. */
export function nextEdits(checks: ScoreCheck[]) {
  return sortBy(
    checks.filter((c) => c.weight > 0 && !c.passed && c.earned < c.weight),
    [(c) => c.weight - c.earned, "desc"],
    [(c) => c.id, "asc"],
  ).slice(0, 3);
}
export function taskInstructions(
  task: Pick<ScoreCheck, "label" | "detail"> | undefined,
  instructions: string,
) {
  if (!task) return instructions;
  return [
    instructions.slice(0, 1100),
    `Selected editorial issue: ${task.label.slice(0, 120)}. ${task.detail.slice(0, 550)}`,
    "Address this issue in the selected passage. Preserve the writer's meaning. Do not invent statistics, sources, testimonials or experience; mark facts that require verification.",
  ]
    .filter(Boolean)
    .join("\n")
    .slice(0, 2000);
}

export type CheckActionKind =
  | "write"
  | "publish-tab"
  | "search-description"
  | "image-alt"
  | "title";
type CheckAction = { kind: CheckActionKind; label: string };

const WRITE_ACTION: CheckAction = {
  kind: "write",
  label: "Prepare focused writing task",
};
// Checks the AI writer cannot fix go where the writer can. Every other check
// is a wording or structure problem in the article text, so it becomes a
// focused writing task.
const CHECK_ACTIONS: Record<string, CheckAction> = {
  author: { kind: "publish-tab", label: "Open Publish tab" },
  freshness: { kind: "publish-tab", label: "Open Publish tab" },
  "search-description": {
    kind: "search-description",
    label: "Write search description",
  },
  "alt-text": { kind: "image-alt", label: "Find images to fix" },
  title: { kind: "title", label: "Edit title" },
};

export const checkActionFor = (id: string): CheckAction =>
  CHECK_ACTIONS[id] ?? WRITE_ACTION;
