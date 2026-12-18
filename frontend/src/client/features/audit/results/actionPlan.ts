import { sort } from "remeda";
import { z } from "zod";
import { getIssueDescriptor, type IssueSeverity } from "@/shared/audit-issues";
import {
  AUDIT_ISSUE_OWNERS,
  type AuditIssueOwner,
} from "@/shared/audit-issue-owners";
import type { AuditResultsData } from "@/client/features/audit/results/types";

type AuditIssueRow = AuditResultsData["issues"][number];

/** One thing to fix: every row of one issue type, worded as a task. */
interface ActionItem extends IssueScope {
  issueType: string;
  title: string;
  severity: IssueSeverity;
  owners: readonly AuditIssueOwner[];
  howToFix: string;
}

// A critical issue on one page outranks a warning on three: critical issues
// stop pages from being indexed or trusted at all.
const SEVERITY_WEIGHT: Record<IssueSeverity, number> = {
  critical: 10,
  warning: 3,
  info: 1,
};

/** How many tasks the action plan shows. */
const ACTION_PLAN_SIZE = 7;

const detailsSchema = z.record(z.string(), z.unknown());

/** An issue row's details object; {} when it has none. */
export function parseIssueDetails(
  detailsJson: string | null,
): Record<string, unknown> {
  // detailsJson is JSON.stringify of an object (auditApi), so this cannot throw.
  const parsed = detailsSchema.safeParse(
    detailsJson ? JSON.parse(detailsJson) : null,
  );
  return parsed.success ? parsed.data : {};
}

function issueDetails(issue: AuditIssueRow): Record<string, unknown> {
  return parseIssueDetails(issue.detailsJson);
}

function numberDetail(details: Record<string, unknown>, key: string) {
  const value = details[key];
  return typeof value === "number" && Number.isFinite(value) ? value : null;
}

interface IssueScope {
  /** One server or template setting fixes it for the whole site. */
  siteWide: boolean;
  /** Pages affected. For a site-wide issue, the pages it was seen on. */
  pageCount: number;
  /** Duplicate groups: each group is one decision. */
  groupCount: number | null;
}

/**
 * What the rows of one issue type reach: a duplicate group counts its pages, a
 * site-wide row the pages it was seen on (pagesCrawled when it does not say).
 */
export function issueScope(
  rows: AuditIssueRow[],
  pagesCrawled: number,
): IssueScope {
  const details = rows.map(issueDetails);
  const siteWide = details.some((detail) => detail.siteWide === true);
  const groupSizes = details.flatMap((detail) => {
    const size = numberDetail(detail, "groupSize");
    return size === null ? [] : [size];
  });
  if (groupSizes.length > 0) {
    return {
      siteWide,
      pageCount: groupSizes.reduce((sum, value) => sum + value, 0),
      groupCount: groupSizes.length,
    };
  }
  const pageCount = siteWide
    ? (details
        .map(
          (detail) =>
            numberDetail(detail, "pagesWithout") ??
            numberDetail(detail, "pages"),
        )
        .find((value) => value !== null) ?? pagesCrawled)
    : new Set(rows.map((row) => row.pageUrl)).size;
  return { siteWide, pageCount, groupCount: null };
}

/**
 * Groups issues into tasks and orders them by what fixing them is worth: the
 * severity times the pages it reaches. A site-wide setting reaches every page,
 * so one redirect rule outranks ten missing alt texts. Issue types nobody owns
 * (notes about the crawl itself) are not tasks.
 */
export function buildActionPlan(
  issues: AuditIssueRow[],
  pagesCrawled: number,
  size = ACTION_PLAN_SIZE,
): ActionItem[] {
  const byType = new Map<string, AuditIssueRow[]>();
  for (const issue of issues) {
    byType.set(issue.issueType, [
      ...(byType.get(issue.issueType) ?? []),
      issue,
    ]);
  }

  const items: Array<ActionItem & { score: number }> = [];
  for (const [issueType, rows] of byType) {
    const owners = AUDIT_ISSUE_OWNERS[issueType] ?? [];
    const descriptor = getIssueDescriptor(issueType);
    if (owners.length === 0 || !descriptor) continue;

    const { siteWide, pageCount, groupCount } = issueScope(rows, pagesCrawled);
    const reach = siteWide ? Math.max(pageCount, pagesCrawled) : pageCount;
    items.push({
      issueType,
      title: descriptor.title,
      severity: descriptor.severity,
      owners,
      howToFix: descriptor.howToFix,
      pageCount,
      siteWide,
      groupCount,
      score: SEVERITY_WEIGHT[descriptor.severity] * Math.max(reach, 1),
    });
  }

  return sort(
    items,
    (a, b) =>
      Number(b.issueType === "ai-crawlers-blocked") -
        Number(a.issueType === "ai-crawlers-blocked") ||
      b.score - a.score ||
      SEVERITY_WEIGHT[b.severity] - SEVERITY_WEIGHT[a.severity] ||
      a.title.localeCompare(b.title),
  )
    .slice(0, size)
    .map(({ score: _score, ...item }) => item);
}

/**
 * "Whole site (seen on 35 pages)", "3 groups (8 pages)" or "12 pages". The
 * issue list, where the rows show the pages, leaves out "seen on".
 */
export function scopeLabel(item: IssueScope, { seenOn = true } = {}): string {
  const pages = `${item.pageCount} ${item.pageCount === 1 ? "page" : "pages"}`;
  if (item.siteWide)
    return seenOn ? `Whole site (seen on ${pages})` : "Whole site";
  if (item.groupCount !== null) {
    return `${item.groupCount} ${item.groupCount === 1 ? "group" : "groups"} (${pages})`;
  }
  return pages;
}
