import { SCORING_RULES } from "./scoring-config";
import { ENGLISH_FUNCTION_WORDS } from "./scoring-phrases";
import {
  blockText,
  parseArticle,
  sentences,
  type ArticleDocument,
  type Block,
} from "./article-document";
import {
  countWords,
  indexText,
  normalizeText,
  UNSPACED_CHARACTER,
  words,
  type TextIndex,
} from "./scoring-text";
import type { ContentDraftInput } from "./scoring";
import { primaryTargetTopic } from "./target-topics";

const FUNCTION_WORDS = new Set<string>(ENGLISH_FUNCTION_WORDS);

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
  const unspacedShare = (text.match(UNSPACED_CHARACTER)?.length ?? 0) / letters;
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

/** Alt text that describes the image: long enough, and not its file name. */
export const describesImage = (alt: string) =>
  charCount(alt) >= lengthRange(alt, SCORING_RULES.altText.minChars, 0).min &&
  !/^\S+\.(?:avif|gif|jpe?g|png|svg|webp)$/iu.test(alt.trim());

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

/** The address without its #section: two links to one page are one source. */
const pageOf = (url: string) => url.trim().replace(/#.*$/u, "");

export type TextContext = {
  topic: string;
  blocks: Block[];
  /** Paragraphs and list items, as plain text. */
  prose: string[];
  /** The sentences of the prose. */
  sentences: string[];
  /** All text a reader sees, tables included. */
  text: TextIndex;
  /** Words in that text. */
  wordCount: number;
  hasText: boolean;
  language: Language;
  /** Distinct pages linked to. */
  ownLinks: number;
  externalLinks: number;
  imageAlts: string[];
};

const comparable = (value: string) =>
  value.trim().replace(/\s+/gu, " ").toLowerCase();

/**
 * The article without an opening H1 that repeats the title: the title field
 * is the page's H1, so the preview and the published page leave it out
 * (withoutDuplicateTitleHeading in ArticlePreview.tsx).
 */
export function articleOf(
  d: Pick<ContentDraftInput, "title" | "content">,
): ArticleDocument {
  const document = parseArticle(d.content);
  const at = document.blocks.findIndex((block) => block.kind !== "other");
  const first = document.blocks[at];
  if (
    first?.kind !== "heading" ||
    first.level !== 1 ||
    comparable(first.text) !== comparable(d.title)
  )
    return document;
  const blocks = document.blocks.filter((_, index) => index !== at);
  return {
    ...document,
    blocks,
    text: indexText(blocks.map(blockText).filter(Boolean).join("\n")),
  };
}

export function buildContext(
  d: ContentDraftInput,
  siteDomain?: string,
): TextContext {
  const document = articleOf(d);
  const prose = document.blocks.flatMap((block) =>
    block.kind === "paragraph"
      ? [block.text]
      : block.kind === "list"
        ? block.items
        : [],
  );
  const wordCount = countWords(document.text.value);
  const kinds = [...new Set(document.links.map(pageOf))].map((url) =>
    classifyLink(url, siteDomain),
  );
  return {
    // Several topics may be listed ("a, b"); checks score the first one.
    topic: primaryTargetTopic(d.targetKeyword),
    blocks: document.blocks,
    prose,
    sentences: prose.flatMap(sentences),
    text: document.text,
    wordCount,
    hasText: wordCount > 0,
    language: detectLanguage(prose.join("\n")),
    ownLinks: kinds.filter((kind) => kind === "own").length,
    externalLinks: kinds.filter((kind) => kind === "external").length,
    imageAlts: document.imageAlts,
  };
}
