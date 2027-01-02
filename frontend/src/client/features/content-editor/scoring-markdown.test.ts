import { describe, expect, it } from "vitest";
import { articleWordCount } from "./editor-display";
import { outlineOf } from "./outline";
import {
  scoreContent,
  type ContentBrief,
  type ContentDraftInput,
} from "./scoring";
import { makeScoreCheck, scoreOf } from "./scoring-utils";
import { freshWithinTwelveMonths } from "./scoring-signals";
import {
  base,
  earnedShare,
  find,
  para,
  sentence,
} from "./scoring-test-helpers";

// Each case is a bug found in the 2 Jan 2027 audit: the checks read the
// Markdown source with regular expressions, so they scored code, addresses
// and syntax the reader never sees and missed valid Markdown.

const withBrief = (
  mode: "seo" | "aeo",
  id: string,
  content: string,
  over: Partial<ContentBrief>,
  draft: Partial<ContentDraftInput> = {},
) => {
  const item = scoreContent(
    mode,
    { ...base, ...draft, content },
    {
      collectedAt: "2027-01-02",
      terms: [],
      subtopics: [],
      questions: [],
      competitorTexts: [],
      ...over,
    },
  ).checks.find((check) => check.id === id);
  if (!item) throw new Error(`no check ${id}`);
  return item;
};
const term = (name: string, max = 2) => ({
  term: name,
  min: 1,
  max,
  domains: 3,
});

describe("only text the reader sees is scored", () => {
  it("ignores headings, links and topics inside code", () => {
    const code = `${para(30, "Crawling")}\n\n\`\`\`md\n## technical SEO\n[docs](https://example.org)\n\`\`\``;
    expect(find("seo", "topic-placement", code).detail).toContain(
      "Missing in: opening, a subheading, search description",
    );
    expect(find("aeo", "sources", code).earned).toBe(0);
    expect(find("seo", "headings", code).earned).toBe(0);
  });
  it("does not find a topic or a brief term in a link address or alt text", () => {
    const content =
      "See [this page](https://example.org/technical-seo).\n\n![technical SEO chart](/a.png)";
    expect(find("seo", "topic-placement", content).detail).toContain("opening");
    expect(
      withBrief("seo", "term-coverage", content, {
        terms: [term("technical seo")],
      }).earned,
    ).toBe(0);
  });
  it("counts an opening H1 that repeats the title as the title, as publishing does", () => {
    const body = `## Part\n${para(40)}`;
    expect(find("seo", "headings", `# ${base.title}\n\n${body}`).passed).toBe(
      true,
    );
    expect(find("seo", "headings", `# Another title\n\n${body}`).passed).toBe(
      false,
    );
  });
});

it("shows one word count: the toolbar's equals the score's", () => {
  const draft = { ...base, content: `# ${base.title}\n\n## Part\n${para(40)}` };
  expect(articleWordCount(draft)).toBe(41);
  expect(find("seo", "headings", draft.content).detail).toContain("41 words");
});

