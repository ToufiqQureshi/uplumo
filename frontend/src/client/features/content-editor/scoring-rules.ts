import { sortBy } from "remeda";
import { makeScoreCheck as check, type ScoreCheck } from "./scoring-utils";

import {
  containsPhrase as has,
  countWords as count,
  headings as heads,
  headingsAtLevel,
  mentionsTopic,
  phraseCount,
  words,
} from "./scoring-text";
import type { ContentBrief, ContentDraftInput } from "./scoring";
import { SCORING_RULES as RULES } from "./scoring-config";
import { buildContext } from "./scoring-context";
import { primaryTargetTopic } from "./target-topics";
import {
  directAnswerCheck,
  entitiesCheck,
  factsCheck,
  questionSections,
  questionSectionsCheck,
} from "./scoring-answer-checks";
import {
  fillerCheck,
  headingsCheck,
  listTableCheck,
  ownLinksCheck,
  readabilityCheck,
  sourceLinksCheck,
  titleCheck,
} from "./scoring-checks";
import {
  aiOverviewCheck,
  answerFormatCheck,
  relatedSearchesCheck,
} from "./scoring-serp-checks";
import {
  definesTopic,
  faqCheck,
  freshnessCheck,
  searchDescriptionCheck,
} from "./scoring-signals";

export { freshnessCheck, freshWithinTwelveMonths } from "./scoring-signals";

// Topic placement looks where a reader and Google look first. The title
// field is the page's H1, so a second H1 in the body is not required.
function topicPlacement(d: ContentDraftInput, body: string): ScoreCheck {
  const topic = primaryTargetTopic(d.targetKeyword);
  if (!topic) {
    return check(
      "topic-placement",
      "Topic placement",
      "Add a target topic to check placement.",
      RULES.topicPlacement.weight,
      0,
    );
  }
  const subheadings = [
    ...headingsAtLevel(body, 2),
    ...headingsAtLevel(body, 3),
  ].join("\n");
  const places: Array<[string, string]> = [
    ["title", d.title || (headingsAtLevel(body, 1)[0] ?? "")],
    [
      "opening",
      words(body).slice(0, RULES.topicPlacement.openingWords).join(" "),
    ],
    ["a subheading", subheadings],
    ["search description", d.metaDescription],
  ];
  const missing = places
    .filter(([, text]) => !mentionsTopic(text, topic))
    .map(([name]) => name);
  const placed = places.length - missing.length;
  return check(
    "topic-placement",
    "Topic placement",
    placed +
      "/" +
      places.length +
      ": title, opening, a subheading and search description" +
      (missing.length ? ". Missing in: " + missing.join(", ") + "." : "."),
    RULES.topicPlacement.weight,
    (RULES.topicPlacement.weight * placed) / places.length,
  );
}

export function staticSeo(
  d: ContentDraftInput,
  body: string,
  siteDomain?: string,
): ScoreCheck[] {
  const ctx = buildContext(d, body, siteDomain);
  const images = [...body.matchAll(/!\[([^\]]*)\]\(([^)]+)\)/gu)],
    alt = images.filter(
      (m) => (m[1] ?? "").trim().length >= RULES.altText.minChars,
    ).length;
  return [
    topicPlacement(d, body),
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
    check(
      "alt-text",
      "Descriptive image alt text",
      images.length
        ? alt + "/" + images.length + " images have descriptive alt text."
        : "Not applicable: no images in this draft.",
      images.length ? RULES.altText.weight : 0,
      images.length ? (RULES.altText.weight * alt) / images.length : 0,
    ),
  ];
}
export function briefSeo(
  d: ContentDraftInput,
  body: string,
  brief: ContentBrief,
): ScoreCheck[] {
  const ctx = buildContext(d, body, brief.siteDomain),
    termRules = RULES.briefTerms,
    terms = sortBy(
      brief.terms,
      [(term) => term.domains, "desc"],
      [(term) => term.term, "asc"],
    ).slice(0, termRules.scored),
    denom = terms.reduce((s, t) => s + Math.max(1, t.domains), 0),
    covered = terms.reduce((s, t) => {
      const n = phraseCount(body, t.term);
      // Presence is a useful coverage signal; repeating a term never earns
      // extra points. Meaning and answer quality are reviewed separately.
      const coverage = n > 0 ? 1 : 0;
      return s + Math.max(1, t.domains) * coverage;
    }, 0),
    over = terms.filter((t) => phraseCount(body, t.term) > t.max).length;
  const h2 = headingsAtLevel(body, 2),
    sh = brief.subtopics.filter((t) =>
      h2.some((h) => has(h, t) && sectionHasExplanation(body, h)),
    ).length;
  const lengths = sortBy(
      (brief.competitorWordCounts ?? brief.competitorTexts.map(count)).filter(
        (n) => n > 0,
      ),
      (value) => value,
    ),
    lo = lengths.length
      ? lengths[Math.floor((lengths.length - 1) * 0.25)]
      : RULES.briefDepth.fallbackLow,
    hi = lengths.length
      ? lengths[Math.ceil((lengths.length - 1) * 0.75)]
      : RULES.briefDepth.fallbackHigh,
    n = count(body),
    depthWeight = RULES.briefDepth.weight,
    depth = n >= lo ? depthWeight : (depthWeight * n) / Math.max(1, lo),
    subWeight = RULES.briefSubtopics.weight;
  return [
    check(
      "term-coverage",
      "Important term coverage",
      terms.length + " brief terms weighted by competitor prevalence.",
      terms.length ? termRules.coverageWeight : 0,
      denom ? (termRules.coverageWeight * covered) / denom : 0,
    ),
    check(
      "term-ranges",
      "Terms within suggested ranges",
      over + " of " + terms.length + " terms exceed their range.",
      terms.length ? termRules.rangeWeight : 0,
      terms.length
        ? (termRules.rangeWeight * (terms.length - over)) / terms.length
        : 0,
    ),
    topicPlacement(d, body),
    check(
      "depth",
      "Draft depth",
      n +
        " words; top pages use " +
        lo +
        "–" +
        hi +
        " words (" +
        lengths.length +
        " pages). Cover the topic fully; length alone is not a goal.",
      depthWeight,
      depth,
    ),
    check(
      "subtopics",
      "Brief subtopics with explanations",
      sh + "/" + brief.subtopics.length + " subtopics covered.",
      brief.subtopics.length ? subWeight : 0,
      brief.subtopics.length ? (subWeight * sh) / brief.subtopics.length : 0,
    ),
    relatedSearchesCheck(body, brief),
    answerFormatCheck(ctx, brief),
  ];
}

