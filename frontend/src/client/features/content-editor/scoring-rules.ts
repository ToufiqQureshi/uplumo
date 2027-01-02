import { sortBy } from "remeda";
import { sectionText, type Block } from "./article-document";
import type { ContentBrief, ContentDraftInput } from "./scoring";
import {
  directAnswerCheck,
  entitiesCheck,
  factsCheck,
  questionSections,
  questionSectionsCheck,
} from "./scoring-answer-checks";
import { listed, plural } from "./scoring-check-helpers";
import {
  fillerCheck,
  headingsCheck,
  listTableCheck,
  ownLinksCheck,
  readabilityCheck,
  sourceLinksCheck,
  titleCheck,
} from "./scoring-checks";
import { SCORING_RULES as RULES } from "./scoring-config";
import { describesImage, type TextContext } from "./scoring-context";
import {
  aiOverviewCheck,
  answerFormatCheck,
  relatedSearchesCheck,
} from "./scoring-serp-checks";
import {
  definitionCheck,
  faqCheck,
  freshnessCheck,
  searchDescriptionCheck,
} from "./scoring-signals";
import {
  asksQuestion,
  countWords as count,
  firstWords,
  mentionsTopic,
  phraseCount,
} from "./scoring-text";
import { makeScoreCheck as check, type ScoreCheck } from "./scoring-utils";

const headingsOf = (ctx: TextContext, ...levels: number[]) =>
  ctx.blocks.flatMap((block) =>
    block.kind === "heading" && levels.includes(block.level)
      ? [block.text]
      : [],
  );

// Topic placement looks where a reader and Google look first. The title
// field is the page's H1, so a second H1 in the body is not required.
function topicPlacement(d: ContentDraftInput, ctx: TextContext): ScoreCheck {
  const rule = RULES.topicPlacement;
  if (!ctx.topic) {
    return check(
      "topic-placement",
      "Topic placement",
      "Add a target topic to check placement.",
      rule.weight,
      0,
    );
  }
  const places: Array<[string, string]> = [
    ["title", d.title.trim() || (headingsOf(ctx, 1)[0] ?? "")],
    ["opening", firstWords(ctx.prose.join("\n"), rule.openingWords)],
    ["a subheading", headingsOf(ctx, 2, 3).join("\n")],
    ["search description", d.metaDescription],
  ];
  const missing = places
    .filter(([, text]) => !mentionsTopic(text, ctx.topic))
    .map(([name]) => name);
  const placed = places.length - missing.length;
  return check(
    "topic-placement",
    "Topic placement",
    `${placed}/${places.length}: title, opening, a subheading and search description.` +
      (missing.length ? ` Missing in: ${missing.join(", ")}.` : ""),
    rule.weight,
    (rule.weight * placed) / places.length,
  );
}

function altTextCheck({ imageAlts }: TextContext): ScoreCheck {
  const total = imageAlts.length;
  const described = imageAlts.filter(describesImage).length;
  const weight = total ? RULES.altText.weight : 0;
  return check(
    "alt-text",
    "Descriptive image alt text",
    total
      ? `${described}/${total} images have descriptive alt text.`
      : "Not applicable: no images in this draft.",
    weight,
    total ? (weight * described) / total : 0,
  );
}

export function staticSeo(
  d: ContentDraftInput,
  ctx: TextContext,
): ScoreCheck[] {
  return [
    topicPlacement(d, ctx),
    titleCheck(d, ctx),
    searchDescriptionCheck(d, ctx.topic),
    headingsCheck(d, ctx),
    listTableCheck(
      ctx,
      "Add a list or table where it helps readers scan the page.",
    ),
    ownLinksCheck(ctx),
    sourceLinksCheck(ctx, "links-sources", RULES.sourceLinks.seoWeight),
    readabilityCheck(ctx),
    fillerCheck(ctx),
    altTextCheck(ctx),
  ];
}

type Terms = ContentBrief["terms"];

const pagesWith = (terms: Terms) =>
  terms.reduce((sum, item) => sum + Math.max(1, item.domains), 0);

// Presence is a useful coverage signal; repeating a term never earns extra
// points. Meaning and answer quality are reviewed separately.
function termCoverageCheck(ctx: TextContext, terms: Terms): ScoreCheck {
  const weight = terms.length ? RULES.briefTerms.coverageWeight : 0;
  const missing = terms.filter((t) => !phraseCount(ctx.text, t.term));
  const total = pagesWith(terms);
  return check(
    "term-coverage",
    "Important term coverage",
    terms.length
      ? `${terms.length - missing.length}/${terms.length} terms the top pages share are in the draft.` +
          (missing.length
            ? ` Missing: ${listed(missing.map((t) => t.term))}. Use the ones that fit your page.`
            : "")
      : "Not counted: the top pages share no clear terms.",
    weight,
    total ? (weight * (total - pagesWith(missing))) / total : 0,
  );
}

function termRangesCheck(ctx: TextContext, terms: Terms): ScoreCheck {
  const weight = terms.length ? RULES.briefTerms.rangeWeight : 0;
  const label = "Terms within suggested ranges";
  if (weight && !ctx.hasText)
    return check("term-ranges", label, "No article text yet.", weight, 0);
  const over = terms.filter((t) => phraseCount(ctx.text, t.term) > t.max);
  return check(
    "term-ranges",
    label,
    `${over.length} of ${plural(terms.length, "term")} used more than on the top pages.` +
      (over.length ? ` Overused: ${listed(over.map((t) => t.term))}.` : ""),
    weight,
    weight ? (weight * (terms.length - over.length)) / terms.length : 0,
  );
}

