import { useState } from "react";
import { toast } from "sonner";
import type { AuditResultsData } from "@/client/features/audit/results/types";
import { Button } from "@/client/components/ui/button";
import { getOrphanLinkCandidates } from "@/client/features/audit/orphanLinkCandidates";
import { MAX_RENDERED_URLS } from "./AffectedUrlList";

type AuditIssueRow = AuditResultsData["issues"][number];

export function OrphanPageRescue({
  issues,
  pages,
  allIssues,
}: {
  issues: AuditIssueRow[];
  pages: AuditResultsData["pages"];
  allIssues: AuditIssueRow[];
}) {
  const orphanIssues = issues.slice(0, MAX_RENDERED_URLS);
  return (
    <div className="space-y-2 rounded-md border border-border bg-card p-3">
      <div>
        <p className="text-sm font-medium">Suggested pages to link from</p>
        <p className="text-xs text-muted-foreground">
          Matched from titles and URLs in this crawl. Review page context before
          adding a link.
        </p>
      </div>
      {orphanIssues.map((issue) => (
        <OrphanPageSuggestion
          key={issue.id}
          issue={issue}
          pages={pages}
          allIssues={allIssues}
        />
      ))}
      {issues.length > orphanIssues.length ? (
        <p className="text-xs text-muted-foreground">
          Suggestions shown for the first {orphanIssues.length} orphan pages.
        </p>
      ) : null}
    </div>
  );
}

function OrphanPageSuggestion({
  issue,
  pages,
  allIssues,
}: {
  issue: AuditIssueRow;
  pages: AuditResultsData["pages"];
  allIssues: AuditIssueRow[];
}) {
  const [open, setOpen] = useState(false);
  const candidates = open
    ? getOrphanLinkCandidates(issue.pageUrl, pages, allIssues)
    : [];

  return (
    <div className="space-y-1.5 border-t border-border pt-2 first:border-t-0 first:pt-0">
      <p className="break-all text-xs font-medium">Orphan: {issue.pageUrl}</p>
      <Button
        type="button"
        size="xs"
        variant="ghost"
        aria-expanded={open}
        onClick={() => setOpen((current) => !current)}
      >
        {open ? "Hide suggestions" : "Show suggested pages"}
      </Button>
      {open ? (
        candidates.length ? (
          <ul className="space-y-1.5">
            {candidates.map((candidate) => (
              <li
                key={candidate.sourceUrl}
                className="flex flex-wrap items-center gap-2 text-xs"
              >
                <a
                  href={candidate.sourceUrl}
                  target="_blank"
                  rel="noreferrer"
                  className="min-w-0 flex-1 break-all underline underline-offset-4"
                >
                  {candidate.sourceTitle}
                </a>
                <Button
                  type="button"
                  size="xs"
                  variant="outline"
                  onClick={() =>
                    void copyLinkSnippet(
                      candidate.targetUrl,
                      candidate.targetTitle,
                    )
                  }
                >
                  Copy link snippet
                </Button>
              </li>
            ))}
          </ul>
        ) : (
          <p className="text-xs text-muted-foreground">
            No closely related source page was found in this crawl.
          </p>
        )
      ) : null}
    </div>
  );
}

async function copyLinkSnippet(targetUrl: string, targetTitle: string) {
  if (!navigator.clipboard?.writeText) {
    toast.error("Clipboard access is not available in this browser");
    return;
  }
  const snippet = `<a href="${escapeHtml(targetUrl)}">${escapeHtml(targetTitle)}</a>`;
  try {
    await navigator.clipboard.writeText(snippet);
    toast.success("Link snippet copied");
  } catch {
    toast.error("Could not copy link snippet");
  }
}

function escapeHtml(value: string) {
  return value.replace(/[&<>"']/g, (character) => {
    switch (character) {
      case "&":
        return "&amp;";
      case "<":
        return "&lt;";
      case ">":
        return "&gt;";
      case '"':
        return "&quot;";
      default:
        return "&#39;";
    }
  });
}
