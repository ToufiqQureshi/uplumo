import { cn } from "cn";
import type { SearchBrief } from "./contentEditorApi";
import { parseArticle } from "./article-document";
import { mentionsTopic } from "./scoring-text";

// Result types worth naming to a writer. AI Overview, featured snippet and
// People also ask have their own sections, so they are not repeated here.
const FEATURE_LABELS: Record<string, string> = {
  video: "videos",
  short_videos: "short videos",
  images: "images",
  discussions_and_forums: "forum discussions",
  perspectives: "personal perspectives",
  top_stories: "news stories",
  local_pack: "local map results",
  shopping: "product listings",
  popular_products: "product listings",
  knowledge_graph: "a knowledge panel",
  recipes: "recipes",
  scholarly_articles: "research papers",
};

const chipTone = (covered: boolean) =>
  covered
    ? "border-success/40 bg-success/10"
    : "border-warning/40 bg-warning/10";

/**
 * What Google itself shows for the brief's search: its AI Overview, the
 * featured answer, related searches and other result types. All of it comes
 * from the SERP the brief already bought; showing it costs nothing.
 */
export function SerpInsights({
  brief,
  content,
}: {
  brief: SearchBrief;
  content: string;
}) {
  if (!brief.serpRead) {
    return (
      <p className="rounded-md bg-muted px-3 py-2 text-xs text-muted-foreground">
        This brief was built before Uplumo read Google&apos;s AI Overview,
        featured answer and related searches. Refresh it to add them.
      </p>
    );
  }
  const { text } = parseArticle(content);
  const overview = brief.aiOverview;
  const snippet = brief.featuredSnippet;
  const features = [
    ...new Set(
      brief.serpFeatures.flatMap((feature) =>
        FEATURE_LABELS[feature] ? [FEATURE_LABELS[feature]] : [],
      ),
    ),
  ];
  return (
    <div className="space-y-4 text-sm">
      {overview ? (
        <div className="space-y-2 rounded-lg border p-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="font-medium">Google&apos;s AI Overview</h3>
            <span
              className={cn(
                "rounded-full border px-2 py-0.5 text-xs",
                chipTone(overview.citesYou),
              )}
            >
              {overview.citesYou ? "Cites your site" : "Does not cite you yet"}
            </span>
          </div>
          {overview.terms.length ? (
            <div>
              <p className="mb-1.5 text-xs text-muted-foreground">
                Phrases it uses. Green ones are in your draft.
              </p>
              <ul className="flex flex-wrap gap-1.5">
                {overview.terms.map((term) => (
                  <li
                    key={term}
                    className={cn(
                      "rounded-full border px-2.5 py-1 text-xs",
                      chipTone(mentionsTopic(text, term)),
                    )}
                  >
                    {term}
                  </li>
                ))}
              </ul>
            </div>
          ) : null}
          <details>
            <summary className="cursor-pointer text-xs font-medium">
              Read the AI Overview
            </summary>
            <p className="mt-2 max-h-64 overflow-y-auto whitespace-pre-line text-xs leading-5 text-muted-foreground">
              {overview.text}
            </p>
          </details>
          {overview.references.length ? (
            <details>
              <summary className="cursor-pointer text-xs font-medium">
                Pages it cites ({overview.references.length})
              </summary>
              <ul className="mt-2 space-y-2">
                {overview.references.map((ref) => (
                  <li key={ref.url} className="text-xs">
                    <a
                      href={ref.url}
                      target="_blank"
                      rel="noreferrer noopener"
                      className="font-medium text-primary underline-offset-2 hover:underline"
                    >
                      {ref.title || ref.domain}
                    </a>
                    <span className="text-muted-foreground">
                      {" "}
                      · {ref.domain}
                    </span>
                    {ref.text ? (
                      <p className="mt-0.5 line-clamp-3 text-muted-foreground">
                        “{ref.text}”
                      </p>
                    ) : null}
                  </li>
                ))}
              </ul>
              <p className="mt-2 text-xs text-muted-foreground">
                The quoted passage is what Google took from each page: short,
                direct and specific.
              </p>
            </details>
          ) : null}
        </div>
      ) : (
        <p className="text-xs text-muted-foreground">
          Google showed no AI Overview for this search when the brief was built.
        </p>
      )}

      {snippet ? (
        <div className="rounded-lg border p-3">
          <h3 className="font-medium">Featured answer: a {snippet.format}</h3>
          <p className="mt-1 text-xs text-muted-foreground">
            From{" "}
            <a
              href={snippet.url}
              target="_blank"
              rel="noreferrer noopener"
              className="text-primary underline-offset-2 hover:underline"
            >
              {snippet.title || snippet.domain}
            </a>
            .{" "}
            {snippet.format === "paragraph"
              ? "Open with a short, direct answer to the topic."
              : `Offer a ${snippet.format} that answers the topic directly.`}
          </p>
          {snippet.text ? (
            <p className="mt-2 line-clamp-4 whitespace-pre-line text-xs text-muted-foreground">
              {snippet.text}
            </p>
          ) : null}
        </div>
      ) : null}

      {brief.relatedSearches.length ? (
        <div>
          <h3 className="label-mono mb-2 text-muted-foreground">
            Related searches
          </h3>
          <ul className="flex flex-wrap gap-1.5">
            {brief.relatedSearches.map((search) => (
              <li
                key={search}
                className={cn(
                  "rounded-full border px-2.5 py-1 text-xs",
                  chipTone(mentionsTopic(text, search)),
                )}
              >
                {search}
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      {features.length ? (
        <p className="text-xs text-muted-foreground">
          Google also shows {features.join(", ")} for this search.
        </p>
      ) : null}
    </div>
  );
}
