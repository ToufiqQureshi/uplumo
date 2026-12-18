import { getIssueDescriptor } from "@/shared/audit-issues";
import { aiReadiness } from "./aiReadiness";

/** Results from this crawl, not a score or evidence of real AI citations. */
export function AiReadinessCard({
  issueTypes,
  urlsCrawled,
}: {
  issueTypes: readonly string[];
  urlsCrawled: number;
}) {
  const checks = aiReadiness(issueTypes);
  const findings = checks.filter((check) => check.observed);
  return (
    <section
      aria-labelledby="ai-readiness"
      className="space-y-3 rounded-xl border bg-card p-5"
    >
      <h2 id="ai-readiness" className="text-lg font-semibold">
        AI search findings
      </h2>
      <p className="text-sm text-muted-foreground">
        {urlsCrawled} {urlsCrawled === 1 ? "URL" : "URLs"} crawled. This report
        lists problems recorded during the crawl, not whether AI mentioned you.
        Checks without recorded evidence have no pass or fail result.
      </p>
      {findings.length === 0 ? (
        <p className="text-sm">No AI search issues were recorded.</p>
      ) : (
        <ol className="divide-y rounded-lg border">
          {findings.map((check) => {
            const descriptor = getIssueDescriptor(check.issue);
            return (
              <li key={check.issue} className="p-3">
                <details>
                  <summary className="cursor-pointer font-medium">
                    {check.label}
                  </summary>
                  {descriptor ? (
                    <div className="mt-2 space-y-2 text-sm">
                      <p className="text-muted-foreground">
                        {descriptor.explanation}
                      </p>
                      <p>{descriptor.howToFix}</p>
                    </div>
                  ) : null}
                </details>
              </li>
            );
          })}
        </ol>
      )}
      <details className="text-sm text-muted-foreground">
        <summary className="cursor-pointer">What this crawl recorded</summary>
        <ul className="mt-2 space-y-1">
          {checks.map((check) => (
            <li key={check.issue}>
              {check.label}:{" "}
              {check.observed ? "Finding recorded" : "Not confirmed"}
            </li>
          ))}
        </ul>
      </details>
    </section>
  );
}
