import { sortBy } from "remeda";
import { SCORING_RULES as RULES } from "./scoring-config";
import { AI_BOILERPLATE_PHRASES, FILLER_PHRASES } from "./scoring-phrases";
import { sentences, type Block } from "./article-document";
import { languageGate, plural, round1 } from "./scoring-check-helpers";
import { charCount, lengthRange, type TextContext } from "./scoring-context";
import {
  countWords as count,
  mentionsTopic,
  normalizeText,
  words,
} from "./scoring-text";
import { makeScoreCheck as check, type ScoreCheck } from "./scoring-utils";
import type { ContentDraftInput } from "./scoring";

export function titleCheck(d: ContentDraftInput, ctx: TextContext): ScoreCheck {
  const rule = RULES.title;
  const title = d.title.trim();
  if (!title)
    return check(
      "title",
      "Page title",
      `Write a title of ${rule.minChars}–${rule.maxChars} characters that names the topic.`,
      rule.weight,
      0,
    );
  const { min, max } = lengthRange(title, rule.minChars, rule.maxChars);
  const length = charCount(title);
  const lengthOk = length >= min && length <= max;
  const topicOk = !ctx.topic || mentionsTopic(title, ctx.topic);
  const credit =
    lengthOk && topicOk ? 1 : lengthOk || topicOk ? rule.partial : 0;
  const parts = [
    lengthOk
      ? `Title has ${length} characters (aim for ${min}–${max}).`
      : `Title has ${length} characters; aim for ${min}–${max} so it is clear and not cut short.`,
  ];
  if (ctx.topic)
    parts.push(
      topicOk
        ? "It names the topic."
        : `It does not name the topic “${ctx.topic}”.`,
    );
  return check(
    "title",
    "Page title",
    parts.join(" "),
    rule.weight,
    rule.weight * credit,
  );
}

export function headingsCheck(
  d: ContentDraftInput,
  ctx: TextContext,
): ScoreCheck {
  const rule = RULES.headings;
  const heads = ctx.blocks.filter(
    (block): block is Extract<Block, { kind: "heading" }> =>
      block.kind === "heading",
  );
  if (!heads.length)
    return check(
      "headings",
      "Clear sections",
      "No headings yet. Break the article into sections with H2 headings.",
      rule.weight,
      0,
    );
  const h2 = heads.filter((head) => head.level === 2).length;
  const needed = Math.max(1, Math.floor(ctx.wordCount / rule.wordsPerH2));
  let previous = 1;
  let skipped = false;
  for (const head of heads) {
    if (head.level >= 3 && head.level > previous + 1) skipped = true;
    previous = head.level;
  }
  const bodyH1 =
    Boolean(d.title.trim()) && heads.some((head) => head.level === 1);
  const problems = [skipped, bodyH1].filter(Boolean).length;
  const credit = Math.max(
    0,
    Math.min(1, h2 / needed) * (1 - rule.problemPenalty * problems),
  );
  const notes = [
    `${plural(h2, "H2 section")} for ${plural(ctx.wordCount, "word")}; aim for ${needed} or more (about 1 per ${rule.wordsPerH2} words).`,
  ];
  if (skipped)
    notes.push(
      "A heading skips a level (for example H3 straight after the title); use H2 first.",
    );
  if (bodyH1)
    notes.push(
      "The title field is already the H1; use H2 for sections, not another H1.",
    );
  if (!skipped && !bodyH1 && h2 >= needed)
    notes.push("Heading levels are in order.");
  return check(
    "headings",
    "Clear sections",
    notes.join(" "),
    rule.weight,
    rule.weight * credit,
  );
}

export const isList = (
  block: Block,
): block is Extract<Block, { kind: "list" }> =>
  block.kind === "list" && block.items.length >= RULES.listTable.minItems;

export function listTableCheck(ctx: TextContext, hint: string): ScoreCheck {
  const lists = ctx.blocks.filter(isList);
  const items = lists.reduce((total, list) => total + list.items.length, 0);
  const tables = ctx.blocks.filter((block) => block.kind === "table").length;
  const found: string[] = [];
  if (lists.length)
    found.push(`${plural(lists.length, "list")} with ${plural(items, "item")}`);
  if (tables) found.push(plural(tables, "table"));
  return check(
    "list-table",
    "Scannable format",
    found.length ? `Found ${found.join(" and ")}.` : hint,
    RULES.listTable.weight,
    found.length ? RULES.listTable.weight : 0,
  );
}

const linkTarget = (total: number, perLink: number) =>
  Math.max(1, Math.floor(total / perLink));

export function ownLinksCheck(ctx: TextContext): ScoreCheck {
  const rule = RULES.ownLinks;
  const needed = linkTarget(ctx.wordCount, rule.wordsPerLink);
  const have = ctx.ownLinks;
  return check(
    "links-own",
    "Links to your own pages",
    have >= needed
      ? `${plural(have, "link")} to your own pages (aim for ${needed}).`
      : `${plural(have, "link")} to your own pages; aim for ${needed} (1 per ${rule.wordsPerLink} words). Anchor links and images do not count.`,
    rule.weight,
    (rule.weight * Math.min(have, needed)) / needed,
  );
}

