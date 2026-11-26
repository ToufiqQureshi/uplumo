import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { Button } from "@/client/components/ui/button";
import { AiAction } from "@/client/features/insights/AiAction";
import { promptGaps } from "@/client/features/insights/opportunities";
import { EngineName } from "../EngineName";
import type { TrackingAnswer, TrackingConfig } from "../trackingApi";
import { MarkdownAnswer } from "./MarkdownAnswer";

/**
 * Questions where AI named other businesses and not the customer, with the
 * answer that proves it. Reading is free; the draft button spends credits.
 */
export function GapQuestions({
  projectId,
  answers,
  configuration,
}: {
  projectId: string;
  answers: TrackingAnswer[];
  configuration: TrackingConfig;
}) {
  const [selected, setSelected] = useState<string | null>(null);
  const gaps = promptGaps(answers, configuration.domain);
  const current = gaps.find((g) => g.prompt === selected) ?? gaps[0];
  if (!current) return null;

  return (
    <section aria-labelledby="gap-questions" className="flex flex-col gap-3">
      <div>
        <h2 id="gap-questions" className="text-lg font-semibold">
          Questions where AI recommends someone else
        </h2>
        <p className="text-sm text-muted-foreground">
          Pick a question to read what AI said and who it named instead of you.
        </p>
      </div>
      <div className="flex flex-col gap-4 lg:flex-row lg:items-start">
        <ol className="flex min-w-0 flex-1 flex-col divide-y rounded-xl border bg-card">
          {gaps.map((g) => (
            <li key={g.prompt}>
              <button
                type="button"
                aria-pressed={current.prompt === g.prompt}
                onClick={() => setSelected(g.prompt)}
                className="flex w-full flex-col gap-2 p-4 text-left hover:bg-muted/50 aria-pressed:bg-muted"
              >
                <span className="font-medium">“{g.prompt}”</span>
                <span className="flex flex-wrap items-center gap-2 text-xs">
                  {g.rivals.map((r) => (
                    <span
                      key={r}
                      className="rounded-full border border-destructive/40 px-2 py-0.5 text-destructive"
                    >
                      {r}
                    </span>
                  ))}
                  {g.engines.map((engine) => (
                    <span key={engine} className="text-muted-foreground">
                      <EngineName engine={engine} size={14} />
                    </span>
                  ))}
                </span>
              </button>
            </li>
          ))}
        </ol>
        <aside className="flex min-w-0 flex-1 flex-col gap-3 rounded-xl border bg-card p-5">
          <h3 className="font-serif text-xl">“{current.prompt}”</h3>
          <blockquote className="rounded-lg bg-muted p-3 text-sm">
            {current.excerpt ? (
              <MarkdownAnswer text={current.excerpt} />
            ) : (
              "No answer text saved."
            )}
          </blockquote>
          {current.sources.length ? (
            <p className="text-xs text-muted-foreground">
              Sources AI cited: {current.sources.join(", ")}
            </p>
          ) : null}
          <div className="flex flex-wrap gap-2">
            <AiAction
              key={current.prompt}
              projectId={projectId}
              label="Draft the page that wins this question"
              input={{
                action: "outline",
                targetKeyword: current.prompt.slice(0, 200),
                title: current.prompt.slice(0, 200),
                brief: `AI named ${current.rivals.join(", ")} for this question and cited ${current.sources.join(", ") || "no pages"}. Our business: ${configuration.brand} (${configuration.domain}). Start with a direct 40-word answer AI can quote.`,
              }}
            >
              {() => (
                <Button
                  size="xs"
                  variant="outline"
                  nativeButton={false}
                  render={
                    <Link
                      to="/p/$projectId/content-editor"
                      params={{ projectId }}
                    />
                  }
                >
                  Open Content editor
                </Button>
              )}
            </AiAction>
            <Button
              variant="outline"
              nativeButton={false}
              render={
                <Link
                  to="/p/$projectId/ai-visibility/test"
                  params={{ projectId }}
                  search={{
                    q: current.prompt.slice(0, 500),
                    hb: configuration.brand || undefined,
                  }}
                />
              }
            >
              Ask this question again
            </Button>
          </div>
        </aside>
      </div>
    </section>
  );
}
