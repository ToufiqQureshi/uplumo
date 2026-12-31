import { useMemo, useState, type ReactNode } from "react";
import { ChevronRight } from "lucide-react";
import { sort } from "remeda";
import {
  getIssueDescriptor,
  ISSUE_SEVERITY_ORDER,
  type IssueSeverity,
} from "@/shared/audit-issues";
import type { AuditResultsData } from "@/client/features/audit/results/types";
import { SeverityBadge } from "@/client/features/audit/shared";
import { EmptyState } from "@/client/components/EmptyState";
import {
  AUDIT_ISSUE_OWNERS,
  AUDIT_OWNER_LABELS,
  type AuditIssueOwner,
} from "@/shared/audit-issue-owners";
import {
  ToggleGroup,
  ToggleGroupItem,
} from "@/client/components/ui/toggle-group";
import { AffectedUrlList } from "./AffectedUrlList";
import { ActionPlan } from "./ActionPlanCard";
import { issueScope, scopeLabel } from "./actionPlan";
import { OrphanPageRescue } from "./OrphanPageRescue";

type OwnerFilter = "all" | AuditIssueOwner;
const OWNER_FILTERS = ["all", "developer", "seo", "content"] as const;

const ownedBy = (issueType: string, owner: OwnerFilter) =>
  owner === "all" || (AUDIT_ISSUE_OWNERS[issueType] ?? []).includes(owner);

type AuditIssueRow = AuditResultsData["issues"][number];

const SEVERITY_RULE: Record<IssueSeverity, string> = {
  critical: "border-l-destructive/60",
  warning: "border-l-warning/60",
  info: "border-l-info/60",
};

const SEVERITY_LABEL: Record<IssueSeverity, string> = {
  critical: "Critical",
  warning: "Warning",
  info: "Info",
};

interface IssueGroup {
  issueType: string;
  severity: IssueSeverity;
  title: string;
  explanation: string;
  howToFix: string;
  issues: AuditIssueRow[];
}

export function resolveIssueSeverity(issue: {
  issueType: string;
  severity: string;
}): IssueSeverity {
  const descriptor = getIssueDescriptor(issue.issueType);
  if (descriptor) return descriptor.severity;
  return issue.severity === "critical" || issue.severity === "warning"
    ? issue.severity
    : "info";
}

function groupIssues(issues: AuditIssueRow[]): IssueGroup[] {
  const groups = new Map<string, IssueGroup>();
  for (const issue of issues) {
    let group = groups.get(issue.issueType);
    if (!group) {
      const descriptor = getIssueDescriptor(issue.issueType);
      group = {
        issueType: issue.issueType,
        severity: resolveIssueSeverity(issue),
        title: descriptor?.title ?? issue.issueType,
        explanation: descriptor?.explanation ?? "",
        howToFix: descriptor?.howToFix ?? "",
        issues: [],
      };
      groups.set(issue.issueType, group);
    }
    group.issues.push(issue);
  }

  return sort(
    Array.from(groups.values()),
    (a, b) =>
      ISSUE_SEVERITY_ORDER[a.severity] - ISSUE_SEVERITY_ORDER[b.severity] ||
      b.issues.length - a.issues.length,
  );
}

