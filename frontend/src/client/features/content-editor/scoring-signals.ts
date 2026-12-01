import { makeScoreCheck as check, type ScoreCheck } from "./scoring-utils";
import {
  containsPhrase as has,
  countWords as count,
  mentionsTopic,
  normalizeText as norm,
  topicWords,
  words,
} from "./scoring-text";
import type { ContentDraftInput } from "./scoring";
import { SCORING_RULES as RULES } from "./scoring-config";
import { charCount, lengthRange } from "./scoring-context";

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
        "The last review is more than 12 months old; mark it reviewed after checking the facts.",
      weight,
    };
  }
  return {
    passed: true,
    message: "Reviewed within the last 12 months.",
    weight,
  };
}

// freshWithinTwelveMonths compares calendar months: the review stays fresh
// through the same day of the twelfth month, and a day after expires.
export function freshWithinTwelveMonths(reviewed: string, now: Date): boolean {
  const parsed = new Date(`${reviewed}T00:00:00Z`);
  if (
    Number.isNaN(parsed.getTime()) ||
    parsed.toISOString().slice(0, 10) !== reviewed ||
    parsed.getTime() > now.getTime()
  )
    return false;
  const ageMonths =
    (now.getUTCFullYear() - parsed.getUTCFullYear()) * 12 +
    (now.getUTCMonth() - parsed.getUTCMonth());
  if (ageMonths < 12) return true;
  if (ageMonths > 12) return false;
  // Exactly 12 months: fresh until the same calendar day passes.
  return parsed.getUTCDate() >= now.getUTCDate();
}
export function searchDescriptionCheck(
  d: ContentDraftInput,
  topic = d.targetKeyword.trim(),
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
export function definesTopic(body: string, topic: string) {
  const wanted = topicWords(topic);
  if (!wanted.length) return false;
  return (
    body
      .split(/(?<=[.!?।])\s+|\n+/u)
      // A heading or a question ("What is teal?") asks; it does not define.
      .filter(
        (sentence) => !/^\s*#/u.test(sentence) && !/[?？]\s*$/u.test(sentence),
      )
      .some((sentence) => {
        // The sentence must start with the topic: "Teal is…", not
        // "Crawlability and indexing are … technical SEO tasks".
        const opening = words(norm(sentence)).slice(0, wanted.length + 1);
        return (
          (has(opening.join(" "), topic) ||
            wanted.some((word) => opening.slice(0, 2).includes(word))) &&
          DEFINES.test(sentence)
        );
      })
  );
}

// The template text the FAQ block inserts; it must not earn FAQ points.
const FAQ_TEMPLATE = /^question people ask\??$/iu;
function realFaq(body: string) {
  const normalizedHeadings = body.replace(
    /^(#{2,6}\s+)(.+)$/gmu,
    (_line, prefix: string, heading: string) =>
      prefix + heading.replace(/(?:\*\*|__|~~|`)/gu, ""),
  );
  const start = normalizedHeadings.search(
    /^#{2,3}\s+(?:faq|frequently asked questions)\b/imu,
  );
  if (start < 0) return false;
  const sections = normalizedHeadings
    .slice(start)
    .split(/\n(?=#{2,4}\s)/u)
    .slice(1);
  return sections.some((section) => {
    const [heading = "", ...rest] = section.split("\n");
    const question = heading.replace(/^#+\s*/u, "").trim();
    return (
      /[?？]$/u.test(question) &&
      !FAQ_TEMPLATE.test(question) &&
      count(rest.join(" ")) >= 8
    );
  });
}

/** FAQ check: a real FAQ block, or enough answered question headings instead. */
export function faqCheck(body: string, answeredSections: number): ScoreCheck {
  const rule = RULES.faq;
  const faq = realFaq(body);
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
