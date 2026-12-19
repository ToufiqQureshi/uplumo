// Copied-text detection against the search brief's top pages: runs of 8
// meaningful words (stop words left out) that the draft shares with a page.

const words = (value: string) =>
  value.match(/[\p{L}\p{N}]+(?:['’-][\p{L}\p{N}]+)*/gu) ?? [];
const STOP_WORDS = new Set(
  "a an and are as at be by for from in into is it of on or that the this to with your our their you we how what why when where guide best learn use using".split(
    " ",
  ),
);
const RUN = 8;

/** Every run of 8 meaningful words in text, lowercased. */
export function shingles(text: string) {
  const tokens = words(text.toLocaleLowerCase().normalize("NFKC")).filter(
    (word) => !STOP_WORDS.has(word),
  );
  const result = new Set<string>();
  for (let index = 0; index <= tokens.length - RUN; index++) {
    result.add(tokens.slice(index, index + RUN).join(" "));
  }
  return result;
}

type CopiedPage = {
  url: string;
  title: string;
  domain: string;
  sentences: string[];
};

/**
 * The draft's sentences that also appear on a top page, page by page (most
 * copied first). Sentences shorter than one 8-word run cannot be judged.
 */
export function copiedFrom(
  body: string,
  pages: { url: string; title: string; text: string }[],
) {
  const sentences = body
    .split(/(?<=[.!?।])\s+|\n+/u)
    .map((sentence) => sentence.trim())
    .filter((sentence) => shingles(sentence).size > 0);
  const copied = new Set<string>();
  const result: CopiedPage[] = [];
  for (const page of pages) {
    const pageShingles = shingles(page.text);
    const matches = sentences.filter((sentence) =>
      [...shingles(sentence)].some((run) => pageShingles.has(run)),
    );
    if (matches.length === 0) continue;
    for (const sentence of matches) copied.add(sentence);
    let domain = page.url;
    try {
      domain = new URL(page.url).hostname.replace(/^www\./, "");
    } catch {
      // Keep the raw address.
    }
    result.push({
      url: page.url,
      title: page.title,
      domain,
      sentences: matches,
    });
  }
  result.sort((a, b) => b.sentences.length - a.sentences.length);
  return { checked: sentences.length, copied: copied.size, pages: result };
}
