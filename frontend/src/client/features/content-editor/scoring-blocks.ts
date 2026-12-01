// Splits a Markdown draft into the blocks the checks reason about, so no
// rule has to re-parse the text with its own regular expression.
export type Block =
  | { kind: "heading"; level: number; text: string }
  | { kind: "paragraph"; text: string }
  | { kind: "list"; items: string[] }
  | { kind: "table" }
  | { kind: "other" };

const HEADING = /^(#{1,6})\s+(.+?)\s*$/u;
const LIST_ITEM = /^(\s*)(?:[-*+]|\d+[.)])\s+(.*)$/u;
const TABLE_ROW = /^\s*\|.*\|\s*$/u;
const FENCE = /^\s*(?:```|~~~)/u;
const RULE = /^\s*(?:[-*_]\s*){3,}$/u;
const IMAGE_ONLY = /^\s*!\[[^\]]*\]\([^)]*\)\s*$/u;

/** Visible text of a Markdown snippet: no link targets, images or markers. */
function stripMarkdown(value: string) {
  return value
    .replace(/!\[[^\]]*\]\([^)]*\)/gu, " ")
    .replace(/\[([^\]]*)\]\([^)]*\)/gu, "$1")
    .replace(/<https?:[^>]*>/gu, " ")
    .replace(/https?:\/\/\S+/gu, " ")
    .replace(/(?:\*\*|__|~~|`)/gu, "")
    .replace(/\*/gu, "")
    .replace(/(?<![\p{L}\p{N}])_|_(?![\p{L}\p{N}])/gu, "")
    .replace(/\s+/gu, " ")
    .trim();
}

export function parseBlocks(body: string): Block[] {
  const blocks: Block[] = [];
  let paragraph: string[] = [];
  let list: string[] | null = null;
  let fenced = false;
  const pushOther = (kind: "table" | "other") => {
    if (blocks.at(-1)?.kind !== kind) blocks.push({ kind });
  };
  const flush = () => {
    const text = stripMarkdown(paragraph.join(" "));
    if (text) blocks.push({ kind: "paragraph", text });
    paragraph = [];
    if (list) {
      blocks.push({ kind: "list", items: list.filter(Boolean) });
      list = null;
    }
  };
  for (const raw of body.split("\n")) {
    const line = raw.trimEnd();
    if (FENCE.test(line)) {
      flush();
      if (!fenced) pushOther("other");
      fenced = !fenced;
      continue;
    }
    if (fenced) continue;
    if (!line.trim()) {
      flush();
      continue;
    }
    const heading = HEADING.exec(line.trim());
    if (heading) {
      flush();
      blocks.push({
        kind: "heading",
        level: heading[1].length,
        text: stripMarkdown(heading[2]),
      });
      continue;
    }
    const item = LIST_ITEM.exec(line);
    if (item) {
      if (paragraph.length) flush();
      list ??= [];
      list.push(stripMarkdown(item[2]));
      continue;
    }
    if (list && /^\s+\S/u.test(line)) {
      // An indented line continues the previous list item.
      list[list.length - 1] = stripMarkdown(
        `${list[list.length - 1]} ${line.trim()}`,
      );
      continue;
    }
    if (TABLE_ROW.test(line)) {
      flush();
      pushOther("table");
    } else if (
      RULE.test(line) ||
      IMAGE_ONLY.test(line) ||
      /^\s*[>]/u.test(line) ||
      /^\s*</u.test(line)
    ) {
      flush();
      pushOther("other");
    } else {
      if (list) flush();
      paragraph.push(line.trim());
    }
  }
  flush();
  return blocks;
}

/** Sentences of a plain-text passage, split after . ! ? and similar marks. */
export const sentences = (text: string) =>
  text
    .split(/(?<=[.!?…])\s+/u)
    .map((part) => part.trim())
    .filter(Boolean);
