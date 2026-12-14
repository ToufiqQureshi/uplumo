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

/** Affected pages not already listed with their details. */
export function otherAffectedUrls(issue: {
  affectedUrls: string[];
  evidence: Array<{ pageUrl: string }>;
}): string[] {
  const shown = new Set(issue.evidence.map((item) => item.pageUrl));
  return issue.affectedUrls.filter((url) => !shown.has(url));
}

/** "2.4 s", "0.12" or "-" for one Lighthouse metric. */
export function formatMetric(
  value: number | null,
  unit: "ms" | "score",
): string {
  if (value === null) return "-";
  if (unit === "score") return value.toFixed(2);
  return value >= 1000
    ? `${(value / 1000).toFixed(1)} s`
    : `${Math.round(value)} ms`;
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
    ["Findings", summary.total],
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
          {audit.pagesCrawled} {audit.pagesCrawled === 1 ? "URL" : "URLs"}{" "}
          crawled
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
              No findings for this role were included in this report. This does
              not cover every URL or possible check.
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
              <OtherAffectedPages issue={issue} />
            </CardContent>
          </Card>
        ))
      )}

      <PageSpeedCard rows={report.pageSpeed} />

      {report.passed.length > 0 ? (
        <Card>
          <CardHeader>
            <CardTitle>Checks with no findings</CardTitle>
            <CardDescription>
              These checks reported no findings in the saved crawl.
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

function OtherAffectedPages({
  issue,
}: {
  issue: RoleReport["issues"][number];
}) {
  const others = otherAffectedUrls(issue);
  const listed = issue.affectedUrls.length;
  const more = issue.affectedUrlCount - listed;
  if (others.length === 0 && more <= 0) return null;
  return (
    <div>
      <h3 className="font-medium">
        {others.length === listed ? "Affected pages" : "Other affected pages"}
      </h3>
      <ul className="space-y-1 break-all font-mono text-xs text-muted-foreground">
        {others.map((url) => (
          <li key={url}>{url}</li>
        ))}
      </ul>
      {more > 0 ? (
        <p className="mt-1 text-xs text-muted-foreground">and {more} more</p>
      ) : null}
    </div>
  );
}

function PageSpeedCard({ rows }: { rows: RoleReport["pageSpeed"] }) {
  if (rows.length === 0) return null;
  return (
    <Card>
      <CardHeader>
        <CardTitle>Page speed</CardTitle>
        <CardDescription>
          Lighthouse results for the pages we tested, slowest first. LCP over
          2.5 s, CLS over 0.1 and INP over 200 ms need work.
        </CardDescription>
      </CardHeader>
      <CardContent className="overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead className="text-xs text-muted-foreground">
            <tr>
              <th className="py-1 pr-3 font-medium">Page</th>
              <th className="py-1 pr-3 font-medium">Device</th>
              <th className="py-1 pr-3 font-medium">Performance</th>
              <th className="py-1 pr-3 font-medium">LCP</th>
              <th className="py-1 pr-3 font-medium">CLS</th>
              <th className="py-1 font-medium">INP</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr key={`${row.url} ${row.strategy}`} className="border-t">
                <td className="py-1 pr-3 break-all font-mono text-xs">
                  {row.url}
                </td>
                <td className="py-1 pr-3 capitalize">{row.strategy}</td>
                <td className="py-1 pr-3">{row.performanceScore ?? "-"}</td>
                <td className="py-1 pr-3">{formatMetric(row.lcpMs, "ms")}</td>
                <td className="py-1 pr-3">{formatMetric(row.cls, "score")}</td>
                <td className="py-1">{formatMetric(row.inpMs, "ms")}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </CardContent>
    </Card>
  );
}
