import type { ArticleDocument } from "./article-document";
import { shingles } from "./copy-check";
import type { ContentBrief } from "./scoring";
import { SCORING_RULES } from "./scoring-config";
import { countWords, phraseCount } from "./scoring-text";

const RULES = SCORING_RULES.caps;

// The brief's page texts do not change while the writer types.
const pageShingles = new WeakMap<string[], Set<string>[]>();
function shinglesOf(pages: string[]) {
  const known = pageShingles.get(pages) ?? pages.map(shingles);
  pageShingles.set(pages, known);
  return known;
}

function overlapsCompetitor(text: string, pages: string[]) {
  const draft = [...shingles(text)];
  return shinglesOf(pages).some((page) => {
    const matches = draft.filter((run) => page.has(run)).length;
    return (
      matches >= RULES.copiedRuns && matches / draft.length >= RULES.copiedShare
    );
  });
}

/** Whether the topic is repeated so often that it reads as stuffing. */
function stuffed(uses: number, words: number) {
  const natural = Math.ceil(words * RULES.naturalShare);
  return (
    uses >= RULES.stuffingUses &&
    uses > natural * 2 &&
    uses > RULES.stuffingShare * words
  );
}

/** Problems that limit the score whatever the checks earn. */
export function scoreCap(
  document: ArticleDocument,
  topic: string,
  brief?: ContentBrief,
): { cap?: number; reason?: string; blocksPublish: boolean } {
  const wordCount = countWords(document.text.value);
  const blocksPublish = stuffed(phraseCount(document.text, topic), wordCount);
  const caps: Array<{ cap: number; reason: string }> = [];
  if (blocksPublish)
    caps.push({
      cap: RULES.stuffing,
      reason: "Repeated target topic use may read as keyword stuffing.",
    });
  if (brief && overlapsCompetitor(document.text.value, brief.competitorTexts))
    caps.push({
      cap: RULES.copied,
      reason: "Substantial phrase overlap with a competitor was found.",
    });
  if (wordCount < RULES.minWords)
    caps.push({
      cap: RULES.shortDraft,
      reason: `Score is capped for drafts under ${RULES.minWords} words.`,
    });
  if (!caps.length) return { blocksPublish };
  return {
    cap: Math.min(...caps.map((item) => item.cap)),
    reason: caps.map((item) => item.reason).join(" "),
    blocksPublish,
  };
}
