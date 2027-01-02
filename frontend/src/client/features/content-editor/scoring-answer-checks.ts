import { SCORING_RULES as RULES } from "./scoring-config";
import { ENTITY_STOP_WORDS, QUESTION_WORDS } from "./scoring-phrases";
import { sentences, type Block } from "./article-document";
import { languageGate, plural } from "./scoring-check-helpers";
import type { TextContext } from "./scoring-context";
import {
  countWords as count,
  mentionsTopic,
  normalizeText,
  words,
} from "./scoring-text";
import { makeScoreCheck as check, type ScoreCheck } from "./scoring-utils";

const QUESTION_START = new Set<string>(QUESTION_WORDS);
// Latin, Chinese/Japanese and Arabic question marks.
const endsAsQuestion = (text: string) => /[?？؟]\s*$/u.test(text);
export function isQuestionHeading(text: string) {
  if (endsAsQuestion(text)) return true;
  // "1. What is…": a number in front does not change the question.
  const first = words(normalizeText(text)).find((w) => !/^\p{Nd}+$/u.test(w));
  return Boolean(first && QUESTION_START.has(first));
}

export function directAnswerCheck(ctx: TextContext): ScoreCheck {
  const rule = RULES.directAnswer;
  const label = "Direct answer";
  const gate = languageGate(ctx, "direct-answer", label, rule.weight, "spaced");
  if (gate) return gate;
  const first = ctx.blocks.find((block) => block.kind === "paragraph");
  if (first?.kind !== "paragraph")
    return check(
      "direct-answer",
      label,
      "No opening paragraph yet. Start with a short answer to the reader's question.",
      rule.weight,
      0,
    );
  const length = count(first.text);
  const lengthOk = length >= rule.minWords && length <= rule.maxWords;
  const question = endsAsQuestion(first.text);
  const naming = !ctx.topic || mentionsTopic(first.text, ctx.topic);
  const notes = [
    lengthOk
      ? `Opening answer has ${plural(length, "word")} (aim for ${rule.minWords}–${rule.maxWords}).`
      : `Opening answer has ${plural(length, "word")}; aim for ${rule.minWords}–${rule.maxWords} so it can be quoted on its own.`,
  ];
  if (question)
    notes.push("It ends with a question; state the answer instead.");
  if (!naming) notes.push(`It does not name the topic “${ctx.topic}”.`);
  if (lengthOk && !question && naming)
    notes.push(
      "It reads as a statement" + (ctx.topic ? " that names the topic." : "."),
    );
  const credit = !lengthOk || question ? 0 : naming ? 1 : rule.missingTopic;
  return check(
    "direct-answer",
    label,
    notes.join(" "),
    rule.weight,
    rule.weight * credit,
  );
}

type QuestionSection = {
  heading: string;
  words: number;
  answered: boolean;
};
export function questionSections(blocks: Block[]): QuestionSection[] {
  const rule = RULES.questionSections;
  return blocks.flatMap((block, index) => {
    if (
      block.kind !== "heading" ||
      block.level < 2 ||
      block.level > 3 ||
      !isQuestionHeading(block.text)
    )
      return [];
    const next = blocks[index + 1];
    const length = next?.kind === "paragraph" ? count(next.text) : 0;
    return [
      {
        heading: block.text,
        words: length,
        answered:
          length >= rule.minAnswerWords && length <= rule.maxAnswerWords,
      },
    ];
  });
}

