import { Link } from "@tanstack/react-router";
import { ArrowUpRight, Check, ChevronDown, Info, Minus, X } from "lucide-react";
import { useId, useState } from "react";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import { EditPageButton } from "@/client/features/content-editor/EditPageButton";
import { EngineName } from "../EngineName";
import type { CellState } from "../aiVisibilityMetrics";
import type { QuestionAction, QuestionInsight } from "../questionInsights";
import { MarkdownAnswer } from "./MarkdownAnswer";
import { Pages, Section, Shown } from "./QuestionEvidence";

const STATE: Record<
  CellState,
  { label: string; tone: string; icon: typeof Check }
> = {
  named: {
    label: "named you",
    tone: "bg-success/10 text-success",
    icon: Check,
  },
  cited: {
    label: "linked you, did not name you",
    tone: "bg-warning/15 text-warning-foreground dark:text-warning",
    icon: Minus,
  },
  absent: {
    label: "did not name you",
    tone: "bg-destructive/10 text-destructive",
    icon: X,
  },
  failed: {
    label: "no answer",
    tone: "bg-muted text-muted-foreground",
    icon: Minus,
  },
  pending: {
    label: "waiting for answer",
    tone: "bg-muted text-muted-foreground",
    icon: Minus,
  },
};

/**
 * One tracked question: whether AI named the customer, then on open what AI
 * answered, who and what it used, why, and what to change. Saved data only.
 */
