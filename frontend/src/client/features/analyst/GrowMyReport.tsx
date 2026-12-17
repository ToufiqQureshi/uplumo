import { useRef } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Eye, Sparkles, TrendingUp } from "lucide-react";
import { StatTile } from "@/client/components/StatTile";
import { Button } from "@/client/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/client/components/ui/card";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import { formatCount, formatPeriod } from "./analystApi";
import {
  getReport,
  reportKey,
  writeReport,
  type Report,
} from "./growmyAgentApi";
import { ageLabel, missedAudit, shortDate } from "./growmyView";
import { FindingCard, FindingList } from "./GrowMyFindings";
import { Health } from "./GrowMyHealth";

/**
 * GrowMy's report: what happened, why it matters and what to do, written
 * once a week. Reading it is free; writing one spends GrowMy credits once.
 */
export function GrowMyReport({
  projectId,
  onAsk,
}: {
  projectId: string;
  onAsk: (question: string) => void;
}) {
  const client = useQueryClient();
  const state = useQuery({
    queryKey: reportKey(projectId),
    queryFn: () => getReport(projectId),
    retry: false,
    // Only while GrowMy writes: a free read of one row.
    refetchInterval: (q) =>
      q.state.data?.current?.status === "running" ? 5000 : false,
  });
  const sending = useRef(false);
  const write = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: () => writeReport(projectId),
    onSuccess: (next) => {
      client.setQueryData(reportKey(projectId), next);
      return client.invalidateQueries({
        queryKey: ["analyst", projectId, "tasks"],
      });
    },
  });

  if (state.isError) {
    return (
      <p role="alert" className="text-sm text-destructive">
        {getStandardErrorMessage(state.error)}
      </p>
    );
  }
  const data = state.data;
  if (!data) return null;
  const report = data.latest?.report ?? null;
  const writeButton = data.canWrite ? (
    <div className="flex flex-wrap items-center gap-3">
      <Button
        disabled={write.isPending}
        onClick={() => {
          // A double click fires twice before the button disables; the
          // server pays once anyway, this skips the second request.
          if (sending.current) return;
          sending.current = true;
          write.mutate(undefined, {
            onSettled: () => {
              sending.current = false;
            },
          });
        }}
      >
        <Sparkles className="size-4" aria-hidden />
        {write.isPending
          ? "GrowMy is reading your data…"
          : "Write this week's report"}
      </Button>
      <span className="text-xs text-muted-foreground">
        One answer from GrowMy, usually 10–20 GrowMy credits, charged at what it
        really costs. Once a week.
      </span>
    </div>
  ) : null;

  return (
    <div className="space-y-6">
      {data.current?.status === "running" ? (
        <p role="status" className="text-sm text-muted-foreground">
          GrowMy is writing this week's report…
        </p>
      ) : null}
      {data.current?.status === "failed" ? (
        <p role="alert" className="text-sm text-destructive">
          {data.current.error}
        </p>
      ) : null}
      {write.isError ? (
        <p role="alert" className="text-sm text-destructive">
          {getStandardErrorMessage(write.error)}
        </p>
      ) : null}
      {report ? (
        <ReportView
          projectId={projectId}
          report={report}
          credits={data.latest?.credits ?? 0}
          latestAuditAt={data.latestAuditAt ?? null}
          onAsk={onAsk}
          footer={writeButton}
        />
      ) : (
        <Card>
          <CardHeader>
            <CardTitle>GrowMy has not written a report yet</CardTitle>
            <CardDescription>
              {data.available
                ? "Every week GrowMy reads your Search Console, Analytics, rankings, opportunities and site audit, then tells you what changed, why it matters and what to do first."
                : "GrowMy's reports are not set up on this server yet."}
            </CardDescription>
          </CardHeader>
          {writeButton ? <CardContent>{writeButton}</CardContent> : null}
        </Card>
      )}
    </div>
  );
}

function ReportView({
  projectId,
  report,
  credits,
  latestAuditAt,
  onAsk,
  footer,
}: {
  projectId: string;
  report: Report;
  credits: number;
  latestAuditAt: string | null;
  onAsk: (question: string) => void;
  footer: React.ReactNode;
}) {
  const actions = report.findings.filter((f) => f.group === "action");
  const wins = report.findings.filter((f) => f.group === "win");
  const watch = report.findings.filter((f) => f.group === "watch");
  const missed = missedAudit(report, latestAuditAt);
  return (
    <>
      <Card>
        <CardHeader className="space-y-2">
          <p className="label-mono text-muted-foreground">
            GrowMy&rsquo;s report ·{" "}
            {formatPeriod(report.periodStart, report.periodEnd)} vs the 28 days
            before
          </p>
          <CardTitle className="font-serif text-2xl leading-snug font-normal md:text-3xl">
            {report.headline}
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-6">
          {missed ? (
            <p
              role="status"
              className="rounded-md border border-dashed px-3 py-2 text-sm text-muted-foreground"
            >
              This report is from {shortDate(report.generatedAt)}. Your site
              audit from {shortDate(missed)} is not in it.
            </p>
          ) : null}
          {/* Without GrowMy's words the summary is the headline: show it once. */}
          {report.summary && report.summary !== report.headline ? (
            <p className="leading-relaxed">{report.summary}</p>
          ) : null}
          {report.numbers.length > 0 ? (
            <div className="grid grid-cols-2 gap-6 border-y py-5 md:grid-cols-4">
              {report.numbers.map((n) => (
                <StatTile
                  key={n.label}
                  label={n.label}
                  value={formatCount(n.value)}
                  delta={{ current: n.value, previous: n.previous }}
                  hint={n.source}
                />
              ))}
            </div>
          ) : null}
          {actions.length > 0 ? (
            <section className="space-y-3">
              <h2 className="text-sm font-semibold">Do this week</h2>
              <ol className="space-y-3">
                {actions.map((f, i) => (
                  <FindingCard
                    key={`${f.title}-${i}`}
                    n={i + 1}
                    finding={f}
                    onAsk={onAsk}
                  />
                ))}
              </ol>
            </section>
          ) : null}
          {wins.length > 0 || watch.length > 0 ? (
            <div className="grid gap-6 md:grid-cols-2">
              <FindingList
                title="What went well"
                icon={
                  <TrendingUp className="size-4 text-success" aria-hidden />
                }
                items={wins}
                onAsk={onAsk}
              />
              <FindingList
                title="Keep an eye on"
                icon={
                  <Eye className="size-4 text-muted-foreground" aria-hidden />
                }
                items={watch}
                onAsk={onAsk}
              />
            </div>
          ) : null}
          <div className="space-y-3 border-t pt-4">
            <p className="text-xs text-muted-foreground">
              Written {shortDate(report.generatedAt)} (
              {ageLabel(report.generatedAt)})
              {credits > 0
                ? ` · ${credits.toLocaleString("en-US")} GrowMy credits`
                : " · no credits"}
            </p>
            {footer}
          </div>
        </CardContent>
      </Card>
      <Health projectId={projectId} report={report} />
    </>
  );
}