describe("valid Markdown is understood", () => {
  it.each([
    ["a reference link", "[docs][1]\n\n[1]: https://example.org/a"],
    ["an autolink", "<https://example.org/a>"],
    ["a bare address", "https://example.org/a"],
    ["a linked image", "[![A chart](/a.png)](https://example.org/a)"],
    ["brackets in the address", "[wiki](https://example.org/A_(b))"],
  ])("counts %s as one source", (_name, link) => {
    const item = find("aeo", "sources", `${para(30)}\n\n${link}`);
    expect(item.passed).toBe(true);
    expect(item.detail).toContain("1 link to other sites");
  });
  it("counts links to one page once", () => {
    const text = Array.from({ length: 100 }, () => sentence(10)).join(" ");
    const links =
      "[a](https://example.org/a) [b](https://example.org/a#part) [c](https://example.org/a)";
    expect(earnedShare(find("aeo", "sources", `${text}\n\n${links}`))).toBe(
      0.5,
    );
  });
  it("sees underlined headings and tables without outer pipes", () => {
    expect(find("seo", "headings", `Part one\n---\n\n${para(40)}`).passed).toBe(
      true,
    );
    expect(find("seo", "list-table", "a | b\n--- | ---\n1 | 2").passed).toBe(
      true,
    );
  });
  it("does not call one bullet point a list", () => {
    expect(find("seo", "list-table", "- only one").passed).toBe(false);
    expect(find("seo", "list-table", "- one\n- two").passed).toBe(true);
  });
  it.each([
    ["![A chart of crawl results](/a.png)", 1],
    ["[![A chart of crawl results](/a.png)](/b)", 1],
    ["![Screenshot_20270102.png](/a.png)", 0],
    ["![検索結果の図](/a.png)", 1],
    ["![chart](/a.png)", 0],
  ])("alt text %s", (image, share) => {
    expect(earnedShare(find("seo", "alt-text", `Text.\n\n${image}`))).toBe(
      share,
    );
  });
  it("shows outline headings without their Markdown, in editor order", () => {
    expect(outlineOf("## **Bold** [link](/a)\n\nSecond\n---\n\n##\n")).toEqual([
      { level: 2, text: "Bold link" },
      { level: 2, text: "Second" },
      { level: 2, text: "" },
    ]);
  });
});

describe("questions", () => {
  it.each([
    ["numbered headings", "1. What is it", "2. How does it work"],
    ["Arabic question marks", "ما هو السيو؟", "كيف يعمل؟"],
  ])("recognises %s", (_name, a, b) => {
    const content = `## ${a}\n${para(30)}\n\n## ${b}\n${para(30)}`;
    expect(find("aeo", "question-sections", content).passed).toBe(true);
  });
  const ask = (question: string, content: string) =>
    withBrief("aeo", "question-coverage", content, { questions: [question] })
      .passed;
  it("matches a brief question to a heading that asks the same", () => {
    const question = "How do I improve crawlability?";
    expect(ask(question, `## How to improve crawlability\n${para(30)}`)).toBe(
      true,
    );
    expect(ask(question, `## Why improve crawlability\n${para(30)}`)).toBe(
      false,
    );
    expect(ask(question, `## How to improve crawlability\nSoon.`)).toBe(false);
  });
  it("finds the answer below the heading, wherever else the question appears", () => {
    const question = "What is crawl budget?";
    expect(
      ask(
        question,
        `We cover What is crawl budget? below.\n\n## Next\nNo.\n\n## What is crawl budget?\n${para(30)}`,
      ),
    ).toBe(true);
    expect(ask(question, `## ${question}\n\n### In short\n${para(30)}`)).toBe(
      true,
    );
    expect(
      ask(question, `## ${question}\n\n## Something else\n${para(30)}`),
    ).toBe(false);
  });
});

describe("search brief checks", () => {
  it("credits a subtopic whose text sits in sub-sections or under an H3", () => {
    const run = (content: string) =>
      withBrief("seo", "subtopics", content, { subtopics: ["crawl budget"] })
        .passed;
    expect(run(`## Crawl budget\n\n### Basics\n${para(30)}`)).toBe(true);
    expect(run(`## More\n\n### Crawl budgets\n${para(30)}`)).toBe(true);
    expect(run(`\`\`\`\n## Crawl budget\n${para(30)}\n\`\`\``)).toBe(false);
  });
  it("names what is missing or overused, so the writer can act", () => {
    const content = `Sitemap sitemap sitemap. ${para(20)}`;
    const brief = {
      terms: [term("sitemap"), term("crawl budget")],
      subtopics: ["log files"],
      questions: ["What is a sitemap?"],
    };
    expect(withBrief("seo", "term-coverage", content, brief).detail).toContain(
      "1/2 terms the top pages share are in the draft. Missing: crawl budget.",
    );
    expect(withBrief("seo", "term-ranges", content, brief).detail).toContain(
      "Overused: sitemap.",
    );
    expect(withBrief("seo", "subtopics", content, brief).detail).toContain(
      "Not yet: log files.",
    );
    expect(
      withBrief("aeo", "question-coverage", content, brief).detail,
    ).toContain("Not yet: What is a sitemap?");
  });
  it("gives an empty article no points for staying within term ranges", () => {
    expect(
      withBrief("seo", "term-ranges", "", { terms: [term("sitemap")] }).earned,
    ).toBe(0);
  });
  it("does not invent a length for top pages it could not read", () => {
    expect(withBrief("seo", "depth", para(40), {}).detail).not.toContain(
      "top pages",
    );
  });
});

