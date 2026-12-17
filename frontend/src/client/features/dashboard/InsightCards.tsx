import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { CardShell } from "@/client/components/CardShell";
import { StatTile } from "@/client/components/StatTile";
import { Button } from "@/client/components/ui/button";
import {
  EmptyCardBody,
  formatDay,
  moreDetailsClass,
  StatGridSkeleton,
} from "@/client/features/dashboard/cardParts";
import {
  analyticsSummaryQueryOptions,
  rangeForDays,
} from "@/client/features/analytics/analyticsApi";
import {
  aiShareOfVisits,
  aiSourceRows,
  formatShare,
} from "@/client/features/analytics/presentation";
import {
  trackingApi,
  trackingKey,
} from "@/client/features/ai-search/trackingApi";
import { whyNotCited } from "@/client/features/ai-search/whyNotCited";
import {
  aiNextStep,
  answersLabel,
  gapFix,
  checkPending,
  citedInstead,
  latestChecks,
  noCheckYet,
  shareChange,
  shareHint,
} from "@/client/features/dashboard/aiVisibilityInsight";
import { aiLeadVisitors } from "@/client/features/dashboard/aiTrafficStats";

// Every card here reads data Uplumo already stored. None of these requests
// buys provider work, so opening the dashboard stays free.

const count = new Intl.NumberFormat("en-US");

function LoadError({ what }: { what: string }) {
  return (
    <p className="text-sm text-muted-foreground">
      Couldn&rsquo;t load {what}. Try again shortly.
    </p>
  );
}

/** AI traffic and leads from Uplumo Analytics, last 30 days. */
export function AnalyticsSummaryCard({ projectId }: { projectId: string }) {
  const range = rangeForDays(30, new Date());
  const query = useQuery(analyticsSummaryQueryOptions(projectId, range));
  const summary = query.data;
  const action = (
    <Link
      to="/p/$projectId/analytics"
      params={{ projectId }}
      search={{ days: 30 }}
      className={moreDetailsClass}
    >
      More details
    </Link>
  );

  if (query.isError && !summary) {
    return (
      <CardShell title="AI traffic and leads" action={action}>
        <LoadError what="your visitors" />
      </CardShell>
    );
  }
  if (!summary) {
    return (
      <CardShell title="AI traffic and leads" action={action}>
        <StatGridSkeleton />
      </CardShell>
    );
  }
  if (summary.pageviews === 0) {
    return (
      <CardShell title="AI traffic and leads">
        <EmptyCardBody
          message="No visits recorded yet. Add the Uplumo tracking code to your site to see who visits and which AI assistants send them."
          cta={
            <Button
              size="lg"
              nativeButton={false}
              render={
                <Link
                  to="/p/$projectId/analytics"
                  params={{ projectId }}
                  search={{ days: 30 }}
                />
              }
            >
              Get the tracking code
            </Button>
          }
        />
      </CardShell>
    );
  }

  const aiRows = aiSourceRows(summary.aiSources);
  const aiVisitors = aiRows.reduce((total, row) => total + row.count, 0);
  const topAi = aiRows.find((row) => row.count > 0);
  const aiLeads = aiLeadVisitors(summary.sourceLeads);
  return (
    <CardShell
      title="AI traffic and leads"
      stamp="Uplumo Analytics · last 30 days"
      action={action}
    >
      <div className="grid grid-cols-2 gap-3">
        <StatTile label="Visits from AI" value={count.format(aiVisitors)} />
        <StatTile
          label="AI share"
          value={formatShare(aiShareOfVisits(summary.acquisitionChannels))}
        />
        <StatTile
          label="Leads"
          value={
            summary.leads.configured
              ? count.format(summary.leads.visitors)
              : "—"
          }
        />
        <StatTile
          label="Leads from AI"
          value={summary.leads.configured ? count.format(aiLeads) : "—"}
        />
      </div>
      <p className="mt-4 text-sm text-muted-foreground">
        {topAi
          ? `${topAi.label} sends you the most AI visitors.`
          : "No AI assistant has sent a visitor yet. The AI visibility card shows where you are mentioned."}
      </p>
      {!summary.leads.configured && (
        <p className="mt-1 text-sm text-muted-foreground">
          <Link
            to="/p/$projectId/analytics"
            params={{ projectId }}
            search={{ days: 30 }}
            className="underline"
          >
            Choose what counts as a lead
          </Link>
        </p>
      )}
    </CardShell>
  );
}

