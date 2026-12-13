import { useMemo, useState } from "react";
import { useParams } from "@tanstack/react-router";
import { EditPageButton } from "@/client/features/content-editor/EditPageButton";
import type { AuditResultsData } from "@/client/features/audit/results/types";
import { useIgnoreActions } from "@/client/features/audit/results/useIgnoredIssues";
import { Button } from "@/client/components/ui/button";
import { parseIssueDetails } from "./actionPlan";

type AuditIssueRow = AuditResultsData["issues"][number];

export const MAX_RENDERED_URLS = 100;

/**
 * Check if a page can be edited (must be indexable and have content).
 * We hide Edit only when we positively know the page is unreadable (isIndexable === false)
 * or when we know it has no content (wordCount === 0).
 * If wordCount is null/undefined, we assume editable since we don't have definitive proof of emptiness.
 */
export function canBeEdited(page: AuditResultsData["pages"][number]): boolean {
  if (!page.isIndexable) {
    return false;
  }
  // If wordCount is null/undefined, treat as editable (we don't know for sure it's empty)
  if (page.wordCount === null || page.wordCount === undefined) {
    return true;
  }
  // Only block editing if we know wordCount is 0
  return page.wordCount !== 0;
}

/**
 * Whether an issue row is fixed by editing its page's text. A site-wide
 * issue (a server header, robots.txt) is one setting, not a page edit, so
 * opening the page in the editor would only make an unused draft.
 */
export function fixedByEditingPage(issue: { detailsJson: string | null }) {
  return parseIssueDetails(issue.detailsJson).siteWide !== true;
}

/**
 * The pages an issue was found on, each with its details and, when the page
 * loaded, a button that opens its text in the Content Editor.
 */
export function AffectedUrlList({
  issues,
  ignoredIssues = [],
  pages,
}: {
  issues: AuditIssueRow[];
  /** Rows of this issue type the user ignored; listed apart, with Restore. */
  ignoredIssues?: AuditIssueRow[];
  pages: AuditResultsData["pages"];
}) {
  // Only pages that loaded and can be edited can be opened in the editor.
  const { projectId } = useParams({ strict: false });
  const { ignore, restore } = useIgnoreActions(projectId);
  const [showIgnored, setShowIgnored] = useState(false);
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

  const row = (issue: AuditIssueRow, isIgnored: boolean) => (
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
        {!isIgnored &&
        projectId &&
        editable.has(issue.pageUrl) &&
        fixedByEditingPage(issue) ? (
          <EditPageButton
            projectId={projectId}
            url={issue.pageUrl}
            variant="ghost"
            label="Edit"
          />
        ) : null}
        {projectId ? (
          <Button
            type="button"
            size="xs"
            variant="ghost"
            aria-label={`${isIgnored ? "Restore" : "Ignore"}: ${issue.pageUrl}`}
            disabled={ignore.isPending || restore.isPending}
            onClick={() => {
              const pair = {
                issueType: issue.issueType,
                pageUrl: issue.pageUrl,
              };
              if (isIgnored) restore.mutate(pair);
              else ignore.mutate(pair);
            }}
          >
            {isIgnored ? "Restore" : "Ignore"}
          </Button>
        ) : null}
      </div>
      <IssueDetails detailsJson={issue.detailsJson} />
    </div>
  );

  return (
    <div className="space-y-2">
      {rendered.length > 0 && (
        <div className="max-h-[320px] overflow-y-auto rounded border border-border bg-card">
          {rendered.map((issue) => row(issue, false))}
          {remaining > 0 && (
            <div className="px-3 py-2 text-xs text-muted-foreground">
              …and {remaining} more — export the issues CSV for the full list.
            </div>
          )}
        </div>
      )}
      {ignoredIssues.length > 0 && (
        <div>
          <Button
            type="button"
            size="xs"
            variant="ghost"
            aria-expanded={showIgnored}
            onClick={() => setShowIgnored((value) => !value)}
          >
            Ignored ({ignoredIssues.length})
          </Button>
          {showIgnored && (
            <div className="mt-1 max-h-[320px] overflow-y-auto rounded border border-border bg-card">
              {ignoredIssues
                .slice(0, MAX_RENDERED_URLS)
                .map((issue) => row(issue, true))}
            </div>
          )}
        </div>
      )}
    </div>
  );
}

const plural = (count: number, word: string) =>
  `${count} ${count === 1 ? word : `${word}s`}`;

