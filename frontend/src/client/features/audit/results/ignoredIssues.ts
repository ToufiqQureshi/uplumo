import type { IgnoredIssue } from "@/client/features/audit/auditApi";

interface IssueLike {
  issueType: string;
  pageUrl: string;
}

// JSON keeps the pair unambiguous even when a URL contains ":" or "|".
function pairKey(issueType: string, pageUrl: string): string {
  return JSON.stringify([issueType, pageUrl]);
}

/**
 * Splits issues into the ones that still count and the ones the user ignored.
 * An ignore is the pair (issueType, pageUrl): ignoring "missing-title" on one
 * page leaves the same issue on other pages, and other issues on that page.
 */
export function partitionIgnoredIssues<T extends IssueLike>(
  issues: T[],
  ignored: IgnoredIssue[],
): { active: T[]; ignored: T[] } {
  const keys = new Set(ignored.map((i) => pairKey(i.issueType, i.pageUrl)));
  const active: T[] = [];
  const hidden: T[] = [];
  for (const issue of issues) {
    (keys.has(pairKey(issue.issueType, issue.pageUrl)) ? hidden : active).push(
      issue,
    );
  }
  return { active, ignored: hidden };
}
