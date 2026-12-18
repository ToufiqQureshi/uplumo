// The crawl stores issue rows, not successful checks or coverage per check.
// Order observed findings by what to fix first. Never turn no row into a pass.
const CHECKS = [
  { issue: "ai-crawlers-blocked", label: "AI search crawler access" },
  {
    issue: "javascript-rendering-suspected",
    label: "Content readable without JavaScript",
  },
  {
    issue: "missing-business-schema",
    label: "Business details in structured data",
  },
  {
    issue: "no-question-answers",
    label: "Pages that answer customer questions",
  },
  { issue: "several-phone-numbers", label: "Consistent business phone number" },
  { issue: "missing-llms-txt", label: "llms.txt (optional)" },
] as const;

export function aiReadiness(issueTypes: readonly string[]) {
  const observed = new Set(issueTypes);
  return CHECKS.map((check) => ({
    ...check,
    observed: observed.has(check.issue),
  }));
}