function linkSourceText(value: unknown): string {
  if (typeof value !== "object" || value === null) return String(value);
  const { url, anchor } = value as { url?: unknown; anchor?: unknown };
  return typeof anchor === "string" && anchor !== ""
    ? `${String(url)} (“${anchor}”)`
    : String(url);
}

/**
 * Formats an issue detail key-value pair into human-readable text.
 * Handles special keys and transforms raw data into readable strings.
 */
export function formatIssueDetail(key: string, value: unknown): string {
  if (key === "linkedFrom" && Array.isArray(value)) {
    return `Linked from: ${value.map(linkSourceText).join(", ")}`;
  }
  if (Array.isArray(value)) {
    const joined =
      key === "hops" ? value.join(" → ") : value.map(String).join(", ");
    if (key === "otherUrls") return `Same as: ${joined}`;
    if (key === "examples") return `For example: ${joined}`;
    if (key === "images") return `Images: ${joined}`;
    if (key === "missing") return `Missing: ${joined}`;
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
  if (key === "device") {
    return stringValue.charAt(0).toUpperCase() + stringValue.slice(1);
  }
  if (key === "lcpMs") {
    return `LCP ${(Number(stringValue) / 1000).toFixed(1)} s`;
  }
  if (key === "cls") {
    return `CLS ${Number(stringValue).toFixed(2)}`;
  }
  if (key === "inpMs") {
    return `INP ${Math.round(Number(stringValue))} ms`;
  }
  if (key === "crawlers") {
    return `Crawlers: ${stringValue}`;
  }
  if (key === "statusCode") return `HTTP ${stringValue}`;
  if (key === "linkCount") {
    return `Linked from ${plural(Number(stringValue), "page")}`;
  }
  if (key === "inSitemap") {
    return value === true ? "Listed in the sitemap" : "Not in the sitemap";
  }
  if (key === "groupSize") {
    return `${plural(Number(stringValue), "page")} share it`;
  }
  if (key === "pages") return plural(Number(stringValue), "page");
  if (key === "jump") return `Heading jump: ${stringValue}`;
  if (key === "title") return `Title: “${stringValue}”`;
  if (key === "description") return `Description: “${stringValue}”`;
  if (key === "shared") return `Shared text: “${stringValue}”`;
  if (key === "url") return `Opens at: ${stringValue}`;
  if (key === "shouldRedirectTo") return `Should redirect to: ${stringValue}`;
  if (key === "otherHost") return `Other address: ${stringValue}`;
  if (key === "redirectsTo") return `Redirects to: ${stringValue}`;
  if (key === "brokenBlocks") {
    return `${plural(Number(stringValue), "JSON-LD block")} broken`;
  }
  if (key === "blocks") {
    return `${plural(Number(stringValue), "JSON-LD block")} on the page`;
  }

  // Humanize unknown camelCase keys
  const humanized = key
    .replace(/([A-Z])/g, " $1") // Insert space before capitals
    .toLowerCase()
    .trim();
  const capitalized = humanized.charAt(0).toUpperCase() + humanized.slice(1);

  return `${capitalized}: ${stringValue}`;
}

/**
 * Every detail of one issue row as readable phrases. Site-wide issues say how
 * many pages they were seen on in one phrase; the siteWide flag itself is
 * shown by the issue's label, not here.
 */
export function formatIssueDetails(details: Record<string, unknown>): string[] {
  const entries = Object.entries(details).filter(
    ([key, value]) =>
      value !== null &&
      value !== undefined &&
      key !== "siteWide" &&
      !(Array.isArray(value) && value.length === 0),
  );
  const without = details.pagesWithout;
  const checked = details.pagesChecked;
  const lines: string[] = [];
  for (const [key, value] of entries) {
    if (key === "pagesChecked" && typeof without === "number") continue;
    if (key === "pagesWithout") {
      lines.push(
        typeof checked === "number"
          ? `Missing on ${Number(value)} of ${plural(checked, "page")} checked`
          : `Missing on ${plural(Number(value), "page")}`,
      );
      continue;
    }
    lines.push(formatIssueDetail(key, value));
  }
  return lines;
}

function IssueDetails({ detailsJson }: { detailsJson: string | null }) {
  const lines = useMemo(
    () => formatIssueDetails(parseIssueDetails(detailsJson)),
    [detailsJson],
  );
  if (lines.length === 0) return null;

  // Evidence wraps instead of truncating: "linked from" and the duplicate
  // lists are the part the reader needs.
  return (
    <span className="text-xs text-muted-foreground break-words">
      {lines.join(" · ")}
    </span>
  );
}
