import { SCORING_RULES } from "./scoring-config";
import { ENGLISH_FUNCTION_WORDS } from "./scoring-phrases";
import { parseBlocks, type Block } from "./scoring-blocks";
import { countWords, linkTargets, normalizeText, words } from "./scoring-text";
import type { ContentDraftInput } from "./scoring";
import { primaryTargetTopic } from "./target-topics";

const FUNCTION_WORDS = new Set<string>(ENGLISH_FUNCTION_WORDS);
const UNSPACED =
  /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Thai}\p{Script=Lao}\p{Script=Khmer}\p{Script=Myanmar}]/gu;

export type Language = {
  /** Latin script and enough English function words. */
  english: boolean;
  /** Mostly Latin letters (any Latin-script language). */
  latin: boolean;
  /** Words are separated by spaces, so word counts mean something. */
  spaced: boolean;
};

/** Script-based language detection; no list of words that are "not English". */
export function detectLanguage(text: string): Language {
  const letters = text.match(/\p{L}/gu)?.length ?? 0;
  if (!letters) return { english: false, latin: false, spaced: true };
  const rules = SCORING_RULES.language;
  const latinShare = (text.match(/\p{Script=Latin}/gu)?.length ?? 0) / letters;
  const unspacedShare = (text.match(UNSPACED)?.length ?? 0) / letters;
  const tokens = words(normalizeText(text));
  const functionShare =
    tokens.filter((token) => FUNCTION_WORDS.has(token)).length /
    Math.max(1, tokens.length);
  const latin = latinShare >= rules.minLatinShare;
  return {
    english: latin && functionShare >= rules.minFunctionWordShare,
    latin,
    spaced: unspacedShare < rules.maxUnspacedShare,
  };
}

/** Allowed length of a title or description, scaled for unspaced scripts. */
export function lengthRange(text: string, min: number, max: number) {
  const factor = detectLanguage(text).spaced
    ? 1
    : SCORING_RULES.language.unspacedLengthFactor;
  return { min: Math.ceil(min * factor), max: Math.floor(max * factor) };
}

export const charCount = (text: string) => Array.from(text.trim()).length;

const bareHost = (value: string) =>
  value.toLocaleLowerCase().replace(/^www\./u, "");

type LinkKind = "own" | "external" | "other";
/** Own page, outside source, or neither (anchor, mailto, tel...). */
function classifyLink(url: string, siteDomain?: string): LinkKind {
  const target = url.trim();
  if (!target || target.startsWith("#")) return "other";
  if (/^(?:mailto|tel|sms|javascript|data):/iu.test(target)) return "other";
  if (target.startsWith("/") && !target.startsWith("//")) return "own";
  if (!/^(?:[a-z][a-z\d+.-]*:|\/\/)/iu.test(target)) return "own";
  try {
    const parsed = new URL(
      target.startsWith("//") ? `https:${target}` : target,
    );
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:")
      return "other";
    if (!siteDomain) return "external";
    const own = bareHost(
      new URL(siteDomain.includes("://") ? siteDomain : `https://${siteDomain}`)
        .hostname,
    );
    const linked = bareHost(parsed.hostname);
    return linked === own || linked.endsWith(`.${own}`) ? "own" : "external";
  } catch {
    return "other";
  }
}

export type TextContext = {
  topic: string;
  title: string;
  blocks: Block[];
  /** Paragraphs and list items, as plain text. */
  prose: string[];
  /** Words in headings, paragraphs and list items. */
  wordCount: number;
  hasText: boolean;
  language: Language;
  ownLinks: number;
  externalLinks: number;
};

export function buildContext(
  d: ContentDraftInput,
  body: string,
  siteDomain?: string,
): TextContext {
  const blocks = parseBlocks(body);
  const prose = blocks.flatMap((block) =>
    block.kind === "paragraph"
      ? [block.text]
      : block.kind === "list"
        ? block.items
        : [],
  );
  const headingText = blocks.flatMap((block) =>
    block.kind === "heading" ? [block.text] : [],
  );
  const wordCount = countWords([...headingText, ...prose].join("\n"));
  const kinds = linkTargets(body).map((url) => classifyLink(url, siteDomain));
  return {
    // Several topics may be listed ("a, b"); checks score the first one.
    topic: primaryTargetTopic(d.targetKeyword),
    title: d.title.trim(),
    blocks,
    prose,
    wordCount,
    hasText: wordCount > 0,
    language: detectLanguage(prose.join("\n")),
    ownLinks: kinds.filter((kind) => kind === "own").length,
    externalLinks: kinds.filter((kind) => kind === "external").length,
  };
}
