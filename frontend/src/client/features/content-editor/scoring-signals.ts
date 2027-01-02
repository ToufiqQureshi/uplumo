import { makeScoreCheck as check, type ScoreCheck } from "./scoring-utils";
import {
  countWords as count,
  indexText,
  mentionsTopic,
  normalizeText,
  phraseCount,
  topicWords,
} from "./scoring-text";
import { sectionText, type Block } from "./article-document";
import { isQuestionHeading } from "./scoring-answer-checks";
import type { ContentDraftInput } from "./scoring";
import { SCORING_RULES as RULES } from "./scoring-config";
import { charCount, lengthRange, type TextContext } from "./scoring-context";

// Signals from helpful-content guidance: freshness, a written search
// description, a plain definition and a real FAQ.

// freshnessRule: the "Show freshness" check passes only when the draft has
// a reviewed date less than 12 months old. The source of truth is the
// draft's reviewed date, not a guessed date in the text.

export function freshnessCheck(
  d: ContentDraftInput,
  now: Date = new Date(),
): { passed: boolean; message: string; weight: number } {
  const weight = RULES.freshness.weight;
  if (!d.lastReviewedAt?.trim()) {
    return {
      passed: false,
      message:
        'Publish tab → "Mark as reviewed today" after you check the facts.',
      weight,
    };
  }
  if (!freshWithinTwelveMonths(d.lastReviewedAt, now)) {
    return {
      passed: false,
      message:
        d.lastReviewedAt > calendarDay(now)
          ? "The review date is in the future; mark it reviewed on the day you check the facts."
          : "The last review is more than 12 months old; mark it reviewed after checking the facts.",
      weight,
    };
  }
  return {
    passed: true,
    message: "Reviewed within the last 12 months.",
    weight,
  };
}

/** A date as YYYY-MM-DD in the writer's own calendar, not UTC: just after
 *  midnight in Mumbai, UTC still says yesterday. */
export const calendarDay = (date: Date) =>
  [date.getFullYear(), date.getMonth() + 1, date.getDate()]
    .map((part) => String(part).padStart(2, "0"))
    .join("-");

// A review stays fresh through the same day of the next year. Impossible
// dates (30 February) and future dates are never fresh.
export function freshWithinTwelveMonths(reviewed: string, now: Date): boolean {
  const parsed = new Date(`${reviewed}T00:00:00Z`);
  if (
    Number.isNaN(parsed.getTime()) ||
    parsed.toISOString().slice(0, 10) !== reviewed
  )
    return false;
  const today = calendarDay(now);
  const lastFreshDay = `${Number(reviewed.slice(0, 4)) + 1}${reviewed.slice(4)}`;
  return reviewed <= today && today <= lastFreshDay;
}
export function searchDescriptionCheck(
  d: ContentDraftInput,
  topic: string,
): ScoreCheck {
  const rule = RULES.searchDescription;
  const text = d.metaDescription.trim();
  const length = charCount(text);
  if (!length)
    return check(
      "search-description",
      "Search description",
      `Open “How it looks on Google” and write one or two sentences of ${rule.minChars}–${rule.maxChars} characters.`,
      rule.weight,
      0,
    );
  const { min, max } = lengthRange(text, rule.minChars, rule.maxChars);
  const hardMax = Math.floor(rule.hardMaxChars * (max / rule.maxChars));
  const lengthOk = length >= min && length <= max;
  const topicOk = !topic || mentionsTopic(text, topic);
  const credit = lengthOk
    ? topicOk
      ? 1
      : rule.missingTopic
    : length <= hardMax
      ? rule.partial
      : 0;
  const notes = [
    lengthOk
      ? `${length} characters (aim for ${min}–${max}).`
      : `${length} characters; aim for ${min}–${max} so Google is less likely to cut or replace it.`,
  ];
  if (topic)
    notes.push(
      topicOk
        ? "It names the topic."
        : `It does not name the topic “${topic}”.`,
    );
  notes.push("Google may still choose its own snippet.");
  return check(
    "search-description",
    "Search description",
    notes.join(" "),
    rule.weight,
    rule.weight * credit,
  );
}

