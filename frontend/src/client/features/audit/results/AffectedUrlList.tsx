import { useMemo } from "react";
import { useParams } from "@tanstack/react-router";
import { EditPageButton } from "@/client/features/content-editor/EditPageButton";
import type { AuditResultsData } from "@/client/features/audit/results/types";

type AuditIssueRow = AuditResultsData["issues"][number];

export const MAX_RENDERED_URLS = 100;

/**
 * Check if a page can be edited (must be indexable).
 * We hide Edit only when we positively know the page is unreadable (isIndexable === false).
 * When status code shows the page loaded (checked by caller), we allow editing even if
 * wordCount is 0, since we can't be certain it's a JavaScript shell without other signals.
 */
export function canBeEdited(page: AuditResultsData["pages"][number]): boolean {
  return page.isIndexable;
}

/**
 * The pages an issue was found on, each with its details and, when the page
 * loaded, a button that opens its text in the Content Editor.
 */
export function AffectedUrlList({
  issues,
  pages,
}: {
  issues: AuditIssueRow[];
  pages: AuditResultsData["pages"];
}) {
  // Only pages that loaded and can be edited can be opened in the editor.
  const { projectId } = useParams({ strict: false });
  const editable = new Set(
    pages
      .filter(
        (p) =>
          p.statusCode !== null &&
          p.statusCode >= 200 &&
          p.statusCode < 300 &&
          canBeEdited(p),
      )
      .map((p) => p.url),
  );
  const rendered = issues.slice(0, MAX_RENDERED_URLS);
  const remaining = issues.length - rendered.length;

  return (
    <div className="max-h-[320px] overflow-y-auto rounded border border-border bg-card">
      {rendered.map((issue) => (
        <div
          key={issue.id}
          className="px-3 py-1.5 text-sm flex flex-col gap-0.5 border-b border-border last:border-b-0"
        >
          <div className="flex min-w-0 items-center gap-2">
            <a
              className="min-w-0 flex-1 truncate text-foreground/80 hover:underline"
              href={issue.pageUrl}
              target="_blank"
              rel="noreferrer"
              title={issue.pageUrl}
            >
              {issue.pageUrl}
            </a>
            {projectId && editable.has(issue.pageUrl) ? (
              <EditPageButton
                projectId={projectId}
                url={issue.pageUrl}
                variant="ghost"
                label="Edit"
              />
            ) : null}
          </div>
          <IssueDetails detailsJson={issue.detailsJson} />
        </div>
      ))}
      {remaining > 0 && (
        <div className="px-3 py-2 text-xs text-muted-foreground">
          …and {remaining} more — export the issues CSV for the full list.
        </div>
      )}
    </div>
  );
}

// AuditRepository is the only writer and always stores JSON.stringify of a
// details object, so the parse cannot throw.
function parseDetails(detailsJson: string): Array<[string, unknown]> | null {
  const parsed: unknown = JSON.parse(detailsJson);
  if (typeof parsed === "object" && parsed !== null && !Array.isArray(parsed)) {
    return Object.entries(parsed);
  }
  return null;
}

/**
 * Formats an issue detail key-value pair into human-readable text.
 * Handles special keys and transforms raw data into readable strings.
 */
export function formatIssueDetail(key: string, value: unknown): string {
  // Handle arrays
  if (Array.isArray(value)) {
    const joined =
      key === "hops" ? value.join(" → ") : value.map(String).join(", ");
    return joined;
  }

  const stringValue = String(value);

  // Handle specific keys
  if (key === "imagesMissingAlt") {
    return `${stringValue} images missing alt`;
  }
  if (key === "imagesTotal") {
    return `${stringValue} total images`;
  }
  if (key === "wordCount") {
    return `${stringValue} ${Number(stringValue) === 1 ? "word" : "words"}`;
  }
  if (key === "count") {
    return `${stringValue} items`;
  }
  if (key === "length") {
    return `${stringValue} characters`;
  }
  if (key === "xRobotsTag") {
    return `X-Robots-Tag: ${stringValue}`;
  }
  if (key === "crawlers") {
    return `Crawlers: ${stringValue}`;
  }

  // Humanize unknown camelCase keys
  const humanized = key
    .replace(/([A-Z])/g, " $1") // Insert space before capitals
    .toLowerCase()
    .trim();
  const capitalized = humanized.charAt(0).toUpperCase() + humanized.slice(1);

  return `${capitalized}: ${stringValue}`;
}

function IssueDetails({ detailsJson }: { detailsJson: string | null }) {
  const details = useMemo(
    () => (detailsJson ? parseDetails(detailsJson) : null),
    [detailsJson],
  );

  if (!details) return null;

  const entries = details.filter(
    ([, value]) => value !== null && value !== undefined,
  );
  if (entries.length === 0) return null;

  return (
    <span className="text-xs text-muted-foreground truncate">
      {entries.map(([key, value]) => formatIssueDetail(key, value)).join(" · ")}
    </span>
  );
}