export function aeo(
  d: ContentDraftInput,
  body: string,
  brief?: ContentBrief,
  siteDomain?: string,
): ScoreCheck[] {
  const ctx = buildContext(d, body, brief?.siteDomain ?? siteDomain),
    // Google: no ideal length and no need to chunk content for AI. The
    // checks only ask that the article opens with a real answer and answers
    // the questions its own headings ask.
    qheads = heads(body).filter((h) => h.includes("?") || h.includes("？")),
    questions = (brief?.questions ?? []).slice(
      0,
      RULES.briefQuestions.maxQuestions,
    ),
    answeredSections = questionSections(ctx.blocks).filter(
      (section) => section.answered,
    ).length,
    topic = ctx.topic,
    freshness = freshnessCheck(d),
    author = Boolean(d.authorId?.trim());
  const answered = questions.filter((q) => {
    const h = qheads.find((x) => has(x, q.replace(/[?？]$/u, "")));
    if (!h) return false;
    const answer =
      body.slice(body.indexOf(h) + h.length).split(/\n#{1,6}\s/u)[0] ?? "";
    return count(answer) >= 15;
  }).length;
  return [
    directAnswerCheck(ctx),
    questionSectionsCheck(ctx),
    check(
      "definition",
      "Explain the topic simply",
      topic && definesTopic(body, topic)
        ? "A sentence plainly says what the topic is."
        : "Say plainly what the topic is, e.g. “Teal is a deep blue-green shade.”",
      RULES.definition.weight,
      topic && definesTopic(body, topic) ? RULES.definition.weight : 0,
    ),
    factsCheck(ctx),
    sourceLinksCheck(ctx, "sources", RULES.sourceLinks.aeoWeight),
    entitiesCheck(ctx),
    questions.length
      ? check(
          "question-coverage",
          "Answer the questions people ask",
          answered +
            "/" +
            questions.length +
            " questions from the brief have a matching heading and answer.",
          RULES.briefQuestions.weight,
          (RULES.briefQuestions.weight * answered) / questions.length,
        )
      : check(
          "question-coverage",
          "Answer the questions people ask",
          "Not applicable yet: get a search brief to see the questions people ask.",
          0,
          0,
        ),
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
    aiOverviewCheck(body, brief),
    faqCheck(body, answeredSections),
    listTableCheck(
      ctx,
      "Add a list, steps or comparison table where it helps readers scan.",
    ),
    fillerCheck(ctx),
  ];
}

// A heading alone is not topic coverage. This measures presence of prose,
// not correctness: semantic review handles whether it answers the question.
function sectionHasExplanation(body: string, heading: string) {
  const section = body.split(/\n(?=#{1,6}\s)/u).find(
    (part) =>
      part
        .split("\n")[0]
        ?.replace(/^#+\s*/u, "")
        .trim() === heading,
  );
  return (
    count((section ?? "").split("\n").slice(1).join(" ")) >=
    RULES.briefSubtopics.minExplanationWords
  );
}