export function IssuesView({
  issues,
  ignoredIssues = [],
  pages,
  tabs,
}: {
  /** Issues that still count. Ignored ones come separately in `ignoredIssues`. */
  issues: AuditIssueRow[];
  ignoredIssues?: AuditIssueRow[];
  pages: AuditResultsData["pages"];
  tabs: ReactNode;
}) {
  const [owner, setOwner] = useState<OwnerFilter>("all");
  // "Show pages" in the action plan opens that issue's row: the counter makes
  // the row mount again open, even when the same issue is asked for twice.
  const [openRequest, setOpenRequest] = useState<{
    issueType: string;
    count: number;
  } | null>(null);
  const allGroups = useMemo(() => groupIssues(issues), [issues]);
  const groups = useMemo(
    () => allGroups.filter((group) => ownedBy(group.issueType, owner)),
    [allGroups, owner],
  );
  const ownerCount = (filter: OwnerFilter) =>
    allGroups.filter((group) => ownedBy(group.issueType, filter)).length;
  const showPages = (issueType: string) => {
    setOwner("all");
    setOpenRequest((previous) => ({
      issueType,
      count: (previous?.count ?? 0) + 1,
    }));
    requestAnimationFrame(() =>
      document
        .getElementById(`issue-${issueType}`)
        ?.scrollIntoView({ behavior: "smooth", block: "start" }),
    );
  };
  const ignoredByType = useMemo(() => {
    const byType = new Map<string, AuditIssueRow[]>();
    for (const issue of ignoredIssues) {
      byType.set(issue.issueType, [
        ...(byType.get(issue.issueType) ?? []),
        issue,
      ]);
    }
    return byType;
  }, [ignoredIssues]);
  // Issue types whose every page was ignored leave the main list.
  const fullyIgnoredGroups = useMemo(() => {
    const active = new Set(allGroups.map((group) => group.issueType));
    return groupIssues(
      ignoredIssues.filter(
        (issue) =>
          !active.has(issue.issueType) && ownedBy(issue.issueType, owner),
      ),
    );
  }, [allGroups, ignoredIssues, owner]);

  const sections = useMemo(
    () =>
      (["critical", "warning", "info"] as const)
        .map((severity) => ({
          severity,
          groups: groups.filter((group) => group.severity === severity),
        }))
        .filter((section) => section.groups.length > 0),
    [groups],
  );

  return (
    <div className="overflow-hidden rounded-xl border border-border bg-card">
      {tabs}
      {issues.length === 0 && ignoredIssues.length === 0 ? (
        <EmptyState
          variant="plain"
          title="No issues recorded for this audit."
          description="Either the site is in great shape, or this audit ran before issue checks existed — run a new audit to get the full report."
        />
      ) : (
        <div>
          <div className="flex flex-wrap items-center gap-2 border-b border-border px-4 py-2">
            <ToggleGroup
              value={[owner]}
              onValueChange={(value) => {
                const next = OWNER_FILTERS.find(
                  (filter) => filter === value[0],
                );
                if (next) setOwner(next);
              }}
              variant="outline"
              size="sm"
              aria-label="Filter problems by category"
            >
              {OWNER_FILTERS.map((filter) => (
                <ToggleGroupItem key={filter} value={filter}>
                  {filter === "developer"
                    ? "Website"
                    : filter === "all"
                      ? "All"
                      : AUDIT_OWNER_LABELS[filter]}
                  <span className="tabular-nums text-muted-foreground">
                    {ownerCount(filter)}
                  </span>
                </ToggleGroupItem>
              ))}
            </ToggleGroup>
          </div>
          {sections.map((section) => (
            <IssueSection
              key={section.severity}
              section={section}
              pages={pages}
              allIssues={issues}
              ignoredByType={ignoredByType}
              openRequest={openRequest}
            />
          ))}
          {sections.length === 0 && fullyIgnoredGroups.length === 0 && (
            <EmptyState variant="plain" title="No problems in this category." />
          )}
          {fullyIgnoredGroups.length > 0 && (
            <IgnoredGroups
              groups={fullyIgnoredGroups}
              pages={pages}
              allIssues={issues}
            />
          )}
          {issues.some(
            (issue) => (AUDIT_ISSUE_OWNERS[issue.issueType]?.length ?? 0) > 0,
          ) && (
            <details className="border-t border-border">
              <summary className="cursor-pointer px-4 py-3 text-sm font-medium">
                Suggested fix order
              </summary>
              <ActionPlan
                issues={issues}
                pagesCrawled={pages.length}
                onShowPages={showPages}
              />
            </details>
          )}
        </div>
      )}
    </div>
  );
}

