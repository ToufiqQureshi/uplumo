import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import { Textarea } from "@/client/components/ui/textarea";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import { QueryView } from "./StaffParts";
import {
  dateTimeFormat,
  sendSupportReply,
  setSupportStatus,
  supportReportsQueryOptions,
  type SupportReply,
  type SupportReport,
} from "./staffApi";

const kindLabels: Record<string, string> = {
  bug: "Bug",
  billing: "Billing",
  suggestion: "Suggestion",
};

const filters = ["open", "closed", "all"] as const;
type Filter = (typeof filters)[number];
const filterLabels: Record<Filter, string> = {
  open: "Open",
  closed: "Closed",
  all: "All",
};

/**
 * The support desk: every report customers send from /support, newest
 * first. Staff reply here; the reply is emailed to the customer from
 * support@uplumo.com, signed with the staff member's name and Team Uplumo.
 */
export function SupportPage() {
  const reports = useQuery(supportReportsQueryOptions());
  const [filter, setFilter] = useState<Filter>("open");
  return (
    <QueryView query={reports}>
      {({ reports: rows }) => {
        if (rows.length === 0) {
          return (
            <p className="text-sm text-muted-foreground">
              No support reports yet.
            </p>
          );
        }
        const count = (f: Filter) =>
          f === "all" ? rows.length : rows.filter((r) => r.status === f).length;
        const shown =
          filter === "all" ? rows : rows.filter((r) => r.status === filter);
        return (
          <div className="space-y-4">
            <div className="flex flex-wrap gap-2" role="group">
              {filters.map((f) => (
                <Button
                  key={f}
                  size="sm"
                  variant={f === filter ? "default" : "outline"}
                  aria-pressed={f === filter}
                  onClick={() => setFilter(f)}
                >
                  {filterLabels[f]} ({count(f)})
                </Button>
              ))}
            </div>
            {shown.length === 0 ? (
              <p className="text-sm text-muted-foreground">
                No {filterLabels[filter].toLowerCase()} reports.
              </p>
            ) : (
              <ul className="space-y-4">
                {shown.map((report) => (
                  <ReportCard key={report.id} report={report} />
                ))}
              </ul>
            )}
          </div>
        );
      }}
    </QueryView>
  );
}

function ReportCard({ report }: { report: SupportReport }) {
  const closed = report.status === "closed";
  const waiting = !closed && report.replies.length === 0;
  return (
    <li className="space-y-3 rounded-xl border border-border bg-card p-4">
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <Badge variant="secondary">
          {kindLabels[report.kind] ?? report.kind}
        </Badge>
        {closed ? <Badge variant="outline">Closed</Badge> : null}
        {waiting ? <Badge>Waiting for reply</Badge> : null}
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
      {report.replies.length > 0 ? (
        <ol className="space-y-2 border-l-2 border-border pl-3">
          {report.replies.map((reply) => (
            <ReplyItem key={reply.id} reply={reply} />
          ))}
        </ol>
      ) : null}
      <Desk report={report} />
    </li>
  );
}

function ReplyItem({ reply }: { reply: SupportReply }) {
  return (
    <li className="space-y-1 text-sm">
      <p className="text-xs text-muted-foreground">
        {reply.staffName} ({reply.staffEmail}) ·{" "}
        {dateTimeFormat.format(new Date(reply.createdAt))} ·{" "}
        {reply.sentAt
          ? "Emailed to customer"
          : reply.attempts > 0
            ? `Not sent yet (${reply.attempts} tries)`
            : "Sending…"}
      </p>
      <p className="whitespace-pre-wrap break-words">{reply.body}</p>
    </li>
  );
}

/** The reply box and the close / reopen button for one report. */
function Desk({ report }: { report: SupportReport }) {
  const queryClient = useQueryClient();
  const [body, setBody] = useState("");
  // One key per draft: a retry of the same text reuses it, so the server
  // saves (and emails) the reply once.
  const [key, setKey] = useState(() => crypto.randomUUID());
  // A second click lands before React re-renders the disabled button.
  const sending = useRef(false);
  const refresh = () =>
    queryClient.invalidateQueries({
      queryKey: supportReportsQueryOptions().queryKey,
    });
  const reply = useMutation({
    mutationFn: () =>
      sendSupportReply(report.id, { body, idempotencyKey: key }),
    retry: false,
    onSettled: () => {
      sending.current = false;
    },
    onSuccess: () => {
      setBody("");
      setKey(crypto.randomUUID());
      return refresh();
    },
  });
  const status = useMutation({
    mutationFn: (next: "open" | "closed") => setSupportStatus(report.id, next),
    retry: false,
    onSuccess: refresh,
  });
  const closed = report.status === "closed";
  const error = reply.error ?? status.error;
  return (
    <div className="space-y-2">
      {closed ? null : (
        <form
          className="space-y-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (!body.trim() || sending.current) return;
            sending.current = true;
            reply.mutate();
          }}
        >
          <Textarea
            aria-label={`Reply to ${report.reporterEmail || report.id}`}
            placeholder="Write a reply. It is emailed from support@uplumo.com and signed with your name and Team Uplumo."
            value={body}
            maxLength={10000}
            disabled={reply.isPending}
            onChange={(e) => {
              setBody(e.target.value);
              // New text is a new reply, so it needs a new key.
              if (reply.isError) {
                reply.reset();
                setKey(crypto.randomUUID());
              }
            }}
          />
          <Button
            type="submit"
            size="sm"
            disabled={reply.isPending || !body.trim() || !report.reporterEmail}
          >
            {reply.isPending ? "Sending…" : "Send reply"}
          </Button>
        </form>
      )}
      <div className="flex flex-wrap items-center gap-3">
        <Button
          size="sm"
          variant="outline"
          disabled={status.isPending}
          onClick={() => status.mutate(closed ? "open" : "closed")}
        >
          {closed ? "Reopen" : "Close"}
        </Button>
        {error ? (
          <p className="text-sm text-destructive" role="alert">
            {getStandardErrorMessage(error)}
          </p>
        ) : null}
      </div>
    </div>
  );
}