describe("languages and word forms", () => {
  it("accepts a plural for a singular topic, but not another word", () => {
    const names = (targetKeyword: string, title: string) =>
      find("seo", "title", "x", { targetKeyword, title }).passed;
    expect(names("running shoe", "The best running shoes for you")).toBe(true);
    expect(names("shoe", "The best shoes for your first race")).toBe(true);
    expect(names("bus tour", "A list of busy tours in the city")).toBe(false);
  });
  const japanese =
    "技術的SEOは検索エンジンがサイトを理解しやすくする作業です。";
  it("finds a topic in a script without spaces and does not call a long article short", () => {
    const draft = {
      title: "技術的SEOの完全ガイド",
      targetKeyword: "技術的SEO",
      metaDescription: japanese,
    };
    const content = `${japanese}${"ページの内容を整理して読みやすくします。".repeat(15)}\n\n## 技術的SEOの手順\n\n${japanese}`;
    expect(find("seo", "topic-placement", content, draft).passed).toBe(true);
    const long = scoreContent("seo", { ...base, ...draft, content });
    expect(long.cappedAt).toBeUndefined();
    expect(
      scoreContent("seo", { ...base, ...draft, content: japanese }).cappedAt,
    ).toBe(30);
  });
  it("needs the characters of an unspaced topic together", () => {
    expect(
      find("seo", "title", "x", {
        targetKeyword: "検索 対策",
        title: "索引を検証する策と対応の方法をまとめた記事",
      }).passed,
    ).toBe(false);
  });
  it("does not fail a definition in a language it cannot read", () => {
    const item = find(
      "aeo",
      "definition",
      "El SEO técnico es el trabajo que ayuda a los buscadores a leer tu sitio.",
      { targetKeyword: "SEO técnico" },
    );
    expect(item.weight).toBe(0);
    expect(item.detail).toContain("Not counted");
  });
  it("names the writer's own topic in the definition tip", () => {
    expect(
      find("aeo", "definition", sentence(20), {
        targetKeyword: "payroll software",
      }).detail,
    ).toContain("“payroll software is…”");
  });
  it("splits sentences the way each script ends them", () => {
    expect(
      find("aeo", "facts", "यह २०२६ में बना। इसमें ५ चरण हैं।").detail,
    ).toContain("2 sentences");
    expect(
      find("aeo", "facts", "2026年に変わりました。5つの手順です。").detail,
    ).toContain("2 sentences");
  });
});

describe("the score itself", () => {
  it("shows 100 only when every check passes", () => {
    const pass = makeScoreCheck("a", "a", "", 99, 99);
    const nearly = makeScoreCheck("b", "b", "", 1, 0.9);
    expect(scoreOf([pass, nearly])).toBe(99);
    expect(scoreOf([pass])).toBe(100);
  });
  it("rounds once, at the end", () => {
    // 2.4 of 5 is 48%; rounding the points first made it 40%.
    expect(scoreOf([makeScoreCheck("a", "a", "", 5, 2.4)])).toBe(48);
  });
});

describe("review date", () => {
  it("is today in the writer's calendar, even when UTC says yesterday", () => {
    const justAfterMidnight = new Date(2027, 0, 2, 0, 30);
    expect(freshWithinTwelveMonths("2027-01-02", justAfterMidnight)).toBe(true);
    expect(freshWithinTwelveMonths("2027-01-03", justAfterMidnight)).toBe(
      false,
    );
  });
});
