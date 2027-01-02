import { parseArticle } from "./article-document";

type OutlineItem = { level: number; text: string };

/**
 * H1-H3 headings in document order. The Nth item is the Nth h1-h3 in the
 * visual editor, which is how the outline scrolls to it.
 */
export const outlineOf = (content: string): OutlineItem[] =>
  parseArticle(content).blocks.flatMap((block) =>
    block.kind === "heading" && block.level <= 3
      ? [{ level: block.level, text: block.text }]
      : [],
  );
