import { sort } from "remeda";
import { useQuery } from "@tanstack/react-query";
import { CheckCircle } from "lucide-react";
import { Badge } from "@/client/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/client/components/ui/card";
import { Spinner } from "@/client/components/ui/spinner";
import {
  getPublicRoleReport,
  SHARE_ROLE_LABELS,
  type PublicRoleReport as RoleReport,
} from "@/client/features/audit/share/shareApi";
import {
  extractHostname,
  formatDate,
  SeverityBadge,
} from "@/client/features/audit/shared";
import { formatIssueDetails } from "@/client/features/audit/results/AffectedUrlList";
import { ApiError } from "@/client/lib/uplumoApi";

/** One page's details, worded the same way as the issues screen. */
export function evidenceLine(item: {
  pageUrl: string;
  details: Record<string, unknown>;
}): string {
  const sorted = Object.fromEntries(
    sort(Object.entries(item.details), ([a], [b]) => a.localeCompare(b)),
  );
  const details = formatIssueDetails(sorted).join(" · ");
  if (!details) return item.pageUrl;
  return item.pageUrl ? `${item.pageUrl} - ${details}` : details;
}

/** "Whole site", "3 groups" or "12 pages" for one issue of the report. */
export function reportScope(issue: {
  affectedUrlCount: number;
  evidence: Array<{ details: Record<string, unknown> }>;
}): string {
  if (issue.evidence.some((item) => item.details.siteWide === true)) {
    return "Whole site";
  }
  const count = issue.affectedUrlCount;
  if (
    issue.evidence.some((item) => typeof item.details.groupSize === "number")
  ) {
    return `${count} ${count === 1 ? "group" : "groups"}`;
  }
  return `${count} ${count === 1 ? "page" : "pages"}`;
}

/** The message shown when the report could not be loaded. */
export function unavailableMessage(error: unknown): string {
  if (error instanceof ApiError && error.status === 404) {
    return "This report link has expired or was revoked. Ask the person who sent it for a new link.";
  }
  if (error instanceof ApiError && error.status === 429) {
    return "Too many requests from your network. Try again in a minute.";
  }
  return "We could not load this report. Try again later.";
}

/** A report opened from a share link. It needs no account. */
export function PublicRoleReportPage({ token }: { token: string }) {
  const reportQuery = useQuery({
    queryKey: ["public-audit-report", token],
    queryFn: () => getPublicRoleReport(token),
    retry: false,
    refetchOnWindowFocus: false,
  });

  return (
    <main className="mx-auto max-w-4xl space-y-4 px-4 py-6 md:px-6 md:py-8">
      {reportQuery.isPending ? (
        <div className="flex justify-center py-16">
          <Spinner />
        </div>
      ) : reportQuery.isError ? (
        <Card>
          <CardHeader>
            <CardTitle>Report unavailable</CardTitle>
            <CardDescription>
              {unavailableMessage(reportQuery.error)}
            </CardDescription>
          </CardHeader>
        </Card>
      ) : (
        <ReportBody report={reportQuery.data} />
      )}
    </main>
  );
}

function ReportBody({ report }: { report: RoleReport }) {
  const { audit, summary } = report;
  const counts = [
    ["Issues", summary.total],
    ["Critical", summary.critical],
    ["Warnings", summary.warning],
    ["Notices", summary.info],
  ] as const;
  return (
    <>
      <header className="space-y-1">
        <p className="text-sm text-muted-foreground">
          Site audit &middot; {SHARE_ROLE_LABELS[report.role]} report
        </p>
        <h1 className="text-2xl font-semibold tracking-tight">
          {extractHostname(audit.startUrl)}
        </h1>
        <p className="text-sm text-muted-foreground">
          {audit.pagesCrawled} {audit.pagesCrawled === 1 ? "page" : "pages"}{" "}
          checked
          {audit.completedAt ? ` on ${formatDate(audit.completedAt)}` : ""}
        </p>
      </header>

      <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        {counts.map(([label, value]) => (
          <Card key={label} size="sm">
            <CardContent>
              <p className="text-2xl font-semibold">{value}</p>
              <p className="text-xs text-muted-foreground">{label}</p>
            </CardContent>
          </Card>
        ))}
      </div>

      {report.issues.length === 0 ? (
        <Card>
          <CardHeader>
            <CardTitle>No issues found for this role</CardTitle>
            <CardDescription>
              The checks that ran for this role found nothing to fix.
            </CardDescription>
          </CardHeader>
        </Card>
      ) : (
        report.issues.map((issue) => (
          <Card key={issue.type}>
            <CardHeader>
              <div className="flex flex-wrap items-center gap-2">
                <SeverityBadge severity={issue.severity}>
                  {issue.severity}
                </SeverityBadge>
                <CardTitle>{issue.title}</CardTitle>
                <Badge variant="outline">{reportScope(issue)}</Badge>
              </div>
              {issue.explanation ? (
                <CardDescription>{issue.explanation}</CardDescription>
              ) : null}
            </CardHeader>
            <CardContent className="space-y-3 text-sm">
              {issue.howToFix ? (
                <div>
                  <h3 className="font-medium">How to fix</h3>
                  <p className="text-muted-foreground">{issue.howToFix}</p>
                </div>
              ) : null}
              {issue.snippet ? (
                <pre className="overflow-x-auto rounded-md bg-muted p-3 text-xs">
                  <code>{issue.snippet}</code>
                </pre>
              ) : null}
              {issue.evidence.length > 0 ? (
                <div>
                  <h3 className="font-medium">What we found</h3>
                  <ul className="list-disc space-y-1 pl-5 break-words text-muted-foreground">
                    {issue.evidence.map((item) => {
                      const line = evidenceLine(item);
                      return <li key={line}>{line}</li>;
                    })}
                  </ul>
                </div>
              ) : null}
              {issue.affectedUrls.length > 0 ? (
                <div>
                  <h3 className="font-medium">Affected pages</h3>
                  <ul className="space-y-1 break-all font-mono text-xs text-muted-foreground">
                    {issue.affectedUrls.map((url) => (
                      <li key={url}>{url}</li>
                    ))}
                  </ul>
                  {issue.affectedUrlCount > issue.affectedUrls.length ? (
                    <p className="mt-1 text-xs text-muted-foreground">
                      and {issue.affectedUrlCount - issue.affectedUrls.length}{" "}
                      more
                    </p>
                  ) : null}
                </div>
              ) : null}
            </CardContent>
          </Card>
        ))
      )}

      {report.passed.length > 0 ? (
        <Card>
          <CardHeader>
            <CardTitle>No problems found</CardTitle>
            <CardDescription>
              We checked for these and found none:
            </CardDescription>
          </CardHeader>
          <CardContent>
            <ul className="grid gap-1 text-sm sm:grid-cols-2">
              {report.passed.map((title) => (
                <li key={title} className="flex items-center gap-2">
                  <CheckCircle className="size-4 shrink-0 text-success" />
                  {title}
                </li>
              ))}
            </ul>
          </CardContent>
        </Card>
      ) : null}
    </>
  );
}
