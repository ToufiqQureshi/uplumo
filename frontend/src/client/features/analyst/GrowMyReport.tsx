import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { ArrowRight, MessageCircle, Sparkles } from "lucide-react";
import { Bar, BarChart } from "recharts";
import {
  ChartGrid,
  ChartXAxis,
  ChartYAxis,
} from "@/client/components/ChartAxes";
import { Button } from "@/client/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/client/components/ui/card";
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from "@/client/components/ui/chart";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import { formatChange, formatCount, formatPeriod } from "./analystApi";
import {
  getReport,
  reportKey,
  writeReport,
  type Finding,
  type Report,
} from "./growmyAgentApi";
import { ageLabel, findingLines, missedAudit, shortDate } from "./growmyView";

const trendConfig = {
  clicks: { label: "Clicks", color: "var(--chart-1)" },
} satisfies ChartConfig;

/** "Nov 9" from "2026-11-09". */
function day(date: string) {
  return new Date(`${date}T00:00:00Z`).toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
    timeZone: "UTC",
  });
}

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
      <Button disabled={write.isPending} onClick={() => write.mutate()}>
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
  report,
  credits,
  latestAuditAt,
  onAsk,
  footer,
}: {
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
        <CardHeader>
          <CardDescription>
            GrowMy's report ·{" "}
            {formatPeriod(report.periodStart, report.periodEnd)}, against the 28
            days before
          </CardDescription>
          <CardTitle className="text-xl leading-snug">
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
          <p className="leading-relaxed">{report.summary}</p>
          {report.numbers.length > 0 ? (
            <dl className="grid grid-cols-2 gap-4 md:grid-cols-4">
              {report.numbers.map((n) => {
                const change = formatChange(n);
                return (
                  <div key={n.label} className="space-y-1">
                    <dt className="text-xs text-muted-foreground">{n.label}</dt>
                    <dd className="text-2xl font-semibold tabular-nums">
                      {formatCount(n.value)}
                      {change ? (
                        <span className="ml-2 text-sm font-normal text-muted-foreground">
                          {change}
                        </span>
                      ) : null}
                    </dd>
                  </div>
                );
              })}
            </dl>
          ) : null}
          {actions.length > 0 ? (
            <section className="space-y-3">
              <h2 className="text-sm font-semibold">Do this week</h2>
              <ol className="space-y-3">
                {actions.map((f, i) => (
                  <FindingCard
                    key={`${f.title}-${i}`}
                    finding={f}
                    onAsk={onAsk}
                  />
                ))}
              </ol>
            </section>
          ) : null}
          <FindingList title="What went well" items={wins} onAsk={onAsk} />
          <FindingList title="Keep an eye on" items={watch} onAsk={onAsk} />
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
      <Health report={report} />
    </>
  );
}

function FindingCard({
  finding,
  onAsk,
}: {
  finding: Finding;
  onAsk: (question: string) => void;
}) {
  const navigate = useNavigate();
  const lines = findingLines(finding);
  return (
    <li className="space-y-2 rounded-lg border p-4">
      <p className="font-medium">{finding.title}</p>
      {lines.detail ? (
        <p className="text-sm text-muted-foreground">{lines.detail}</p>
      ) : null}
      {lines.why ? (
        <p className="text-sm">
          <span className="font-medium">Why it matters: </span>
          {lines.why}
        </p>
      ) : null}
      {lines.next ? (
        <p className="text-sm">
          <span className="font-medium">Next step: </span>
          {lines.next}
        </p>
      ) : null}
      <div className="flex flex-wrap gap-2 pt-1">
        {finding.path ? (
          <Button
            size="sm"
            onClick={() => void navigate({ href: finding.path })}
          >
            Open <ArrowRight className="size-4" aria-hidden />
          </Button>
        ) : null}
        <Button
          size="sm"
          variant="outline"
          onClick={() => onAsk(`Tell me more about: ${finding.title}`)}
        >
          <MessageCircle className="size-4" aria-hidden /> Ask GrowMy
        </Button>
      </div>
    </li>
  );
}