export function questionSectionsCheck(ctx: TextContext): ScoreCheck {
  const rule = RULES.questionSections;
  const label = "Question-led sections";
  const gate = languageGate(
    ctx,
    "question-sections",
    label,
    rule.weight,
    "spaced",
  );
  if (gate) return gate;
  const found = questionSections(ctx.blocks);
  const answered = found.filter((section) => section.answered).length;
  if (!found.length)
    return check(
      "question-sections",
      label,
      `No question headings found. Add H2 or H3 headings phrased as questions, each followed by a ${rule.minAnswerWords}–${rule.maxAnswerWords} word answer.`,
      rule.weight,
      0,
    );
  const missing = found.filter((section) => !section.answered).slice(0, 2);
  const detail =
    `${answered} of ${plural(found.length, "question heading")} ${found.length === 1 ? "has" : "have"} a ${rule.minAnswerWords}–${rule.maxAnswerWords} word answer right under ${found.length === 1 ? "it" : "them"} (aim for ${rule.target}).` +
    (missing.length
      ? ` Needs a better answer: ${missing.map((s) => `“${s.heading}” (${plural(s.words, "word")})`).join(", ")}.`
      : "");
  return check(
    "question-sections",
    label,
    detail,
    rule.weight,
    rule.weight * Math.min(1, answered / rule.target),
  );
}

export function factsCheck(ctx: TextContext): ScoreCheck {
  const rule = RULES.facts;
  const label = "Specific facts";
  if (!ctx.hasText)
    return check("facts", label, "No article text yet.", rule.weight, 0);
  const facts = ctx.sentences.filter((s) => /\p{Nd}/u.test(s)).length;
  const needed = Math.max(
    1,
    Math.floor(ctx.wordCount / rule.wordsPerBlock) * rule.perBlock,
  );
  return check(
    "facts",
    label,
    facts >= needed
      ? `${plural(facts, "sentence")} with a number, date or measurement (aim for ${needed}).`
      : `${plural(facts, "sentence")} with a number, date or measurement; aim for ${needed} (${rule.perBlock} per ${rule.wordsPerBlock} words). Specific facts are what AI answers quote.`,
    rule.weight,
    (rule.weight * Math.min(facts, needed)) / needed,
  );
}

const STOP = new Set<string>(ENTITY_STOP_WORDS);
const isCapitalised = (token: string) =>
  /^\p{Lu}/u.test(token) &&
  /^\p{Script=Latin}/u.test(token) &&
  !STOP.has(token.toLocaleLowerCase());

/** Adds the names in one sentence to `found`. Punctuation such as a comma
 *  ends a run: "Search Console, Ahrefs" names two tools, not one. */
function addSentenceNames(sentence: string, found: Set<string>) {
  const tokens =
    sentence.match(
      /[\p{L}\p{M}\p{N}][\p{L}\p{M}\p{N}&.'’-]*|[,;:()[\]/|"“”]/gu,
    ) ?? [];
  let run: string[] = [];
  let start = 0;
  let index = 0;
  const end = () => {
    if (run.length >= 2 || (run.length === 1 && start > 0))
      found.add(run.join(" ").toLocaleLowerCase());
    run = [];
  };
  for (const raw of tokens) {
    if (!/^[\p{L}\p{M}\p{N}]/u.test(raw)) {
      end();
      continue;
    }
    const token = raw.replace(/[.'’-]+$/u, "");
    if (isCapitalised(token)) {
      if (!run.length) start = index;
      run.push(token);
    } else end();
    index++;
  }
  end();
}

/** Distinct names: a capitalised word mid-sentence, or two or more in a row. */
export function countEntities(prose: string[]) {
  const found = new Set<string>();
  for (const passage of prose) {
    for (const sentence of sentences(passage))
      addSentenceNames(sentence, found);
  }
  return found.size;
}

export function entitiesCheck(ctx: TextContext): ScoreCheck {
  const rule = RULES.entities;
  const label = "Name things clearly";
  if (!ctx.hasText)
    return check("entities", label, "No article text yet.", rule.weight, 0);
  if (!ctx.language.latin)
    return check(
      "entities",
      label,
      "Not counted for this language: names are found by capital letters, which this script does not use.",
      0,
      0,
    );
  const found = countEntities(ctx.prose);
  return check(
    "entities",
    label,
    found >= rule.minCount
      ? `${plural(found, "distinct name")} of people, places, brands or products found (aim for ${rule.minCount}).`
      : `${plural(found, "distinct name")} of people, places, brands or products found; aim for ${rule.minCount}. Name the specific tool, place or organisation instead of saying “it”.`,
    rule.weight,
    (rule.weight * Math.min(found, rule.minCount)) / rule.minCount,
  );
}
