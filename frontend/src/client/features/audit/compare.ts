import type {
  AuditHistory,
  AuditResultsData,
} from "@/client/features/audit/auditApi";

type AuditChange = {
  url: string;
  field:
    | "Title"
    | "Meta description"
    | "Canonical URL"
    | "Indexability"
    | "HTTP status";
  before: string;
  after: string;
};

type IssueTypeCount = {
  type: string;
  count: number;
};

/**
 * Selects the most recent pair of completed audits with the same start URL.
 * If projectDomain is provided, prefers pairs whose start URL host matches it.
 * Falls back to any same-start-URL pair only if the project domain has fewer than 2.
 */
export function latestComparablePair(
  history: AuditHistory,
  projectDomain?: string,
) {
  // Group completed audits by normalized start URL
  const auditsByStartUrl = new Map<string, Array<AuditHistory[number]>>();
  for (const audit of history) {
    if (audit.status !== "completed") continue;
    const key = normalizeUrl(audit.startUrl);
    if (!auditsByStartUrl.has(key)) {
      auditsByStartUrl.set(key, []);
    }
    auditsByStartUrl.get(key)!.push(audit);
  }

  // Find the most recent pair for each start URL
  let bestPair: AuditHistory[number][] = [];
  let isProjectDomainMatch = false;

  for (const [startUrl, audits] of auditsByStartUrl) {
    if (audits.length < 2) continue;

    // Get the two most recent audits for this start URL
    const pair = audits.slice(0, 2);

    // Check if this pair's start URL matches the project domain
    const pairHost = extractHost(startUrl);
    const isMatch =
      !projectDomain ||
      pairHost === projectDomain ||
      pairHost === `www.${projectDomain}`;

    // Update best pair if:
    // 1. We found a project domain match and this one is too
    // 2. We haven't found any pair yet
    // 3. We haven't found a project domain match, so update with any pair
    if (isMatch && !bestPair.length) {
      bestPair = pair;
      isProjectDomainMatch = isMatch;
    } else if (!isProjectDomainMatch && isMatch && bestPair.length) {
      // Replace non-domain-matched pair with domain-matched pair
      bestPair = pair;
      isProjectDomainMatch = true;
    }
  }

  return bestPair;
}

function extractHost(urlString: string): string {
  try {
    const url = new URL(urlString);
    return url.hostname;
  } catch {
    return urlString;
  }
}

export function compareAuditResults(
  older: AuditResultsData,
  newer: AuditResultsData,
) {
  const oldPages = new Map(
    older.pages.map((page) => [normalizeUrl(page.url), page]),
  );
  const newPages = new Map(
    newer.pages.map((page) => [normalizeUrl(page.url), page]),
  );
  const changes: AuditChange[] = [];
  let addedPages = 0;
  let removedPages = 0;

  for (const [key, page] of newPages) {
    const previous = oldPages.get(key);
    if (!previous) {
      addedPages++;
      continue;
    }
    addChange(changes, page.url, "Title", previous.title, page.title);
    addChange(
      changes,
      page.url,
      "Meta description",
      previous.metaDescription,
      page.metaDescription,
    );
    addChange(
      changes,
      page.url,
      "Canonical URL",
      previous.canonicalUrl,
      page.canonicalUrl,
    );
    addChange(
      changes,
      page.url,
      "Indexability",
      previous.isIndexable ? "Indexable" : "Noindex",
      page.isIndexable ? "Indexable" : "Noindex",
    );
    addChange(
      changes,
      page.url,
      "HTTP status",
      previous.statusCode?.toString() ?? "Unknown",
      page.statusCode?.toString() ?? "Unknown",
    );
  }
  for (const key of oldPages.keys()) {
    if (!newPages.has(key)) removedPages++;
  }

  // Check for settings differences
  const settingsDifferent = settingsAreDifferent(
    older.audit.config,
    newer.audit.config,
  );

  // Calculate issue type changes
  const issueTypeChanges = calculateIssueTypeChanges(
    older.issues,
    newer.issues,
  );

  return {
    changes,
    addedPages,
    removedPages,
    oldIssueCount: older.issues.length,
    newIssueCount: newer.issues.length,
    issueDelta: newer.issues.length - older.issues.length,
    settingsDifferent,
    issueTypeChanges,
  };
}

/**
 * Check if audit settings differ between two audits.
 * Only compares fields that exist in the config object.
 */
function settingsAreDifferent(
  olderConfig: AuditResultsData["audit"]["config"],
  newerConfig: AuditResultsData["audit"]["config"],
): boolean {
  const fieldsToCompare: Array<keyof AuditResultsData["audit"]["config"]> = [
    "renderJavaScript",
    "lighthouseStrategy",
    "maxPages",
  ];

  for (const field of fieldsToCompare) {
    if (field in olderConfig && field in newerConfig) {
      if (olderConfig[field] !== newerConfig[field]) {
        return true;
      }
    }
  }
  return false;
}

/**
 * Calculate which issue types were added or removed between two audits.
 */
function calculateIssueTypeChanges(
  olderIssues: AuditResultsData["issues"],
  newerIssues: AuditResultsData["issues"],
): Array<{ type: string; added: number; removed: number }> {
  const oldTypeCounts = new Map<string, number>();
  const newTypeCounts = new Map<string, number>();

  for (const issue of olderIssues) {
    oldTypeCounts.set(
      issue.issueType,
      (oldTypeCounts.get(issue.issueType) ?? 0) + 1,
    );
  }
  for (const issue of newerIssues) {
    newTypeCounts.set(
      issue.issueType,
      (newTypeCounts.get(issue.issueType) ?? 0) + 1,
    );
  }

  const allTypes = new Set([...oldTypeCounts.keys(), ...newTypeCounts.keys()]);
  const changes: Array<{ type: string; added: number; removed: number }> = [];

  for (const type of allTypes) {
    const oldCount = oldTypeCounts.get(type) ?? 0;
    const newCount = newTypeCounts.get(type) ?? 0;
    if (oldCount !== newCount) {
      changes.push({
        type,
        added: Math.max(0, newCount - oldCount),
        removed: Math.max(0, oldCount - newCount),
      });
    }
  }

  return changes.sort((a, b) => {
    // Sort by largest changes first
    const aDelta = Math.abs(a.added - a.removed);
    const bDelta = Math.abs(b.added - b.removed);
    return bDelta - aDelta;
  });
}

function normalizeUrl(rawUrl: string) {
  try {
    const url = new URL(rawUrl);
    url.hash = "";
    if (url.pathname.length > 1) url.pathname = url.pathname.replace(/\/$/, "");
    return url.toString();
  } catch {
    return rawUrl;
  }
}

function addChange(
  changes: AuditChange[],
  url: string,
  field: AuditChange["field"],
  before: string | null,
  after: string | null,
) {
  if ((before ?? "") === (after ?? "")) return;
  changes.push({
    url,
    field,
    before: before || "Empty",
    after: after || "Empty",
  });
}
