import { describe, expect, it } from "vitest";
import { scoreContent, type ContentDraftInput } from "./scoring";
import { SCORING_RULES as R } from "./scoring-config";
import {
  base,
  earnedShare,
  find,
  para,
  sentence,
} from "./scoring-test-helpers";

const text = (length: number) =>
  `technical SEO ${"a".repeat(length)}`.slice(0, length);
const title = (length: number) =>
  `Technical SEO ${"a".repeat(length)}`.slice(0, length);
const ext = (n: number) =>
  Array.from(
    { length: n },
    (_, i) => `[Source ${i}](https://example.org/${i})`,
  ).join(" ");

describe("search description", () => {
  const d = {
    minChars: 70,
    maxChars: 160,
    hardMaxChars: 320,
    partial: 0.4,
    missingTopic: 0.6,
  };
  it.each([
    ["empty", "", 0],
    ["one under the minimum", text(d.minChars - 1), d.partial],
    ["exactly the minimum", text(d.minChars), 1],
    ["exactly the maximum", text(d.maxChars), 1],
    ["one over the maximum", text(d.maxChars + 1), d.partial],
    ["at the field limit", text(d.hardMaxChars), d.partial],
    ["beyond the field limit", text(d.hardMaxChars + 1), 0],
    ["right length without the topic", "b".repeat(100), d.missingTopic],
  ])("%s", (_name, metaDescription, share) => {
    expect(
      earnedShare(find("seo", "search-description", "x", { metaDescription })),
    ).toBe(share);
  });

  // Live QA: the meta "ok" lifted SEO from 79 to 91.
  it('no longer gives full points to "ok"', () => {
    const item = find("seo", "search-description", "x", {
      metaDescription: "ok",
    });
    expect(item.earned).toBeLessThan(item.weight);
    expect(item.detail).toContain("2 characters; aim for 70–160");
  });

  it("does not require the topic when none is set", () => {
    expect(
      find("seo", "search-description", "x", {
        targetKeyword: "",
        metaDescription: "b".repeat(100),
      }).passed,
    ).toBe(true);
  });

  it("halves the limits for a script without spaces", () => {
    const item = find("seo", "search-description", "x", {
      targetKeyword: "",
      metaDescription: "検索".repeat(40),
    });
    expect(item.passed).toBe(true);
    expect(item.detail).toContain("aim for 35–80");
  });
});

describe("title", () => {
  const t = { minChars: 20, maxChars: 65, partial: 0.5 };
  it.each([
    ["empty", "", 0],
    ["one under the minimum", title(t.minChars - 1), t.partial],
    ["exactly the minimum", title(t.minChars), 1],
    ["exactly the maximum", title(t.maxChars), 1],
    ["one over the maximum", title(t.maxChars + 1), t.partial],
    ["good length, no topic", "a".repeat(40), t.partial],
    ["short and no topic", "ab", 0],
  ])("%s", (_name, value, share) => {
    expect(earnedShare(find("seo", "title", "x", { title: value }))).toBe(
      share,
    );
  });
  it("shows the character count", () => {
    expect(find("seo", "title", "x", { title: "Short" }).detail).toContain(
      "5 characters; aim for 20–65",
    );
  });
});

describe("readable paragraphs", () => {
  const r = {
    maxAvgSentenceWords: 22,
    maxParagraphSentences: 5,
    maxParagraphWords: 120,
  };
  const run = (content: string) => find("seo", "readability", content);
  it("passes short sentences in short paragraphs", () => {
    const content = Array.from({ length: 4 }, () =>
      [sentence(10), sentence(10), sentence(10)].join(" "),
    ).join("\n\n");
    expect(run(content).passed).toBe(true);
  });
  it.each([
    ["average at the limit", r.maxAvgSentenceWords, true],
    ["average one word over", r.maxAvgSentenceWords + 1, false],
  ])("%s", (_name, size, passed) => {
    const content = [sentence(size), sentence(size), sentence(size)].join(" ");
    expect(run(content).passed).toBe(passed);
  });
  it("takes credit away for a paragraph of too many sentences", () => {
    const wall = Array.from({ length: r.maxParagraphSentences + 1 }, () =>
      sentence(5),
    ).join(" ");
    const item = run(`${wall}\n\n${sentence(10)} ${sentence(10)}`);
    expect(earnedShare(item)).toBe(0.75);
    expect(item.detail).toContain("1 paragraph is too long");
    expect(item.detail).toContain("split it");
  });
  it("accepts exactly the sentence limit per paragraph", () => {
    const content = Array.from({ length: r.maxParagraphSentences }, () =>
      sentence(5),
    ).join(" ");
    expect(run(content).passed).toBe(true);
  });
  it("flags a paragraph over the word limit even when sentences are short on average", () => {
    const shortParagraphs = Array.from({ length: 3 }, () =>
      Array.from({ length: 5 }, () => sentence(5)).join(" "),
    );
    const long = (words: number) =>
      [
        sentence(words / 4),
        sentence(words / 4),
        sentence(words / 4),
        sentence(words / 4),
      ].join(" ");
    expect(
      run([...shortParagraphs, long(r.maxParagraphWords)].join("\n\n")).passed,
    ).toBe(true);
    expect(
      run([...shortParagraphs, long(r.maxParagraphWords + 4)].join("\n\n"))
        .passed,
    ).toBe(false);
  });
  it("reports the average sentence and the long paragraph", () => {
    const wall = Array.from({ length: 6 }, () => sentence(30)).join(" ");
    const detail = run(wall).detail;
    expect(detail).toContain("Average sentence 30 words");
    expect(detail).toContain("longest 180 words");
  });
  it.each([
    [
      "Hinglish",
      "Technical SEO se website ko samajhna aasan hota hai, aur is guide mein hum crawlability ke steps dekhte hain. ".repeat(
        30,
      ),
    ],
    [
      "Hindi",
      "तकनीकी एसईओ वेबसाइट को खोज इंजनों के लिए आसान बनाता है। ".repeat(30),
    ],
    [
      "Japanese",
      "技術的なSEOは検索エンジンがサイトを理解しやすくする作業です。".repeat(
        20,
      ),
    ],
  ])("is not counted for %s", (_name, content) => {
    const item = run(content);
    expect(item.weight).toBe(0);
    expect(item.earned).toBe(0);
    expect(item.detail).toContain("Not counted");
  });
});