function FindingList({
  title,
  items,
  onAsk,
}: {
  title: string;
  items: Finding[];
  onAsk: (question: string) => void;
}) {
  if (items.length === 0) return null;
  return (
    <section className="space-y-2">
      <h2 className="text-sm font-semibold">{title}</h2>
      <ul className="space-y-2">
        {items.map((f, i) => (
          <li key={`${f.title}-${i}`} className="text-sm">
            <span className="font-medium">{f.title}</span>
            {f.why ? (
              <span className="text-muted-foreground"> — {f.why}</span>
            ) : f.detail ? (
              <span className="text-muted-foreground"> — {f.detail}</span>
            ) : null}{" "}
            <button
              type="button"
              className="text-primary underline underline-offset-2"
              onClick={() => onAsk(`Tell me more about: ${f.title}`)}
            >
              Ask
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}

/**
 * The data behind the report: daily Google clicks and the site audit it
 * read. Titled by what it shows; one part takes the full width.
 */
export function Health({ report }: { report: Report }) {
  const audit = report.audit;
  const trend = report.trend.length >= 2;
  if (!trend && !audit) return null;
  const both = trend && audit;
  return (
    <Card>
      <CardHeader>
        <CardTitle>
          {both
            ? "Website health"
            : trend
              ? "Google clicks per day"
              : "Site audit"}
        </CardTitle>
        <CardDescription>
          From the data GrowMy read for this report.
        </CardDescription>
      </CardHeader>
      <CardContent className={both ? "grid gap-6 md:grid-cols-2" : ""}>
        {trend ? (
          <div className="space-y-2">
            {both ? (
              <h3 className="text-sm font-medium">Google clicks per day</h3>
            ) : null}
            <ChartContainer config={trendConfig} className="h-48 w-full">
              <BarChart
                data={report.trend}
                margin={{ top: 8, right: 8, left: 0, bottom: 0 }}
              >
                <ChartGrid />
                <ChartXAxis dataKey="date" tickFormatter={day} />
                <ChartYAxis allowDecimals={false} />
                <ChartTooltip
                  content={
                    <ChartTooltipContent
                      labelFormatter={(label: unknown) =>
                        typeof label === "string" ? day(label) : ""
                      }
                    />
                  }
                />
                <Bar
                  dataKey="clicks"
                  fill="var(--color-clicks)"
                  radius={[3, 3, 0, 0]}
                />
              </BarChart>
            </ChartContainer>
          </div>
        ) : null}
        {audit ? (
          <div className="space-y-2">
            <h3 className="text-sm font-medium">
              Site audit, {shortDate(audit.completedAt)}:{" "}
              {formatCount(audit.pages)} pages, {formatCount(audit.critical)}{" "}
              critical
            </h3>
            {audit.issues.length > 0 ? (
              <ChartContainer
                config={{ pages: { label: "Pages", color: "var(--chart-3)" } }}
                className="h-48 w-full"
              >
                <BarChart
                  data={audit.issues}
                  layout="vertical"
                  margin={{ top: 0, right: 8, left: 0, bottom: 0 }}
                >
                  <ChartXAxis type="number" allowDecimals={false} />
                  <ChartYAxis
                    type="category"
                    dataKey="title"
                    width={140}
                    tickFormatter={(v: string) =>
                      v.length > 22 ? `${v.slice(0, 21)}…` : v
                    }
                  />
                  <ChartTooltip content={<ChartTooltipContent />} />
                  <Bar dataKey="pages" fill="var(--color-pages)" radius={4} />
                </BarChart>
              </ChartContainer>
            ) : (
              <p className="text-sm text-muted-foreground">No issues found.</p>
            )}
          </div>
        ) : null}
      </CardContent>
    </Card>
  );
}
