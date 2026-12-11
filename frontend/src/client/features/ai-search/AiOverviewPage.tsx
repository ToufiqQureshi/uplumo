import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { sortBy } from "remeda";
import { VisibilityAlerts } from "./VisibilityAlerts";
import { Button } from "@/client/components/ui/button";
import { useLatestAnswers } from "@/client/features/insights/useLatestAnswers";
import { trackingApi, trackingKey } from "./trackingApi";
import {
  checkDay,
  checkFreshness,
  citedSources,
  engineBreakdown,
  ownCitedPaths,
  pagePath,
  shareOfVoice,
  visibilityVerdict,
} from "./aiVisibilityMetrics";
import { EngineName } from "./EngineName";
import { QuestionCard } from "./components/QuestionCard";
import { engineLabel } from "./platformLabels";
import { questionInsights } from "./questionInsights";
import {
  analyticsSummaryQueryOptions,
  rangeForDays,
} from "@/client/features/analytics/analyticsApi";
import { AiVisitorsCard } from "@/client/features/analytics/AnalyticsOverview";

const pct = (n: number, d: number) => (d ? Math.round((100 * n) / d) : 0);

/**
 * The first thing a customer sees: one sentence on how AI treats the brand,
 * then what to fix, with the saved answer behind each item. Reads saved
 * answers only; nothing here buys anything on load.
 */