export function QuestionCard({
  projectId,
  insight,
  defaultOpen = false,
}: {
  projectId: string;
  insight: QuestionInsight;
  defaultOpen?: boolean;
}) {
  const [open, setOpen] = useState(defaultOpen);
  const bodyId = useId();

  return (
    <article className="overflow-hidden rounded-xl border bg-card">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={bodyId}
        onClick={() => setOpen(!open)}
        className="flex w-full flex-col gap-3 p-5 text-left hover:bg-muted/40"
      >
        <span className="flex items-start justify-between gap-4">
          <span className="text-base font-semibold leading-snug sm:text-lg">
            “{insight.prompt}”
          </span>
          <span className="flex shrink-0 items-center gap-1 text-sm text-muted-foreground">
            {open ? "Hide" : "Details"}
            <ChevronDown
              aria-hidden
              className={`size-4 transition-transform ${open ? "rotate-180" : ""}`}
            />
          </span>
        </span>
        <span className="flex flex-wrap gap-2">
          {insight.engines.map((e) => {
            const s = STATE[e.state];
            const Icon = s.icon;
            return (
              <span
                key={e.engine}
                className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-medium ${s.tone}`}
              >
                <Icon aria-hidden className="size-3.5" />
                <EngineName engine={e.engine} size={14} />
                <span>{s.label}</span>
              </span>
            );
          })}
        </span>
        {insight.chosen.length && !insight.won ? (
          <span className="text-sm text-muted-foreground">
            AI recommended{" "}
            <span className="font-medium text-foreground">
              {insight.chosen.map((c) => c.name).join(", ")}
            </span>
          </span>
        ) : null}
      </button>

      {open ? (
        <div
          id={bodyId}
          className="flex flex-col gap-6 border-t px-5 pt-5 pb-6"
        >
          <Answers projectId={projectId} insight={insight} />
          <Why insight={insight} />
          <Actions projectId={projectId} actions={insight.actions} />
          <Pages insight={insight} />
          <Shown insight={insight} />
        </div>
      ) : null}
    </article>
  );
}

function Answers({
  projectId,
  insight,
}: {
  projectId: string;
  insight: QuestionInsight;
}) {
  const answered = insight.engines.filter((e) => e.excerpt);
  const [engine, setEngine] = useState(answered[0]?.engine ?? "");
  const current = answered.find((e) => e.engine === engine) ?? answered[0];
  if (!current) return null;
  return (
    <Section title="What AI answered">
      {answered.length > 1 ? (
        <div
          role="group"
          aria-label="Engine"
          className="flex w-fit flex-wrap gap-1 rounded-lg bg-muted p-1"
        >
          {answered.map((e) => (
            <button
              key={e.engine}
              type="button"
              aria-pressed={e.engine === current.engine}
              onClick={() => setEngine(e.engine)}
              className="rounded-md px-3 py-1.5 text-sm text-muted-foreground aria-pressed:bg-background aria-pressed:text-foreground aria-pressed:shadow-sm"
            >
              <EngineName engine={e.engine} size={14} />
            </button>
          ))}
        </div>
      ) : null}
      <blockquote className="rounded-lg border-l-2 bg-muted/50 px-4 py-3 text-sm leading-relaxed">
        <MarkdownAnswer text={current.excerpt} />
      </blockquote>
      <Link
        to="/p/$projectId/ai-visibility/prompts"
        params={{ projectId }}
        search={{
          q: insight.prompt.slice(0, 500),
          e: current.engine,
        }}
        className="w-fit text-sm font-medium underline underline-offset-4"
      >
        Read the full answer
      </Link>
    </Section>
  );
}

const REASON_ICON = { bad: X, good: Check, info: Info } as const;
const REASON_TONE = {
  bad: "text-destructive",
  good: "text-success",
  info: "text-muted-foreground",
} as const;

function Why({ insight }: { insight: QuestionInsight }) {
  if (!insight.reasons.length) return null;
  return (
    <Section
      title="What the saved answers show"
      hint="Shows mentions, links and results we received. It does not tell us why a model chose them."
    >
      <ul className="flex flex-col gap-2.5">
        {insight.reasons.map((r) => {
          const Icon = REASON_ICON[r.tone];
          return (
            <li key={r.text} className="flex gap-2.5 text-sm leading-relaxed">
              <Icon
                aria-hidden
                className={`mt-0.5 size-4 shrink-0 ${REASON_TONE[r.tone]}`}
              />
              <span>{r.text}</span>
            </li>
          );
        })}
      </ul>
      {insight.searches.length ? (
        <div className="flex flex-col gap-2">
          <p className="text-sm text-muted-foreground">
            What AI searched the web for:
          </p>
          <ul className="flex flex-wrap gap-2">
            {insight.searches.map((q) => (
              <li key={q}>
                <Badge variant="secondary">{q}</Badge>
              </li>
            ))}
          </ul>
        </div>
      ) : null}
    </Section>
  );
}

function Actions({
  projectId,
  actions,
}: {
  projectId: string;
  actions: QuestionAction[];
}) {
  if (!actions.length) return null;
  return (
    <Section title="What to do">
      <ol className="flex flex-col gap-2">
        {actions.map((a, i) => (
          <li
            key={a.title}
            className="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-primary/5 p-4"
          >
            <div className="flex min-w-0 flex-[1_1_20rem] gap-3">
              <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-primary text-xs font-semibold text-primary-foreground">
                {i + 1}
              </span>
              <div className="min-w-0">
                <p className="font-medium">{a.title}</p>
                <p className="text-sm text-muted-foreground">{a.detail}</p>
              </div>
            </div>
            <ActionButton projectId={projectId} action={a} />
          </li>
        ))}
      </ol>
    </Section>
  );
}

function ActionButton({
  projectId,
  action,
}: {
  projectId: string;
  action: QuestionAction;
}) {
  if (action.kind === "write")
    return (
      <Button
        size="sm"
        nativeButton={false}
        render={
          <Link
            to="/p/$projectId/content-editor"
            params={{ projectId }}
            search={{ keyword: action.keyword }}
          />
        }
      >
        Write the page
      </Button>
    );
  if (action.kind === "improve")
    return (
      <EditPageButton
        projectId={projectId}
        url={action.url}
        variant="default"
        label="Open the page"
      />
    );
  return (
    <Button
      size="sm"
      variant="outline"
      nativeButton={false}
      render={<a href={action.url} target="_blank" rel="noopener noreferrer" />}
    >
      Open the site
      <ArrowUpRight data-icon="inline-end" aria-hidden />
    </Button>
  );
}