describe("filler and AI boilerplate", () => {
  const run = (content: string) => find("seo", "filler", content);
  const clean = (words: number) =>
    Array.from({ length: Math.ceil(words / 10) }, () => sentence(10)).join(" ");
  it("passes clean text and says so", () => {
    const item = run(clean(200));
    expect(item.passed).toBe(true);
    expect(item.detail).toContain("No stock filler");
  });
  it("scales linearly with hits per 1000 words", () => {
    // One hit in about 1000 words is one third of the way to zero.
    const item = run(`${clean(990)} Needless to say, it works.`);
    const share = earnedShare(item);
    expect(share).toBeGreaterThan(0.6);
    expect(share).toBeLessThan(0.7);
  });
  it("earns nothing at the zero point", () => {
    const hits = Array.from({ length: 3 }, () => "Needless to say.").join(" ");
    expect(run(`${hits} ${clean(1000 - 3 * 3)}`).earned).toBeCloseTo(0, 0);
    expect(run(hits).earned).toBe(0);
  });
  it("quotes up to three matched phrases", () => {
    const content =
      "Let's dive in. We delve into the ever-evolving landscape. It’s worth noting that cutting-edge tools help. " +
      clean(60);
    const detail = run(content).detail;
    const quoted = detail.match(/“[^”]+”/gu) ?? [];
    expect(quoted).toHaveLength(3);
    expect(detail).toContain("“let's dive in”");
  });
  it("matches curly apostrophes and any letter case", () => {
    expect(run(`IT’S IMPORTANT TO NOTE THAT ${clean(40)}`).detail).toContain(
      "1 stock phrase",
    );
  });
  it("matches whole phrases only", () => {
    expect(run(`A tapestry offers colour. ${clean(40)}`).passed).toBe(true);
    expect(run(`A tapestry of colour. ${clean(40)}`).passed).toBe(false);
  });
  it.each([
    ["Hindi", "यह एक उपयोगी लेख है जो हर पाठक के लिए लिखा गया है। ".repeat(10)],
    ["Japanese", "これは役に立つ記事です。delve into ".repeat(10)],
  ])("is not counted for %s", (_name, content) => {
    expect(run(content).weight).toBe(0);
  });
  it("applies to AI-answer mode too", () => {
    const item = find("aeo", "filler", `Let's dive in. ${clean(80)}`);
    expect(item.weight).toBe(R.filler.weight);
    expect(item.earned).toBeLessThan(item.weight);
  });
});

describe("sources and own-page links", () => {
  const thousand = (links: string) =>
    Array.from({ length: 100 }, () => sentence(10)).join(" ") + "\n\n" + links;
  it.each([
    ["no link", "", 0],
    ["one link in 1000 words", ext(1), 0.5],
    ["two links in 1000 words", ext(2), 1],
  ])("AI sources: %s", (_name, links, share) => {
    expect(earnedShare(find("aeo", "sources", thousand(links)))).toBe(share);
  });
  it("never counts own domain, anchors, mailto or images as sources", () => {
    const links =
      "[Home](https://www.uplumo.com/a) [Top](#top) [Mail](mailto:a@b.co) [Call](tel:123) ![Chart of results](https://cdn.example.org/a.png)";
    const item = find("aeo", "sources", links, {}, "uplumo.com");
    expect(item.earned).toBe(0);
    expect(item.detail).toContain("0 links to other sites");
  });
  it("counts relative links as your own pages and anchors as neither", () => {
    const item = find(
      "seo",
      "links-own",
      "See [pricing](/pricing), [docs](docs/start) and [top](#top).",
    );
    expect(item.detail).toContain("2 links to your own pages");
  });
  it("wants one own-page link per 400 words", () => {
    const own = `[a](/a)`;
    const content = (words: number, links: number) =>
      Array.from({ length: words / 10 }, () => sentence(10)).join(" ") +
      "\n\n" +
      Array.from({ length: links }, () => own).join(" ");
    expect(earnedShare(find("seo", "links-own", content(800, 1)))).toBe(0.5);
    expect(earnedShare(find("seo", "links-own", content(800, 2)))).toBe(1);
    expect(earnedShare(find("seo", "links-own", content(390, 0)))).toBe(0);
  });
  it("shows counts against the target", () => {
    expect(find("seo", "links-sources", thousand(ext(1))).detail).toContain(
      "1 link to other sites; aim for 2",
    );
  });
});