/** The latest saved AI visibility check: how often AI names and cites you. */
export function AiVisibilityCard({ projectId }: { projectId: string }) {
  const query = useQuery({
    queryKey: trackingKey(projectId),
    queryFn: () => trackingApi.state(projectId),
    staleTime: 30_000,
    // Reading saved checks is free; poll only while one is on its way.
    refetchInterval: (q) =>
      checkPending(q.state.data?.runs ?? []) ? 15_000 : false,
  });
  const state = query.data;
  const [latest, previous] = latestChecks(state?.runs ?? []);
  // Reading a saved check's answers is free; the same query backs the
  // tracker page, so opening it afterwards uses the cache.
  const answers = useQuery({
    queryKey: [...trackingKey(projectId), "answers", latest?.id],
    queryFn: () => trackingApi.answers(projectId, latest!.id),
    enabled: Boolean(latest),
    staleTime: 30_000,
  });
  const action = (
    <Link
      to="/p/$projectId/ai-visibility"
      params={{ projectId }}
      className={moreDetailsClass}
    >
      More details
    </Link>
  );

  if (query.isError && !state) {
    return (
      <CardShell title="AI visibility" action={action}>
        <LoadError what="AI visibility" />
      </CardShell>
    );
  }
  if (!state) {
    return (
      <CardShell title="AI visibility" action={action}>
        <StatGridSkeleton />
      </CardShell>
    );
  }
  if (!latest) {
    const why = noCheckYet(state.configuration, state.runs);
    const empty = {
      setup: {
        message:
          "Save the questions your customers ask ChatGPT and Gemini, and see whether AI recommends you or a competitor.",
        cta: "Set up AI tracking",
      },
      saved: {
        message:
          "Your questions are saved. Run the first check to see whether AI recommends you or a competitor.",
        cta: "Run the first check",
      },
      running: {
        message:
          "Your check is running. The results show here when AI has answered, usually within a few minutes.",
        cta: null,
      },
      failed: {
        message:
          "The last check got no answers from AI, so there is nothing to show yet. You are not charged for answers AI never returned.",
        cta: "Open setup",
      },
    }[why];
    return (
      <CardShell title="AI visibility">
        <EmptyCardBody
          message={empty.message}
          cta={
            empty.cta ? (
              <Button
                size="lg"
                nativeButton={false}
                render={
                  <Link
                    to="/p/$projectId/ai-visibility/setup"
                    params={{ projectId }}
                  />
                }
              >
                {empty.cta}
              </Button>
            ) : undefined
          }
        />
      </CardShell>
    );
  }

  const mentionRate = latest.mentioned / latest.answered;
  const citationRate = latest.cited / latest.answered;
  const next = aiNextStep(mentionRate, citationRate);
  const instead = citedInstead(answers.data ?? []);
  const topGap = whyNotCited(answers.data ?? [], latest.configuration.domain)
    .gaps[0];
  return (
    <CardShell
      title="AI visibility"
      stamp={`Last check ${formatDay(latest.finishedAt ?? latest.createdAt)} · ${answersLabel(latest.answered)}${
        state.nextCheckAt ? ` · next ${formatDay(state.nextCheckAt)}` : ""
      }`}
      action={action}
    >
      <div className="grid grid-cols-2 gap-3">
        <StatTile
          label="Mentioned"
          value={formatShare(mentionRate)}
          hint={shareHint(
            latest.mentioned,
            latest.answered,
            shareChange(
              mentionRate,
              previous && previous.mentioned / previous.answered,
            ),
          )}
        />
        <StatTile
          label="Cited"
          value={formatShare(citationRate)}
          hint={shareHint(
            latest.cited,
            latest.answered,
            shareChange(
              citationRate,
              previous && previous.cited / previous.answered,
            ),
          )}
        />
      </div>
      {instead.length > 0 ? (
        <div className="mt-4">
          <p className="label-mono text-muted-foreground">
            AI cites instead of you
          </p>
          <ul className="mt-1 space-y-0.5 text-sm">
            {instead.map((row) => (
              <li key={row.domain} className="flex justify-between gap-2">
                <span className="truncate">{row.domain}</span>
                <span className="shrink-0 tabular-nums text-muted-foreground">
                  {row.answersCiting} of {answersLabel(latest.answered)}
                </span>
              </li>
            ))}
          </ul>
        </div>
      ) : null}
      {topGap ? (
        <>
          <p className="mt-4 text-sm">
            <span className="font-medium">Main reason:</span> {topGap.title}
          </p>
          <p className="mt-1 text-sm text-muted-foreground">{topGap.detail}</p>
          <Button
            className="mt-3"
            size="sm"
            variant="outline"
            nativeButton={false}
            render={
              // The reason's own fix: write the page AI should cite, or
              // track the businesses it names instead. Opening either is free.
              gapFix(topGap.action).screen === "content-editor" ? (
                <Link
                  to="/p/$projectId/content-editor"
                  params={{ projectId }}
                  search={{ keyword: gapFix(topGap.action).keyword }}
                />
              ) : (
                <Link
                  to="/p/$projectId/ai-visibility/setup"
                  params={{ projectId }}
                />
              )
            }
          >
            {topGap.action.label}
          </Button>
        </>
      ) : (
        <>
          <p className="mt-4 text-sm text-muted-foreground">{next.text}</p>
          <Button
            className="mt-3"
            size="sm"
            variant="outline"
            nativeButton={false}
            render={
              next.to === "content-editor" ? (
                <Link
                  to="/p/$projectId/content-editor"
                  params={{ projectId }}
                />
              ) : (
                <Link
                  to="/p/$projectId/ai-visibility/setup"
                  params={{ projectId }}
                />
              )
            }
          >
            {next.label}
          </Button>
        </>
      )}
    </CardShell>
  );
}

export { RankTrackingCard } from "@/client/features/dashboard/RankTrackingInsightCard";
