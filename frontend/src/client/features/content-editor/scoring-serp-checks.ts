import type { ContentBrief } from "./scoring";
import { SCORING_RULES as RULES } from "./scoring-config";
import type { TextContext } from "./scoring-context";
import { mentionsTopic } from "./scoring-text";
import { makeScoreCheck as check, type ScoreCheck } from "./scoring-utils";

const notCounted = (id: string, label: string, detail: string) =>
  check(id, label, detail, 0, 0);

const listed = (items: string[]) =>
  items.length > 4
    ? `${items.slice(0, 4).join(", ")} and ${items.length - 4} more`
    : items.join(", ");

/** Why a SERP check cannot score yet, or undefined when it can. */
function serpUnavailable(brief: ContentBrief | undefined) {
  if (!brief) return "Get a search brief to compare with what Google shows.";
  if (!brief.serpRead)
    return "This brief was built before Uplumo read Google's AI Overview and related searches. Refresh it to add them.";
  return undefined;
}

/**
 * The phrases Google's AI Overview uses for the topic. Covering them makes
 * the page a fuller source for an AI answer; it cannot promise a citation.
 */
export function aiOverviewCheck(
  body: string,
  brief: ContentBrief | undefined,
): ScoreCheck {
  const id = "ai-overview",
    label = "Cover what Google's AI Overview says";
  const unavailable = serpUnavailable(brief);
  if (unavailable) return notCounted(id, label, unavailable);
  const terms = brief?.aiOverviewTerms ?? [];
  if (!brief?.aiOverviewTerms)
    return notCounted(
      id,
      label,
      "Not counted: Google showed no AI Overview for this search when the brief was built.",
    );
  if (!terms.length)
    return notCounted(
      id,
      label,
      "Not counted: the AI Overview uses no phrases beyond your topic.",
    );
  const missing = terms.filter((term) => !mentionsTopic(body, term));
  const covered = terms.length - missing.length;
  return check(
    id,
    label,
    `${covered}/${terms.length} phrases from Google's AI Overview are in the draft.` +
      (missing.length
        ? ` Missing: ${listed(missing)}. Cover the ones that fit your page, in your own words.`
        : ""),
    RULES.aiOverview.weight,
    (RULES.aiOverview.weight * covered) / terms.length,
  );
}

/** Related searches the draft answers: every meaningful word present. */
export function relatedSearchesCheck(
  body: string,
  brief: ContentBrief,
): ScoreCheck {
  const id = "related-searches",
    label = "Cover related searches";
  const unavailable = serpUnavailable(brief);
  if (unavailable) return notCounted(id, label, unavailable);
  const searches = (brief.relatedSearches ?? []).slice(
    0,
    RULES.relatedSearches.scored,
  );
  if (!searches.length)
    return notCounted(
      id,
      label,
      "Not counted: Google showed no related searches for this topic.",
    );
  const missing = searches.filter((search) => !mentionsTopic(body, search));
  const covered = searches.length - missing.length;
  return check(
    id,
    label,
    `${covered}/${searches.length} related searches are covered.` +
      (missing.length ? ` Not yet: ${listed(missing)}.` : ""),
    RULES.relatedSearches.weight,
    (RULES.relatedSearches.weight * covered) / searches.length,
  );
}

/**
 * When Google's featured answer is a list or table, the page offers the same
 * shape. A paragraph answer is already covered by the opening-answer check.
 */
export function answerFormatCheck(
  ctx: TextContext,
  brief: ContentBrief,
): ScoreCheck {
  const id = "answer-format",
    label = "Match the answer format Google shows";
  const unavailable = serpUnavailable(brief);
  if (unavailable) return notCounted(id, label, unavailable);
  const format = brief.snippetFormat;
  if (format !== "list" && format !== "table")
    return notCounted(
      id,
      label,
      format
        ? "Not counted: Google's featured answer is a paragraph, which the opening answer check covers."
        : "Not counted: Google showed no featured snippet for this search.",
    );
  const kind = format === "list" ? "list" : "table";
  const found = ctx.blocks.some((block) => block.kind === kind);
  return check(
    id,
    label,
    found
      ? `Google shows a ${kind} as the featured answer, and the draft has one.`
      : `Google shows a ${kind} as the featured answer. Add a ${kind} that answers the topic directly.`,
    RULES.answerFormat.weight,
    found ? RULES.answerFormat.weight : 0,
  );
}
