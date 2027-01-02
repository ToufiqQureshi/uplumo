import { useRef } from "react";
import { toast } from "sonner";
import { BriefProgress } from "./BriefProgress";
import { ResearchInsights } from "./ResearchInsights";
import { SerpInsights } from "./SerpInsights";
import { SCORING_RULES } from "./scoring-config";
import { useMutation } from "@tanstack/react-query";
import { RefreshCw, Search } from "lucide-react";
import { cn } from "cn";
import { useConfirm } from "@/client/components/ConfirmDialog";
import { Button } from "@/client/components/ui/button";
import { formatCredits } from "@/client/features/billing/credits/format";
import { useBillingUsage } from "@/client/features/billing/usageApi";
import { briefMatchesTopic, termUsage } from "./brief-view";
import { fetchSearchBrief, type SearchBrief } from "./contentEditorApi";
import { parseArticle } from "./article-document";
import { asksQuestion } from "./scoring-text";
import { useEditorSession } from "./editor-session";

const BRIEF_COST_ACTION = "content_brief";

const usageTone = {
  under: "border-warning/40 bg-warning/10",
  "in-range": "border-success/40 bg-success/10",
  over: "border-destructive/40 bg-destructive/10",
} as const;

/**
 * The search brief: what the pages ranking for the topic cover. Building one
 * costs credits, so it only runs when the writer asks; a brief someone else
 * already built for the same topic and market is free.
 */