export function AiOverviewPage({ projectId }: { projectId: string }) {
  const ai = useLatestAnswers(projectId);
  const state = useQuery({
    queryKey: trackingKey(projectId),
    queryFn: () => trackingApi.state(projectId),
    staleTime: 60_000,
  });
  // Visits AI assistants sent, from Uplumo's own analytics: a free read.
  const traffic = useQuery(
    analyticsSummaryQueryOptions(projectId, rangeForDays(30, new Date())),
  );

  if (ai.isPending) {
    return (
      <p role="status" className="text-sm text-muted-foreground">
        Reading saved answers…
      </p>
    );
  }
  if (ai.isError) {
    return (
      <p role="alert" className="text-sm text-destructive">
        Could not load AI visibility. Refresh the page to try again.
      </p>
    );
  }
  if (!ai.run || !ai.configuration) {
    return <FirstRun projectId={projectId} configured={!!ai.configuration} />;
  }

  const verdict = visibilityVerdict(ai.answers);
  const shares = shareOfVoice(ai.answers);
  const engines = engineBreakdown(ai.answers);
  const sources = citedSources(ai.answers, ai.configuration.domain).slice(0, 6);
  const cited = ownCitedPaths(ai.answers, ai.configuration.domain);
  const answered = engines.reduce((s, e) => s + e.answered, 0);
  const latest = ai.run;
  const freshness = checkFreshness(
    latest.createdAt,
    ai.schedule ?? ai.configuration,
    new Date(),
  );
  const previous = state.data?.runs.find(
    (r) =>
      r.id !== latest.id &&
      r.scopeKey === latest.scopeKey &&
      (r.status === "completed" || r.status === "partial") &&
      r.createdAt < latest.createdAt &&
      r.answered > 0,
  );
  const change = previous
    ? pct(latest.mentioned, latest.answered) -
      pct(previous.mentioned, previous.answered)
    : null;
  // Questions AI leaves the customer out of come first.
  const questions = sortBy(
    questionInsights(ai.answers, ai.configuration),
    (q) => Number(q.won),
  );
  const won = questions.filter((q) => q.won).length;
  const mentioned = engines.reduce((s, e) => s + e.mentioned, 0);
  const engineNames = engines.map((e) => engineLabel(e.engine));
  const engineText =
    engineNames.length > 1
      ? `${engineNames.slice(0, -1).join(", ")} and ${engineNames.at(-1)}`
      : (engineNames[0] ?? "AI");

  return (
    <div className="flex flex-col gap-5">
      <section
        aria-label="Verdict"
        className="flex flex-col gap-5 rounded-xl border bg-card p-5 sm:p-6"
      >
        <div className="flex flex-col gap-2">
          <p className="text-sm text-muted-foreground">
            Latest check · {checkDay(latest.createdAt)}
            {change === null || change === 0
              ? ""
              : ` · ${change > 0 ? "▲" : "▼"} ${Math.abs(change)} points vs previous check`}
          </p>
          <h2 className="text-2xl font-semibold leading-tight tracking-tight">
            When your customers ask AI, it recommends you for {won} of{" "}
            {questions.length} question{questions.length === 1 ? "" : "s"}.
          </h2>
          <p className="max-w-3xl text-sm leading-relaxed text-muted-foreground">
            We asked {engineText} the questions your customers ask and saved
            every answer. {verdict?.headline ?? ""}
            {verdict?.weakest
              ? ` The weakest engine is ${verdict.weakest.label}: named in ${verdict.weakest.mentioned} of ${verdict.weakest.answered} answers.`
              : ""}{" "}
            Open a question below to see what AI said, which pages it used, and
            what to change.
          </p>
        </div>
        <dl className="grid gap-3 sm:grid-cols-3">
          <Tile label="answers read" value={answered} />
          <Tile
            label="recommend someone else"
            value={answered - mentioned}
            tone="bad"
          />
          <Tile label="name you" value={mentioned} tone="good" />
        </dl>
      </section>

      {freshness.stale ? (
        <p
          role="status"
          className="flex flex-wrap items-center gap-x-3 gap-y-2 rounded-lg border border-warning/50 bg-warning/10 p-3 text-sm"
        >
          <span>
            These answers are {freshness.days} days old.{" "}
            {(ai.schedule ?? ai.configuration).enabled
              ? `A ${(ai.schedule ?? ai.configuration).interval} check should have run since then, so AI may say something different today.`
              : "Automatic checks are off, so AI may say something different today."}
          </span>
          <Link
            to="/p/$projectId/ai-visibility/setup"
            params={{ projectId }}
            hash="tracker-setup"
            className="font-medium underline"
          >
            Review checks in Setup
          </Link>
        </p>
      ) : null}

      {previous ? (
        <VisibilityAlerts
          projectId={projectId}
          previousRunId={previous.id}
          previousDate={previous.createdAt}
          latest={ai.answers}
        />
      ) : null}

      <section
        aria-labelledby="questions-title"
        className="flex flex-col gap-3"
      >
        <div className="flex flex-wrap items-end justify-between gap-2">
          <h2 id="questions-title" className="text-lg font-semibold">
            {`Your ${questions.length} question${questions.length === 1 ? "" : "s"}`}
          </h2>
          <Link
            to="/p/$projectId/ai-visibility/prompts"
            params={{ projectId }}
            className="text-sm font-medium underline underline-offset-4"
          >
            See all answers side by side
          </Link>
        </div>
        <ol className="flex flex-col gap-3">
          {questions.map((q, i) => (
            <li key={q.prompt}>
              <QuestionCard
                projectId={projectId}
                insight={q}
                defaultOpen={i === 0}
              />
            </li>
          ))}
        </ol>
      </section>

      {traffic.data ? (
        <AiVisitorsCard
          summary={traffic.data}
          period="in the last 30 days"
          citedAnswers={(path) => cited.get(pagePath(path)) ?? 0}
        />
      ) : null}

      <div className="grid gap-4 lg:grid-cols-2">
        {shares.length > 1 ? (
          <Panel
            title="Share of voice"
            hint="How often AI names each tracked brand in the same answers."
          >
            <ul className="flex flex-col gap-3">
              {shares.map((s) => (
                <Bar
                  key={s.domain}
                  label={s.own ? `${s.name} (you)` : s.name}
                  value={`${s.share}%`}
                  width={s.share}
                  strong={s.own}
                  tone={s.own ? "primary" : "muted"}
                />
              ))}
            </ul>
          </Panel>
        ) : null}
        <Panel
          title="By AI engine"
          hint="Share of each engine's answers that name you."
        >
          <ul className="flex flex-col gap-3">
            {engines.map((e) => (
              <Bar
                key={e.engine}
                label={<EngineName engine={e.engine} />}
                value={`${e.mentioned}/${e.answered}`}
                width={pct(e.mentioned, e.answered)}
                tone="accent"
              />
            ))}
          </ul>
        </Panel>
        {sources.length ? (
          <Panel
            title="Sites AI cites most"
            hint="Being listed or linked on these makes AI more likely to name you."
          >
            <ol className="flex flex-col divide-y text-sm">
              {sources.map((s) => (
                <li
                  key={s.domain}
                  className="flex items-center justify-between gap-3 py-2"
                >
                  <span className="min-w-0 truncate font-medium">
                    {s.domain}
                    {s.own ? (
                      <span className="ml-2 text-xs text-success">
                        your site
                      </span>
                    ) : null}
                  </span>
                  <span className="shrink-0 tabular-nums text-muted-foreground">
                    {s.answers} answer{s.answers === 1 ? "" : "s"}
                  </span>
                </li>
              ))}
            </ol>
          </Panel>
        ) : null}
      </div>
    </div>
  );
}