// A definition sentence: the topic or one of its words, then "is", "means"
// or a Hindi/Hinglish equivalent, near the start of the sentence.
const DEFINES =
  /\b(?:is|are|means|refers to|stands for)\b|\b(?:hota hai|hoti hai|hote hain|matlab|yaani)\b|(?:होता है|होती है|मतलब)/iu;
function definesTopic(ctx: TextContext) {
  const wanted = topicWords(ctx.topic);
  if (!wanted.length) return false;
  return ctx.sentences.some((sentence) => {
    // A question ("What is teal?") asks; it does not define.
    if (/[?？؟]\s*$/u.test(sentence) || !DEFINES.test(sentence)) return false;
    // The sentence must start with the topic: "Teal is…", not
    // "Crawlability and indexing are … technical SEO tasks".
    const opening = indexText(sentence).tokens.slice(0, wanted.length + 1);
    return (
      phraseCount(opening.join(" "), ctx.topic) > 0 ||
      wanted.some((word) => opening.slice(0, 2).includes(word))
    );
  });
}

export function definitionCheck(ctx: TextContext): ScoreCheck {
  const id = "definition",
    label = "Explain the topic simply",
    weight = RULES.definition.weight;
  if (definesTopic(ctx))
    return check(
      id,
      label,
      "A sentence plainly says what the topic is.",
      weight,
      weight,
    );
  // Definitions are found by English, Hindi and Hinglish wording.
  if (ctx.hasText && !ctx.language.english)
    return check(
      id,
      label,
      "Not counted for this language: a definition is only recognised in English and Hindi wording.",
      0,
      0,
    );
  return check(
    id,
    label,
    ctx.topic
      ? `Say plainly what the topic is, in a sentence that starts “${ctx.topic} is…”.`
      : "Add a target topic, then say plainly what it is.",
    weight,
    0,
  );
}

// "FAQ", "FAQs", "Frequently asked questions (FAQ)", "Payroll FAQs" and "FAQs
// about payroll". The server builds the FAQ structured data from the same
// titles (isFAQTitle in backend/internal/sitepublish/schema.go).
const FAQ_TITLE =
  /^(?:.*\s)?(?:faqs?|frequently asked questions)(?:\s*\(faqs?\))?(?:\s+(?:about|on|for)\s.*)?\s*:?$/u;
// The template text the FAQ block inserts; it must not earn FAQ points.
const FAQ_TEMPLATE = /^question people ask\??$/u;
function realFaq(blocks: Block[]) {
  const start = blocks.findIndex(
    (block) =>
      block.kind === "heading" &&
      (block.level === 2 || block.level === 3) &&
      FAQ_TITLE.test(normalizeText(block.text)),
  );
  if (start < 0) return false;
  return blocks.some(
    (block, index) =>
      index > start &&
      block.kind === "heading" &&
      block.level >= 2 &&
      block.level <= 4 &&
      isQuestionHeading(block.text) &&
      !FAQ_TEMPLATE.test(normalizeText(block.text)) &&
      count(sectionText(blocks, index)) >= RULES.faq.minAnswerWords,
  );
}

/** FAQ check: a real FAQ block, or enough answered question headings instead. */
export function faqCheck(
  blocks: Block[],
  answeredSections: number,
): ScoreCheck {
  const rule = RULES.faq;
  const faq = realFaq(blocks);
  const instead = answeredSections >= rule.answeredSectionsInstead;
  return check(
    "faq",
    "FAQ section",
    faq
      ? "An FAQ section with a real question and answer."
      : instead
        ? `${answeredSections} question headings are answered directly, so a separate FAQ is not needed.`
        : `No FAQ with real answers, and ${answeredSections} answered question ${answeredSections === 1 ? "heading" : "headings"} (${rule.answeredSectionsInstead} replace an FAQ). Google rarely shows FAQ rich results now, so this is a small check.`,
    rule.weight,
    faq || instead ? rule.weight : 0,
  );
}