export function BriefPanel({
  projectId,
  keyword,
  content,
  targetTopics,
  brief,
  onBrief,
}: {
  projectId: string;
  keyword: string;
  content: string;
  targetTopics?: string;
  brief: SearchBrief | null;
  onBrief: (brief: SearchBrief) => void;
}) {
  const { editor } = useEditorSession();
  const topic = keyword.trim();
  const billingUsage = useBillingUsage();
  const briefCost = billingUsage.data?.costs.find(
    (cost) =>
      cost.feature === "keyword_research" && cost.action === BRIEF_COST_ACTION,
  );
  const maxCredits = briefCost?.maxCredits ?? 0;
  const chargesCredits =
    billingUsage.data?.chargesCredits && !billingUsage.data.unlimited;
  const creditQuoteReady =
    billingUsage.data !== undefined && (!chargesCredits || maxCredits > 0);
  const creditQuoteUnavailable =
    (!billingUsage.data && billingUsage.isError) ||
    Boolean(chargesCredits && maxCredits === 0);
  const creditQuote = !billingUsage.data
    ? billingUsage.isError
      ? "Credit quote unavailable; brief actions are disabled."
      : "Loading credit quote…"
    : !chargesCredits
      ? "No credits are charged to this workspace."
      : maxCredits > 0
        ? `Up to ${formatCredits(maxCredits)} credits for a new brief · ${formatCredits(billingUsage.data.balanceCredits)} left.`
        : "Credit quote unavailable; brief actions are disabled.";
  const confirm = useConfirm();
  const pending = useRef(false);
  const mutation = useMutation({
    mutationFn: (refresh: boolean) =>
      fetchSearchBrief({ data: { projectId, keyword: topic, refresh } }),
    retry: false,
    onSuccess: onBrief,
    meta: { errorToast: false },
  });
  const run = (refresh: boolean) => {
    if (pending.current) return;
    pending.current = true;
    mutation.mutate(refresh, {
      onSettled: () => {
        pending.current = false;
      },
    });
  };
  const current = brief && briefMatchesTopic(brief, topic) ? brief : null;
  const usage = current ? termUsage(current, content) : [];
  // The same match the score uses, so "Heading present" and the score agree.
  const hasHeadingFor = (question: string) =>
    parseArticle(content).blocks.some(
      (block) =>
        block.kind === "heading" &&
        block.level > 1 &&
        asksQuestion(block.text, question),
    );

  if (!current) {
    return (
      <section className="space-y-3 rounded-xl border bg-card p-4">
        <h2 className="font-medium">Search brief</h2>
        <p className="text-sm leading-6 text-muted-foreground">
          See what the pages ranking on Google for your topic cover: the terms
          they use, the questions people ask and how long they are. Your score
          then compares your article with them.
        </p>
        {brief && !current ? (
          <p className="rounded-md bg-muted px-3 py-2 text-xs text-muted-foreground">
            Your topic changed, so the brief for “{brief.keyword}” no longer
            applies.
          </p>
        ) : null}
        <p
          role={creditQuoteUnavailable ? "alert" : undefined}
          className={cn(
            "text-xs",
            creditQuoteUnavailable
              ? "text-destructive"
              : "text-muted-foreground",
          )}
        >
          {creditQuote}
        </p>
        <Button
          className="w-full"
          disabled={!topic || mutation.isPending || !creditQuoteReady}
          onClick={() => run(false)}
        >
          <Search aria-hidden />
          {mutation.isPending ? "Reading the top pages…" : "Get search brief"}
        </Button>
        {mutation.isPending ? <BriefProgress /> : null}
        {!topic ? (
          <p className="text-xs text-muted-foreground">
            Add a target topic first.
          </p>
        ) : (
          <p className="text-xs text-muted-foreground">
            A cached brief uses no extra credits. Search briefs require an
            eligible paid plan.
          </p>
        )}
        {mutation.isError ? (
          <p role="alert" className="text-sm text-destructive">
            {mutation.error instanceof Error
              ? mutation.error.message
              : "Could not get the brief."}
          </p>
        ) : null}
      </section>
    );
  }

  return (
    <section className="space-y-4 rounded-xl border bg-card p-4">
      <div className="flex items-start justify-between gap-2">
        <div>
          <h2 className="font-medium">Search brief</h2>
          <p className="text-xs text-muted-foreground">
            “{current.keyword}” · {current.competitors.length} top pages ·{" "}
            {new Date(current.fetchedAt).toLocaleDateString()}
          </p>
          <p
            role={creditQuoteUnavailable ? "alert" : undefined}
            className={cn(
              "mt-1 text-xs",
              creditQuoteUnavailable
                ? "text-destructive"
                : "text-muted-foreground",
            )}
          >
            {creditQuote}
          </p>
        </div>
        <Button
          variant="outline"
          size="sm"
          disabled={mutation.isPending || !creditQuoteReady}
          onClick={() =>
            confirm.ask({
              title: "Refresh the brief?",
              body: chargesCredits
                ? `This reads the current top results again and can use up to ${formatCredits(maxCredits)} credits.`
                : "This reads the current top results again. No credits are charged to this workspace.",
              confirmLabel: "Refresh brief",
              onConfirm: () => run(true),
            })
          }
        >
          <RefreshCw aria-hidden />
          Refresh
        </Button>
      </div>
      {mutation.isPending ? <BriefProgress /> : null}
      {mutation.isError ? (
        <p role="alert" className="text-sm text-destructive">
          {mutation.error instanceof Error
            ? mutation.error.message
            : "Could not refresh the brief."}
        </p>
      ) : null}

      <ResearchInsights
        brief={current}
        targetTopics={targetTopics ?? keyword}
      />
      <SerpInsights brief={current} content={content} />
      <div>
        <h3 className="label-mono mb-2 text-muted-foreground">
          Terms · used / competitor reference
        </h3>
        {usage.length ? (
          <ul className="flex flex-wrap gap-1.5">
            {usage.map((item) => (
              <li key={item.term}>
                <button
                  type="button"
                  title="Find in the article"
                  className={cn(
                    "rounded-full border px-2.5 py-1 text-xs",
                    usageTone[item.status],
                  )}
                  onClick={() => {
                    if (!editor) {
                      toast.info("Open the article editor to find this term.");
                      return;
                    }
                    let range: { from: number; to: number } | undefined;
                    // Match in the original text: lowercasing can change a
                    // string's length (İ), which would select the wrong text.
                    const pattern = new RegExp(
                      item.term.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"),
                      "iu",
                    );
                    editor.state.doc.descendants((node, position) => {
                      if (range || !node.isText || !node.text) return !range;
                      const match = pattern.exec(node.text);
                      if (match) {
                        range = {
                          from: position + match.index,
                          to: position + match.index + match[0].length,
                        };
                      }
                      return !range;
                    });
                    if (range) {
                      editor.chain().focus().setTextSelection(range).run();
                    } else {
                      toast.info(
                        `“${item.term}” is not in the article. Add it only where it helps explain the topic.`,
                      );
                    }
                  }}
                >
                  {item.term}{" "}
                  <span className="font-mono text-muted-foreground">
                    {item.used} / {item.min}–{item.max}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        ) : (
          <p className="text-xs text-muted-foreground">
            The top pages share no clear terms for this topic.
          </p>
        )}
      </div>

      {current.questions.length ? (
        <div>
          <h3 className="label-mono mb-2 text-muted-foreground">
            Questions people ask
          </h3>
          <ul className="space-y-1.5">
            {current.questions
              .slice(0, SCORING_RULES.briefQuestions.maxQuestions)
              .map((question) => (
                <li
                  key={question}
                  className="flex items-start justify-between gap-2 text-sm"
                >
                  <span>{question}</span>
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={!editor || hasHeadingFor(question)}
                    onClick={() =>
                      editor
                        ?.chain()
                        .focus("end")
                        .insertContent(`\n\n## ${question}\n\n`, {
                          contentType: "markdown",
                        })
                        .run()
                    }
                  >
                    {hasHeadingFor(question)
                      ? "Heading present"
                      : "Add as heading"}
                  </Button>
                </li>
              ))}
          </ul>
        </div>
      ) : null}

      <details>
        <summary className="cursor-pointer text-sm font-medium">
          Top pages ({current.competitors.length})
        </summary>
        <ul className="mt-2 space-y-2">
          {current.competitors.map((competitor) => (
            <li key={competitor.url} className="text-xs">
              <a
                href={competitor.url}
                target="_blank"
                rel="noreferrer"
                className="font-medium text-primary underline-offset-2 hover:underline"
              >
                {competitor.title || new URL(competitor.url).hostname}
              </a>
              <span className="text-muted-foreground">
                {" "}
                · {competitor.wordCount.toLocaleString()} words
              </span>
              {competitor.citedByAI ? (
                <span className="ml-1 rounded-full border border-success/40 bg-success/10 px-1.5 py-0.5 text-[0.65rem]">
                  Cited in AI Overview
                </span>
              ) : null}
              {competitor.headings.length ? (
                <p className="mt-0.5 line-clamp-2 text-muted-foreground">
                  {competitor.headings.slice(0, 6).join(" · ")}
                </p>
              ) : null}
            </li>
          ))}
        </ul>
      </details>
      {confirm.dialog}
    </section>
  );
}