function IgnoredGroups({
  groups,
  pages,
  allIssues,
}: {
  groups: IssueGroup[];
  pages: AuditResultsData["pages"];
  allIssues: AuditIssueRow[];
}) {
  const [open, setOpen] = useState(false);
  return (
    <div className="border-t border-border">
      <button
        type="button"
        className="w-full flex items-center gap-2 bg-muted/50 px-4 py-1.5 text-left text-sm text-muted-foreground"
        aria-expanded={open}
        onClick={() => setOpen((value) => !value)}
      >
        <ChevronRight
          className={`size-4 shrink-0 transition-transform ${open ? "rotate-90" : ""}`}
        />
        Ignored issues ({groups.length})
      </button>
      {open && (
        <div className="divide-y divide-border">
          {groups.map((group) => (
            <IssueRow
              key={group.issueType}
              group={{ ...group, issues: [] }}
              ignoredIssues={group.issues}
              pages={pages}
              allIssues={allIssues}
            />
          ))}
        </div>
      )}
    </div>
  );
}

function IssueSection({
  section,
  pages,
  allIssues,
  ignoredByType,
  openRequest,
}: {
  section: { severity: IssueSeverity; groups: IssueGroup[] };
  pages: AuditResultsData["pages"];
  allIssues: AuditIssueRow[];
  ignoredByType: Map<string, AuditIssueRow[]>;
  openRequest: { issueType: string; count: number } | null;
}) {
  const issueCount = section.groups.reduce(
    (sum, group) => sum + group.issues.length,
    0,
  );

  return (
    <div className="border-t border-border first:border-t-0">
      <div className="flex items-center gap-2 bg-muted/50 px-4 py-1.5 border-b border-border">
        <SeverityBadge severity={section.severity}>
          {SEVERITY_LABEL[section.severity]}
          <span className="tabular-nums">{issueCount}</span>
        </SeverityBadge>
      </div>
      <div className="divide-y divide-border">
        {section.groups.map((group) => {
          const requested = openRequest?.issueType === group.issueType;
          return (
            <IssueRow
              key={`${group.issueType}:${requested ? openRequest.count : 0}`}
              defaultOpen={requested}
              group={group}
              ignoredIssues={ignoredByType.get(group.issueType) ?? []}
              pages={pages}
              allIssues={allIssues}
            />
          );
        })}
      </div>
    </div>
  );
}

function IssueRow({
  group,
  ignoredIssues,
  pages,
  allIssues,
  defaultOpen = false,
}: {
  defaultOpen?: boolean;
  group: IssueGroup;
  ignoredIssues: AuditIssueRow[];
  pages: AuditResultsData["pages"];
  allIssues: AuditIssueRow[];
}) {
  const [open, setOpen] = useState(defaultOpen);

  return (
    <div
      id={`issue-${group.issueType}`}
      className={
        open
          ? `border-l-2 ${SEVERITY_RULE[group.severity]} bg-muted/30`
          : "border-l-2 border-l-transparent"
      }
    >
      <button
        type="button"
        className="w-full flex items-center gap-3 px-4 py-2.5 text-left hover:bg-muted/50 transition-colors"
        onClick={() => setOpen((value) => !value)}
        aria-expanded={open}
      >
        <span className="text-sm font-medium flex-1 min-w-0 truncate">
          {group.title}
        </span>
        <span className="text-xs tabular-nums text-muted-foreground shrink-0">
          {group.issues.length === 0
            ? `${ignoredIssues.length} ignored`
            : scopeLabel(issueScope(group.issues, pages.length), {
                seenOn: false,
              })}
        </span>
        <ChevronRight
          className={`size-4 shrink-0 text-muted-foreground transition-transform ${
            open ? "rotate-90" : ""
          }`}
        />
      </button>

      {open && (
        <div className="pl-4 pr-4 pb-4 pt-0.5 space-y-3">
          {group.explanation && (
            <p className="text-sm text-muted-foreground max-w-prose">
              {group.explanation}
            </p>
          )}
          {group.howToFix && (
            <p className="text-sm max-w-prose">
              <span className="font-medium">How to fix: </span>
              <span className="text-foreground/80">{group.howToFix}</span>
            </p>
          )}
          {group.issueType === "orphan-page" ? (
            <OrphanPageRescue
              issues={group.issues}
              pages={pages}
              allIssues={allIssues}
            />
          ) : null}
          <AffectedUrlList
            issues={group.issues}
            ignoredIssues={ignoredIssues}
            pages={pages}
          />
        </div>
      )}
    </div>
  );
}