function FirstRun({
  projectId,
  configured,
}: {
  projectId: string;
  configured: boolean;
}) {
  return (
    <section className="flex flex-col items-start gap-3 rounded-xl border bg-card p-6">
      <h2 className="text-lg font-semibold">
        {configured
          ? "Run your first check to see what AI says about you"
          : "Pick the questions your customers ask AI"}
      </h2>
      <p className="max-w-2xl text-sm text-muted-foreground">
        Uplumo asks ChatGPT, Gemini, Google AI Overview and others those
        questions, saves every answer, and shows who gets recommended. You see
        the cost before anything runs.
      </p>
      <div className="flex flex-wrap gap-2">
        <Button
          nativeButton={false}
          render={
            <Link
              to="/p/$projectId/ai-visibility/setup"
              params={{ projectId }}
            />
          }
        >
          {configured ? "Review and run" : "Set up tracking"}
        </Button>
        <Button
          variant="outline"
          nativeButton={false}
          render={
            <Link
              to="/p/$projectId/ai-visibility/test"
              params={{ projectId }}
            />
          }
        >
          Test one question first
        </Button>
      </div>
    </section>
  );
}

const TILE_TONE = {
  plain: "",
  bad: "text-destructive",
  good: "text-success",
} as const;

function Tile({
  label,
  value,
  tone = "plain",
}: {
  label: string;
  value: number;
  tone?: keyof typeof TILE_TONE;
}) {
  return (
    <div className="flex flex-col-reverse gap-1 rounded-lg bg-muted/60 px-4 py-3">
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className={`text-3xl font-semibold tabular-nums ${TILE_TONE[tone]}`}>
        {value}
      </dd>
    </div>
  );
}

function Panel({
  title,
  hint,
  children,
}: {
  title: string;
  hint: string;
  children: React.ReactNode;
}) {
  return (
    <section className="flex flex-col gap-4 rounded-xl border bg-card p-5">
      <div>
        <h2 className="text-base font-semibold">{title}</h2>
        <p className="text-sm text-muted-foreground">{hint}</p>
      </div>
      {children}
    </section>
  );
}

const BAR_TONE = {
  primary: "bg-primary",
  muted: "bg-muted-foreground/40",
  accent: "bg-chart-2",
} as const;

function Bar({
  label,
  value,
  width,
  tone,
  strong = false,
}: {
  label: React.ReactNode;
  value: string;
  width: number;
  tone: keyof typeof BAR_TONE;
  strong?: boolean;
}) {
  return (
    <li className="grid grid-cols-[minmax(0,10rem)_minmax(0,1fr)_3.5rem] items-center gap-3 text-sm">
      <span className={strong ? "truncate font-semibold" : "truncate"}>
        {label}
      </span>
      <span className="h-2.5 rounded-full bg-muted" aria-hidden>
        <span
          className={`block h-2.5 rounded-full ${BAR_TONE[tone]}`}
          style={{ width: `${Math.max(width, width > 0 ? 2 : 0)}%` }}
        />
      </span>
      <span className="text-right font-medium tabular-nums">{value}</span>
    </li>
  );
}