describe("clear sections", () => {
  const sectioned = (h2: number, words: number) =>
    Array.from(
      { length: h2 },
      (_, i) => `## Part ${i}\n${para(words / h2)}`,
    ).join("\n\n");
  const run = (content: string, over: Partial<ContentDraftInput> = {}) =>
    find("seo", "headings", content, over);
  it("is empty without headings", () => {
    expect(run(para(40)).earned).toBe(0);
  });
  it.each([
    ["one H2 in 300 words", sectioned(1, 300), 1],
    ["one H2 in 600 words", sectioned(1, 600), 0.5],
    ["two H2 in 600 words", sectioned(2, 600), 1],
    ["one H2 in 299 words", sectioned(1, 299), 1],
  ])("%s", (_name, content, share) => {
    expect(earnedShare(run(content))).toBe(share);
  });
  it("penalises a skipped level", () => {
    const item = run(`### Sub first\n${para(50)}\n\n## Then main\n${para(50)}`);
    expect(earnedShare(item)).toBe(0.75);
    expect(item.detail).toContain("skips a level");
  });
  it("penalises a second H1 when the title field is set, not otherwise", () => {
    const content = `# Same again\n${para(40)}\n\n## Part\n${para(40)}`;
    const withTitle = run(content);
    expect(earnedShare(withTitle)).toBe(0.75);
    expect(withTitle.detail).toContain("already the H1");
    expect(earnedShare(run(content, { title: "" }))).toBe(1);
  });
  it("accepts H4 under H3 under H2", () => {
    expect(
      run(`## A\n${para(30)}\n\n### B\n${para(30)}\n\n#### C\n${para(30)}`)
        .passed,
    ).toBe(true);
  });
});

describe("scannable format", () => {
  it.each(["seo", "aeo"] as const)(
    "says what was found, not the advice, when it passes (%s)",
    (mode) => {
      const item = find(mode, "list-table", "- one\n- two\n\nSome text.");
      expect(item.passed).toBe(true);
      expect(item.detail).toBe("Found 1 list with 2 items.");
    },
  );
  it("recognises a table", () => {
    expect(
      find("seo", "list-table", "| a | b |\n| - | - |\n| 1 | 2 |").detail,
    ).toBe("Found 1 table.");
  });
  it("gives advice when missing", () => {
    expect(find("seo", "list-table", para(40)).detail).toContain("Add a list");
  });
});

describe("weights and scaling", () => {
  const total = (mode: "seo" | "aeo", content: string) =>
    scoreContent(mode, {
      ...base,
      content,
    }).checks.reduce((sum, item) => sum + item.weight, 0);
  const english = `${para(40)}\n\n![A detailed chart of crawl results](https://cdn.example.org/a.png)`;
  it("totals 100 for SEO when every check applies", () => {
    expect(total("seo", english)).toBe(100);
  });
  it("totals 100 for AI answers without a brief", () => {
    expect(total("aeo", english)).toBe(100);
  });
  it("drops English-only checks from the total for a non-English draft", () => {
    const hindi =
      "तकनीकी एसईओ वेबसाइट को खोज इंजनों के लिए आसान बनाता है। ".repeat(4);
    expect(total("seo", hindi)).toBe(
      100 - R.readability.weight - R.filler.weight - R.altText.weight,
    );
    expect(
      scoreContent("seo", { ...base, content: hindi }).score,
    ).toBeGreaterThan(0);
  });
  it("scores an empty draft 0 in both modes", () => {
    const empty = { ...base, title: "", targetKeyword: "" };
    expect(scoreContent("seo", empty).score).toBe(0);
    expect(scoreContent("aeo", empty).score).toBe(0);
  });
  it("never throws on the largest allowed body", () => {
    const content = `${sentence(12)} `.repeat(12_500).slice(0, 150_000);
    expect(() => scoreContent("aeo", { ...base, content })).not.toThrow();
    expect(() => scoreContent("seo", { ...base, content })).not.toThrow();
  });
  it("keeps the 100-word cap and stuffing block unchanged", () => {
    const short = scoreContent("seo", { ...base, content: para(40) });
    expect(short.cappedAt).toBe(30);
    expect(short.blocksPublish).toBe(false);
  });
});
