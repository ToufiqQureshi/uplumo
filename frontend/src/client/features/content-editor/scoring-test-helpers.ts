import { scoreContent, type ContentDraftInput } from "./scoring";
import { countWords } from "./scoring-text";

// Each rule is tested at its exact thresholds, with Unicode and empty input.
// "filler(n)" is n English function-heavy words so drafts count as English.
const FILLER = ["the", "pages", "and", "users", "of", "site"];
export const filler = (n: number) =>
  Array.from({ length: Math.max(0, n) }, (_, i) => FILLER[i % 6]).join(" ");
/** A paragraph of exactly n words that starts with the lead. */
export const para = (n: number, lead = "Technical SEO") =>
  `${lead} ${filler(n - countWords(lead))}.`;
/** A sentence of exactly n words. */
export const sentence = (n: number) => `The ${filler(n - 1)}.`;

export const base: ContentDraftInput = {
  title: "Technical SEO guide for site owners",
  targetKeyword: "technical SEO",
  slug: "technical-seo-guide",
  metaDescription: "",
  content: "",
};
export const find = (
  mode: "seo" | "aeo",
  id: string,
  content: string,
  over: Partial<ContentDraftInput> = {},
  siteDomain?: string,
) => {
  const item = scoreContent(
    mode,
    { ...base, content, ...over },
    undefined,
    siteDomain,
  ).checks.find((check) => check.id === id);
  if (!item) throw new Error(`no check ${id}`);
  return item;
};
export const earnedShare = (item: { earned: number; weight: number }) =>
  Math.round((item.earned / item.weight) * 1000) / 1000;
