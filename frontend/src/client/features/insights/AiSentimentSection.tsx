import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Sparkles } from "lucide-react";
import { useState } from "react";
import { Button } from "@/client/components/ui/button";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import { trackingKey } from "@/client/features/ai-search/trackingApi";
import { AiAction, InsightCard, MaxAiCredits } from "./AiAction";
import { insightsApi } from "./insightsApi";
import { MOODS, sentimentSummary, topComplaint, type Mood } from "./sentiment";
import { useLatestAnswers } from "./useLatestAnswers";
import { engineLabel } from "@/client/features/ai-search/platformLabels";
import { EngineName } from "@/client/features/ai-search/EngineName";

const MOOD_STYLE: Record<Mood, string> = {
  positive: "text-success",
  neutral: "text-muted-foreground",
  negative: "text-destructive",
};
const BAR: Record<Mood, string> = {
  positive: "bg-success",
  neutral: "bg-muted-foreground/40",
  negative: "bg-destructive",
};

/**
 * How AI answers speak about the brand, under the answers grid. Classifying
 * is paid and only runs on a click; reading the saved labels is free.
 */
export function AiSentimentSection({ projectId }: { projectId: string }) {
  const client = useQueryClient();
  const ai = useLatestAnswers(projectId);
  const [mood, setMood] = useState<Mood | null>(null);
  const [open, setOpen] = useState<string | null>(null);
  const classify = useMutation({
    retry: false,
    mutationFn: () => insightsApi.classifySentiment(projectId, ai.run!.id),
    onSettled: () =>
      client.invalidateQueries({ queryKey: trackingKey(projectId) }),
  });
  const s = sentimentSummary(ai.answers);
  const brand = ai.configuration?.brand ?? "your brand";
  const complaint = topComplaint(ai.answers);
  const negatives = ai.answers.filter((a) => a.sentiment === "negative");
  const list = ai.answers.flatMap((a) =>
    a.sentiment !== "" &&
    a.sentiment !== "not_mentioned" &&
    (!mood || a.sentiment === mood)
      ? [{ ...a, mood: a.sentiment }]
      : [],
  );

  // Only answers that name the brand cost credits; the rest are marked free.
  const toClassify = ai.answers.filter(
    (a) =>
      a.sentiment === "" &&
      a.status === "completed" &&
      a.answer.trim() !== "" &&
      a.brands[0]?.mentioned,
  ).length;

  // The answers grid above already explains a missing or empty check.
  if (ai.isPending || !ai.run || (s.total === 0 && toClassify === 0))
    return null;

  return (
    <section
      id="sentiment"
      aria-labelledby="sentiment-heading"
      className="flex scroll-mt-4 flex-col gap-4"
    >
      <h2 id="sentiment-heading" className="text-lg font-semibold">
        How AI talks about {brand}
      </h2>
      <InsightCard
        stamp={
          s.total
            ? `Latest check · ${s.total} answers that name you`
            : "Latest check · not read yet"
        }
        headline={
          s.total === 0 ? (
            `${toClassify} answer${toClassify === 1 ? " names" : "s name"} ${brand}. Read ${toClassify === 1 ? "it" : "them"} to see whether AI speaks well of you.`
          ) : (
            <>
              AI speaks{" "}
              <span className="text-success">
                well of you in {s.share("positive")}%
              </span>{" "}
              of answers that mention you
              {s.counts.negative ? (
                <>
                  , and{" "}
                  <span className="text-destructive">
                    negatively in {s.counts.negative}
                  </span>
                  {complaint ? <> (“{complaint}”)</> : null}
                </>
              ) : null}
              .
            </>
          )
        }
        evidence={
          s.total
            ? MOODS.map((m) => ({
                source: m,
                text: `${s.counts[m]} answers · ${s.share(m)}%`,
              }))
            : []
        }
      >
        <div className="flex flex-wrap items-center gap-2">
          {toClassify ? (
            <Button
              onClick={() => classify.mutate()}
              disabled={classify.isPending}
            >
              <Sparkles aria-hidden />
              {classify.isPending
                ? "Reading answers…"
                : `Read ${Math.min(toClassify, 20)} ${toClassify === 1 ? "answer that names" : "answers that name"} you`}
            </Button>
          ) : null}
          {toClassify ? <MaxAiCredits suffix=" per click" /> : null}
        </div>
        {classify.isError ? (
          <p role="alert" className="text-sm text-destructive">
            {getStandardErrorMessage(classify.error)}
          </p>
        ) : null}
        {classify.data?.remaining ? (
          <p className="text-sm text-muted-foreground">
            {classify.data.remaining} answers left; click again to continue.
          </p>
        ) : null}
        {negatives.length ? (
          <div className="flex flex-col gap-3 border-t pt-4">
            <span className="font-mono text-xs text-muted-foreground">
              FIX THE COMPLAINT
            </span>
            <AiAction
              projectId={projectId}
              label="Write a “what we fixed” Google post"
              input={{
                action: "business_post",
                brief: `Business: ${brand}. AI answers repeat this complaint: ${negatives
                  .map((a) => a.sentimentQuote || a.sentimentReason)
                  .filter(Boolean)
                  .slice(0, 5)
                  .join(
                    " | ",
                  )}. Write about what changed only as [VERIFY] placeholders.`,
              }}
            />
          </div>
        ) : null}
      </InsightCard>

      {s.total ? (
        <>
          <div className="grid gap-3 sm:grid-cols-3">
            {MOODS.map((m) => (
              <button
                key={m}
                type="button"
                aria-pressed={mood === m}
                onClick={() => setMood(mood === m ? null : m)}
                className="flex flex-col gap-1 rounded-xl border bg-card p-4 text-left hover:border-foreground/30 aria-pressed:border-foreground"
              >
                <span className="text-sm capitalize text-muted-foreground">
                  {m}
                </span>
                <span className={`font-serif text-4xl ${MOOD_STYLE[m]}`}>
                  {s.share(m)}%
                </span>
                <span className="font-mono text-xs text-muted-foreground">
                  {s.counts[m]} answers · click to filter
                </span>
              </button>
            ))}
          </div>
          <section className="flex flex-col gap-3 rounded-xl border bg-card p-4">
            <h2 className="font-mono text-xs text-muted-foreground">
              BY ENGINE
            </h2>
            {[...s.byEngine].map(([engine, c]) => {
              const n = c.positive + c.neutral + c.negative;
              return (
                <div
                  key={engine}
                  className="grid grid-cols-[100px_1fr_70px] items-center gap-3 text-sm"
                >
                  <EngineName engine={engine} />
                  <div
                    className="flex h-3 overflow-hidden rounded-full bg-muted"
                    role="img"
                    aria-label={`${engineLabel(engine)}: ${c.positive} positive, ${c.neutral} neutral, ${c.negative} negative`}
                  >
                    {MOODS.map((m) => (
                      <div
                        key={m}
                        className={BAR[m]}
                        style={{ width: `${(100 * c[m]) / n}%` }}
                      />
                    ))}
                  </div>
                  <span className="text-right font-mono text-xs text-muted-foreground">
                    {n} answers
                  </span>
                </div>
              );
            })}
          </section>
          <ol className="flex flex-col divide-y rounded-xl border bg-card">
            {list.map((a) => (
              <li key={a.id}>
                <button
                  type="button"
                  aria-expanded={open === a.id}
                  onClick={() => setOpen(open === a.id ? null : a.id)}
                  className="flex w-full flex-col gap-2 p-4 text-left hover:bg-muted/50"
                >
                  <span className="flex flex-wrap items-center gap-2 text-xs">
                    <span
                      className={`rounded-full border px-2 py-0.5 capitalize ${MOOD_STYLE[a.mood]}`}
                    >
                      {a.sentiment}
                    </span>
                    <span className="font-mono text-muted-foreground">
                      <EngineName engine={a.engine} size={14} /> · “{a.prompt}”
                    </span>
                  </span>
                  <span className="text-sm">
                    {a.sentimentQuote
                      ? `“${a.sentimentQuote}”`
                      : a.sentimentReason}
                  </span>
                  {open === a.id ? (
                    <span className="rounded-lg bg-muted p-3 text-sm text-muted-foreground">
                      <b className="text-foreground">Why:</b>{" "}
                      {a.sentimentReason}
                    </span>
                  ) : null}
                </button>
              </li>
            ))}
          </ol>
        </>
      ) : null}
    </section>
  );
}