export function sourceLinksCheck(
  ctx: TextContext,
  id: "links-sources" | "sources",
  weight: number,
): ScoreCheck {
  const needed = linkTarget(ctx.wordCount, RULES.sourceLinks.wordsPerLink);
  const have = ctx.externalLinks;
  const label = id === "sources" ? "Source links present" : "Links to sources";
  return check(
    id,
    label,
    have >= needed
      ? `${plural(have, "link")} to other sites (aim for ${needed}). Relevance and factual support still need editorial review.`
      : `${plural(have, "link")} to other sites; aim for ${needed} (1 per ${RULES.sourceLinks.wordsPerLink} words). Link a reliable source for facts readers may check. Your own pages and images do not count.`,
    weight,
    (weight * Math.min(have, needed)) / needed,
  );
}

export function readabilityCheck(ctx: TextContext): ScoreCheck {
  const rule = RULES.readability;
  const gate = languageGate(
    ctx,
    "readability",
    "Readable paragraphs",
    rule.weight,
    "english",
  );
  if (gate) return gate;
  const paragraphs = ctx.blocks.flatMap((block) =>
    block.kind === "paragraph" ? [block.text] : [],
  );
  const all = ctx.sentences;
  if (!all.length)
    return check(
      "readability",
      "Readable paragraphs",
      "No sentences to measure yet.",
      rule.weight,
      0,
    );
  const average =
    all.reduce((total, sentence) => total + count(sentence), 0) / all.length;
  const tooLong = paragraphs.filter(
    (text) =>
      count(text) > rule.maxParagraphWords ||
      sentences(text).length > rule.maxParagraphSentences,
  );
  const sentenceCredit = Math.min(
    1,
    rule.maxAvgSentenceWords / Math.max(1, average),
  );
  const paragraphCredit = paragraphs.length
    ? 1 - tooLong.length / paragraphs.length
    : 1;
  const credit =
    rule.sentenceShare * sentenceCredit +
    (1 - rule.sentenceShare) * paragraphCredit;
  const notes = [
    average <= rule.maxAvgSentenceWords
      ? `Average sentence ${round1(average)} words (limit ${rule.maxAvgSentenceWords}).`
      : `Average sentence ${round1(average)} words; aim for ${rule.maxAvgSentenceWords} or fewer. Shorten long sentences.`,
  ];
  if (tooLong.length) {
    const longest = Math.max(...tooLong.map(count));
    notes.push(
      `${plural(tooLong.length, "paragraph")} ${tooLong.length === 1 ? "is" : "are"} too long (longest ${plural(longest, "word")}; keep each under ${rule.maxParagraphWords} words and ${rule.maxParagraphSentences} sentences) — split ${tooLong.length === 1 ? "it" : "them"}.`,
    );
  } else if (paragraphs.length) {
    notes.push("No paragraph is too long.");
  }
  return check(
    "readability",
    "Readable paragraphs",
    notes.join(" "),
    rule.weight,
    rule.weight * credit,
  );
}

const phraseMatcher = (phrases: readonly string[]) =>
  new RegExp(
    "(?<![\\p{L}\\p{M}\\p{N}])(?:" +
      sortBy([...phrases], [(phrase) => phrase.length, "desc"])
        .map((phrase) =>
          words(phrase)
            .map((part) => part.replace(/[.*+?^${}()|[\]\\]/gu, "\\$&"))
            .join("[\\s\\p{P}]+"),
        )
        .join("|") +
      ")(?![\\p{L}\\p{M}\\p{N}])",
    "giu",
  );
const FILLER_MATCHER = phraseMatcher(FILLER_PHRASES);
const BOILERPLATE_MATCHER = phraseMatcher(AI_BOILERPLATE_PHRASES);

export function fillerCheck(ctx: TextContext): ScoreCheck {
  const rule = RULES.filler;
  const label = "No filler or AI boilerplate";
  const gate = languageGate(ctx, "filler", label, rule.weight, "english");
  if (gate) return gate;
  const text = normalizeText(
    [
      ...ctx.blocks.flatMap((b) => (b.kind === "heading" ? [b.text] : [])),
      ...ctx.prose,
    ].join("\n"),
  ).replace(/[‘’]/gu, "'");
  const hits = [
    ...text.matchAll(FILLER_MATCHER),
    ...text.matchAll(BOILERPLATE_MATCHER),
  ].map((match) => match[0].replace(/\s+/gu, " ").trim());
  if (!hits.length)
    return check(
      "filler",
      label,
      "No stock filler or AI-style phrases found.",
      rule.weight,
      rule.weight,
    );
  const perThousand = (hits.length * 1000) / Math.max(1, ctx.wordCount);
  const listed = [...new Set(hits)]
    .slice(0, rule.maxListed)
    .map((hit) => `“${hit}”`)
    .join(", ");
  return check(
    "filler",
    label,
    `${plural(hits.length, "stock phrase")} found (${round1(perThousand)} per 1000 words; ${rule.zeroAtPerThousand} or more earns nothing): ${listed}. Say it plainly or cut it.`,
    rule.weight,
    rule.weight * Math.max(0, 1 - perThousand / rule.zeroAtPerThousand),
  );
}