function depthCheck(ctx: TextContext, brief: ContentBrief): ScoreCheck {
  const { weight, fallbackLow, fallbackHigh } = RULES.briefDepth;
  const lengths = sortBy(
    (brief.competitorWordCounts ?? brief.competitorTexts.map(count)).filter(
      (n) => n > 0,
    ),
    (value) => value,
  );
  const last = lengths.length - 1;
  const low = lengths[Math.floor(last * 0.25)] ?? fallbackLow;
  const high = lengths[Math.ceil(last * 0.75)] ?? fallbackHigh;
  return check(
    "depth",
    "Draft depth",
    `${plural(ctx.wordCount, "word")}; ` +
      (lengths.length
        ? `top pages use ${low}–${high} words (${plural(lengths.length, "page")}).`
        : `the brief has no page lengths, so only drafts under ${low} words lose points.`) +
      " Cover the topic fully; length alone is not a goal.",
    weight,
    (weight * Math.min(ctx.wordCount, low)) / low,
  );
}

// A heading alone is not topic coverage. This measures presence of prose,
// not correctness: semantic review handles whether it answers the question.
const hasSection = (
  blocks: Block[],
  levels: number[],
  minWords: number,
  matches: (heading: string) => boolean,
) =>
  blocks.some(
    (block, index) =>
      block.kind === "heading" &&
      levels.includes(block.level) &&
      matches(block.text) &&
      count(sectionText(blocks, index)) >= minWords,
  );

function subtopicsCheck(ctx: TextContext, subtopics: string[]): ScoreCheck {
  const rule = RULES.briefSubtopics;
  const weight = subtopics.length ? rule.weight : 0;
  const missing = subtopics.filter(
    (subtopic) =>
      !hasSection(ctx.blocks, [2, 3], rule.minExplanationWords, (heading) =>
        mentionsTopic(heading, subtopic),
      ),
  );
  const covered = subtopics.length - missing.length;
  return check(
    "subtopics",
    "Brief subtopics with explanations",
    subtopics.length
      ? `${covered}/${subtopics.length} subtopics have a section with at least ${rule.minExplanationWords} words.` +
          (missing.length ? ` Not yet: ${listed(missing)}.` : "")
      : "Not counted: the top pages share no clear subtopics.",
    weight,
    weight ? (weight * covered) / subtopics.length : 0,
  );
}

/** The checks a search brief adds to the SEO score. */
export function briefSeo(ctx: TextContext, brief: ContentBrief): ScoreCheck[] {
  const terms = sortBy(
    brief.terms,
    [(term) => term.domains, "desc"],
    [(term) => term.term, "asc"],
  ).slice(0, RULES.briefTerms.scored);
  return [
    termCoverageCheck(ctx, terms),
    termRangesCheck(ctx, terms),
    depthCheck(ctx, brief),
    subtopicsCheck(ctx, brief.subtopics),
    relatedSearchesCheck(ctx, brief),
    answerFormatCheck(ctx, brief),
  ];
}

/** Whether the article has a heading for a brief question with an answer
 *  below it. */
const answersQuestion = (ctx: TextContext, question: string) =>
  hasSection(
    ctx.blocks,
    [2, 3, 4, 5, 6],
    RULES.briefQuestions.minAnswerWords,
    (heading) => asksQuestion(heading, question),
  );

function questionCoverageCheck(
  ctx: TextContext,
  brief: ContentBrief | undefined,
): ScoreCheck {
  const rule = RULES.briefQuestions;
  const label = "Answer the questions people ask";
  const questions = (brief?.questions ?? []).slice(0, rule.maxQuestions);
  if (!questions.length)
    return check(
      "question-coverage",
      label,
      brief
        ? "Not applicable: Google showed no questions for this topic."
        : "Not applicable yet: get a search brief to see the questions people ask.",
      0,
      0,
    );
  const missing = questions.filter((q) => !answersQuestion(ctx, q));
  const answered = questions.length - missing.length;
  return check(
    "question-coverage",
    label,
    `${answered}/${questions.length} questions from the brief have a matching heading and answer.` +
      (missing.length ? ` Not yet: ${listed(missing)}` : ""),
    rule.weight,
    (rule.weight * answered) / questions.length,
  );
}

// Google: no ideal length and no need to chunk content for AI. The checks
// only ask that the article opens with a real answer and answers the
// questions its own headings ask.
export function aeo(
  d: ContentDraftInput,
  ctx: TextContext,
  brief?: ContentBrief,
): ScoreCheck[] {
  const answeredSections = questionSections(ctx.blocks).filter(
    (section) => section.answered,
  ).length;
  const freshness = freshnessCheck(d);
  const author = Boolean(d.authorId?.trim());
  return [
    directAnswerCheck(ctx),
    questionSectionsCheck(ctx),
    definitionCheck(ctx),
    factsCheck(ctx),
    sourceLinksCheck(ctx, "sources", RULES.sourceLinks.aeoWeight),
    entitiesCheck(ctx),
    questionCoverageCheck(ctx, brief),
    check(
      "author",
      "Show who wrote it",
      author
        ? "An author is selected for the byline."
        : "Publish tab → choose an author so readers know who wrote it.",
      RULES.author.weight,
      author ? RULES.author.weight : 0,
    ),
    check(
      "freshness",
      "Show freshness",
      freshness.message,
      freshness.weight,
      freshness.passed ? freshness.weight : 0,
    ),
    aiOverviewCheck(ctx, brief),
    faqCheck(ctx.blocks, answeredSections),
    listTableCheck(
      ctx,
      "Add a list, steps or comparison table where it helps readers scan.",
    ),
    fillerCheck(ctx),
  ];
}
