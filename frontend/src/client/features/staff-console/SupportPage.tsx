import { useQuery } from "@tanstack/react-query";
import { Badge } from "@/client/components/ui/badge";
import { QueryView } from "./StaffParts";
import {
  dateTimeFormat,
  supportReportsQueryOptions,
  type SupportReport,
} from "./staffApi";

const kindLabels: Record<string, string> = {
  bug: "Bug",
  billing: "Billing",
  suggestion: "Suggestion",
};

/**
 * Every report customers send from /support, newest first, with the
 * screenshot, who sent it and whether the team email went out.
 */
export function SupportPage() {
  const reports = useQuery(supportReportsQueryOptions());
  return (
    <QueryView query={reports}>
      {({ reports: rows }) =>
        rows.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            No support reports yet.
          </p>
        ) : (
          <ul className="space-y-4">
            {rows.map((report) => (
              <ReportCard key={report.id} report={report} />
            ))}
          </ul>
        )
      }
    </QueryView>
  );
}

function ReportCard({ report }: { report: SupportReport }) {
  return (
    <li className="space-y-3 rounded-xl border border-border bg-card p-4">
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <Badge variant="secondary">
          {kindLabels[report.kind] ?? report.kind}
        </Badge>
        <a
          href={`mailto:${report.reporterEmail}`}
          className="font-medium hover:underline"
        >
          {report.reporterEmail || "Deleted user"}
        </a>
        <span className="text-muted-foreground">
          {report.organizationName || report.organizationId}
        </span>
        <span className="ml-auto text-muted-foreground">
          {dateTimeFormat.format(new Date(report.createdAt))}
        </span>
      </div>
      <p className="text-sm whitespace-pre-wrap break-words">
        {report.description}
      </p>
      {report.screenshotUrl ? (
        <a
          href={report.screenshotUrl}
          target="_blank"
          rel="noreferrer"
          className="block w-fit"
        >
          <img
            src={report.screenshotUrl}
            alt={`Screenshot sent with ${report.id}`}
            className="max-h-72 rounded-md border border-border"
            loading="lazy"
          />
        </a>
      ) : null}
      <p className="text-xs text-muted-foreground">
        Page {report.pagePath} · App {report.appVersion || "—"}
        {report.requestId ? ` · Request ${report.requestId}` : ""} · Ticket{" "}
        {report.id} ·{" "}
        {report.notifiedAt
          ? "Emailed to support"
          : report.emailAttempts > 0
            ? `Email not sent yet (${report.emailAttempts} tries)`
            : "Email pending"}
      </p>
    </li>
  );
}
