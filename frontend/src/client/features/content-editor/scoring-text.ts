// The word rules every check, the search brief and the copied-text check
// share. The server's stuffing gate counts the same way
// (backend/internal/contenteditor/words.go); both read the cases in
// backend/internal/sitepublish/testdata/stuffing.json.

// Scripts written without spaces. "ー" lengthens a katakana vowel but belongs
// to no single script.
const UNSPACED =
  "\\p{Script=Han}\\p{Script=Hiragana}\\p{Script=Katakana}ー\\p{Script=Thai}\\p{Script=Lao}\\p{Script=Khmer}\\p{Script=Myanmar}";
export const UNSPACED_CHARACTER = new RegExp(`[${UNSPACED}]`, "gu");
// Marks (\p{M}) keep Devanagari and other vowel signs inside their word.
const LETTER = "[\\p{L}\\p{M}\\p{N}]";
const SPACED_WORD = `(?:(?![${UNSPACED}])${LETTER})+`;
const TOKEN = new RegExp(`[${UNSPACED}]|${SPACED_WORD}`, "gu");
const TOPIC_PART = new RegExp(`[${UNSPACED}]+|${SPACED_WORD}`, "gu");

export const words = (value: string) =>
  value.match(/[\p{L}\p{M}\p{N}]+(?:['’-][\p{L}\p{M}\p{N}]+)*/gu) ?? [];
export const normalizeText = (value: string) =>
  value.normalize("NFKC").toLowerCase();

/** Words in a text. In scripts without spaces two characters count as one
 *  word, which is close to their average word length. */
export const countWords = (value: string) => {
  const unspaced = value.match(UNSPACED_CHARACTER)?.length ?? 0;
  const spaced = unspaced ? value.replace(UNSPACED_CHARACTER, " ") : value;
  return words(spaced).length + Math.ceil(unspaced / 2);
};

/** The text up to and including its first n words, counted as above. */
export function firstWords(value: string, n: number) {
  let seen = 0;
  for (const match of value.matchAll(TOKEN)) {
    seen += match[0].search(UNSPACED_CHARACTER) < 0 ? 1 : 0.5;
    if (seen >= n) return value.slice(0, match.index + match[0].length);
  }
  return value;
}

// "shoe" and "shoes" name the same thing. Only a plain final "s" is folded;
// words like "business", "status" and "analysis" keep theirs.
const singular = (token: string) =>
  /^\p{Script=Latin}{3,}s$/u.test(token) && !/(?:ss|us|is)$/u.test(token)
    ? token.slice(0, -1)
    : token;

/** A text split into words once, so many phrases can be looked up in it. */
export type TextIndex = {
  value: string;
  tokens: string[];
  singulars: string[];
  known: Set<string>;
};
export function indexText(value: string): TextIndex {
  const tokens = normalizeText(value).match(TOKEN) ?? [];
  const singulars = tokens.map(singular);
  return { value, tokens, singulars, known: new Set(singulars) };
}
type Searchable = string | TextIndex;
const indexed = (text: Searchable) =>
  typeof text === "string" ? indexText(text) : text;

function countRuns(tokens: string[], phrase: string[]) {
  if (!phrase.length) return 0;
  let count = 0;
  for (let at = tokens.indexOf(phrase[0]); at >= 0; ) {
    const found = phrase.every(
      (token, offset) => tokens[at + offset] === token,
    );
    if (found) count++;
    at = tokens.indexOf(phrase[0], at + (found ? phrase.length : 1));
  }
  return count;
}

/** Uses of an exact phrase; case, punctuation and hyphens do not matter. */
export const phraseCount = (text: Searchable, phrase: string) =>
  countRuns(indexed(text).tokens, normalizeText(phrase).match(TOKEN) ?? []);

const containsPhrase = (text: TextIndex, phrase: string) =>
  countRuns(
    text.singulars,
    (normalizeText(phrase).match(TOKEN) ?? []).map(singular),
  ) > 0;

const STOP_WORDS = new Set(
  "a an and are as at be by can did do does for from how i in into is it me my of on or the to what why with you your".split(
    " ",
  ),
);
/** The words of a topic that carry meaning, for close-variant matches. */
export const topicWords = (topic: string) =>
  (normalizeText(topic).match(TOPIC_PART) ?? []).filter(
    (word) => !STOP_WORDS.has(word),
  );

// A part in a script without spaces must appear as written.
const hasPart = (text: TextIndex, part: string) =>
  text.known.has(singular(part)) ||
  (part.search(UNSPACED_CHARACTER) >= 0 &&
    countRuns(text.tokens, Array.from(part)) > 0);

/**
 * True when text names the topic: the phrase, or every meaningful word of it
 * in any order ("ethnic wear in teal green"), singular or plural. Writers
 * should not have to repeat an exact keyword to earn placement points; Google
 * matches meaning, and forcing the exact phrase pushes keyword stuffing.
 */
export function mentionsTopic(text: Searchable, topic: string) {
  const index = indexed(text);
  if (containsPhrase(index, topic)) return true;
  const wanted = topicWords(topic);
  return wanted.length > 1 && wanted.every((word) => hasPart(index, word));
}

// Words that may differ between a question and the heading that answers it
// ("How do I improve crawlability?" and "How to improve crawlability").
// The question word itself must match: "what" and "why" ask different things.
const QUESTION_GLUE = new Set(
  "a an are can did do does i in is me my of on our should the to we you your".split(
    " ",
  ),
);
export function asksQuestion(heading: string, question: string) {
  const index = indexText(heading);
  if (containsPhrase(index, question)) return true;
  const wanted = (normalizeText(question).match(TOPIC_PART) ?? []).filter(
    (word) => !QUESTION_GLUE.has(word),
  );
  return wanted.length > 1 && wanted.every((word) => hasPart(index, word));
}
