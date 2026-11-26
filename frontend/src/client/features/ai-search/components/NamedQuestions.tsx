import { excerptAround } from "@/client/features/insights/opportunities";
import { EngineName } from "../EngineName";
import type { TrackingAnswer } from "../trackingApi";
import { promptMatrix } from "../aiVisibilityMetrics";
import { MarkdownAnswer } from "./MarkdownAnswer";

/**
 * Questions where AI already names the customer, with its words, so they see
 * what works and protect it. Saved answers only; hidden when there is none.
 */
export function NamedQuestions({
  answers,
  brand,
}: {
  answers: TrackingAnswer[];
  brand: string;
}) {
  const wins = promptMatrix(answers).flatMap((row) => {
    const named = Object.values(row.cells).filter((c) => c.state === "named");
    if (!named.length) return [];
    return [
      {
        prompt: row.prompt,
        engines: named.map((c) => c.answer.engine),
        excerpt: excerptAround(named[0].answer.answer, brand),
      },
    ];
  });
  if (!wins.length) return null;

  return (
    <section
      aria-labelledby="named-questions"
      className="flex flex-col gap-3 rounded-xl border bg-card p-5"
    >
      <div>
        <h2 id="named-questions" className="text-lg font-semibold">
          Where AI already names you
        </h2>
        <p className="text-sm text-muted-foreground">
          Keep the pages behind these answers up to date.
        </p>
      </div>
      <ol className="flex flex-col gap-4">
        {wins.map((w) => (
          <li key={w.prompt} className="flex flex-col gap-2">
            <span className="flex flex-wrap items-center gap-2 font-medium">
              “{w.prompt}”
              {w.engines.map((engine) => (
                <span key={engine} className="text-xs font-normal text-success">
                  <EngineName engine={engine} size={14} />
                </span>
              ))}
            </span>
            {w.excerpt ? (
              <blockquote className="rounded-lg bg-muted p-3 text-sm">
                <MarkdownAnswer text={w.excerpt} />
              </blockquote>
            ) : null}
          </li>
        ))}
      </ol>
    </section>
  );
}
