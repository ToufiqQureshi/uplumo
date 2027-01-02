import type { Definition, ListItem, Nodes, Root, RootContent } from "mdast";
import remarkGfm from "remark-gfm";
import remarkParse from "remark-parse";
import { unified } from "unified";
import { indexText, type TextIndex } from "./scoring-text";

// Every check reads the draft through this one parse, made by the same
// Markdown parser that renders the preview. Code, link targets, image
// addresses and raw HTML are not text a reader sees, so they never count.
export type Block =
  | { kind: "heading"; level: number; text: string }
  | { kind: "paragraph"; text: string }
  | { kind: "list"; items: string[] }
  | { kind: "table"; text: string }
  | { kind: "other" };

export type ArticleDocument = {
  blocks: Block[];
  /** Link targets, without images. */
  links: string[];
  /** The alt text of each image. */
  imageAlts: string[];
  /** Everything a reader sees, one block per line. */
  text: TextIndex;
};

const processor = unified().use(remarkParse).use(remarkGfm);

/** A bare address ("https://…", "www.…", an email) is not phrase text. */
const showsItsAddress = (text: string, url: string) =>
  url.endsWith(text) &&
  (/^(?:https?:\/\/|www\.)/iu.test(text) || url.startsWith("mailto:"));

function rawText(node: Nodes): string {
  switch (node.type) {
    case "text":
    case "inlineCode":
      return node.value;
    case "break":
      return " ";
    case "link": {
      const text = node.children.map(rawText).join("");
      return showsItsAddress(text, node.url) ? " " : text;
    }
    default:
      return "children" in node ? node.children.map(rawText).join("") : "";
  }
}
const visibleText = (node: Nodes) => rawText(node).replace(/\s+/gu, " ").trim();

/** The item's own text, then the items of any list inside it. */
function listItems(item: ListItem): string[] {
  const own: string[] = [];
  const nested: string[] = [];
  for (const child of item.children) {
    if (child.type === "list")
      nested.push(...child.children.flatMap(listItems));
    else own.push(visibleText(child));
  }
  return [own.filter(Boolean).join(" "), ...nested].filter(Boolean);
}

function toBlocks(node: RootContent): Block[] {
  switch (node.type) {
    case "heading":
      return [{ kind: "heading", level: node.depth, text: visibleText(node) }];
    case "paragraph": {
      const text = visibleText(node);
      return [text ? { kind: "paragraph", text } : { kind: "other" }];
    }
    case "list":
      return [{ kind: "list", items: node.children.flatMap(listItems) }];
    case "table":
      return [
        {
          kind: "table",
          text: node.children
            .flatMap((row) => row.children.map(visibleText))
            .filter(Boolean)
            .join("\n"),
        },
      ];
    case "blockquote":
    case "footnoteDefinition":
      return node.children.flatMap(toBlocks);
    case "definition":
      return [];
    default:
      return [{ kind: "other" }];
  }
}

export const blockText = (block: Block) =>
  block.kind === "other"
    ? ""
    : block.kind === "list"
      ? block.items.join("\n")
      : block.text;

function parse(body: string): ArticleDocument {
  const root: Root = processor.parse(body);
  const definitions = new Map<string, Definition>();
  const links: Array<{ url: string } | { ref: string }> = [];
  const imageAlts: string[] = [];
  const visit = (node: Nodes) => {
    if (node.type === "definition" && !definitions.has(node.identifier))
      definitions.set(node.identifier, node);
    else if (node.type === "link") links.push({ url: node.url });
    else if (node.type === "linkReference")
      links.push({ ref: node.identifier });
    else if (node.type === "image" || node.type === "imageReference")
      imageAlts.push(node.alt ?? "");
    if ("children" in node) node.children.forEach(visit);
  };
  visit(root);
  const blocks = root.children.flatMap(toBlocks);
  return {
    blocks,
    links: links.flatMap((link) => {
      const url = "url" in link ? link.url : definitions.get(link.ref)?.url;
      return url ? [url] : [];
    }),
    imageAlts,
    text: indexText(blocks.map(blockText).filter(Boolean).join("\n")),
  };
}

// The SEO score, the AI-answer score, the brief and the outline all read the
// same draft after each edit, so the last parse is kept.
let last: { body: string; document: ArticleDocument } | undefined;
export function parseArticle(body: string): ArticleDocument {
  if (last?.body !== body) last = { body, document: parse(body) };
  return last.document;
}

/** Text under a heading, sub-sections included, up to the next heading of
 *  the same or a higher level. Headings themselves are left out. */
export function sectionText(blocks: Block[], headingIndex: number) {
  const heading = blocks[headingIndex];
  if (heading?.kind !== "heading") return "";
  const text: string[] = [];
  for (const block of blocks.slice(headingIndex + 1)) {
    if (block.kind === "heading") {
      if (block.level <= heading.level) break;
    } else text.push(blockText(block));
  }
  return text.join("\n");
}

const sentenceSegmenter = new Intl.Segmenter("en", {
  granularity: "sentence",
});
/** Sentences of a plain-text passage, in any script. */
export const sentences = (text: string) =>
  Array.from(sentenceSegmenter.segment(text), (part) =>
    part.segment.trim(),
  ).filter(Boolean);
