import { describe, expect, it } from "vitest";
import { SCORING_RULES as R } from "./scoring-config";
import { detectLanguage } from "./scoring-context";
import { countEntities } from "./scoring-answer-checks";
import {
  earnedShare,
  filler,
  find,
  para,
  sentence,
} from "./scoring-test-helpers";

describe("language detection", () => {
  it.each([
    [
      "English with the word me",
      "Please send me the guide and tell me how the audit works for the site.",
      true,
    ],
    [
      "Latin-script Hinglish",
      "Technical SEO se website ko search engines ke liye samajhna aasan hota hai. Is guide mein hum crawlability aur indexing dekhte hain.",
      false,
    ],
    [
      "Devanagari Hindi",
      "तकनीकी एसईओ वेबसाइट को खोज इंजनों के लिए आसान बनाता है।",
      false,
    ],
    [
      "Japanese",
      "技術的なSEOは検索エンジンがサイトを理解しやすくする作業です。",
      false,
    ],
    ["empty", "", false],
  ])("detects %s", (_name, text, english) => {
    expect(detectLanguage(text).english).toBe(english);
  });
  it("treats text that is under 90% Latin letters as not Latin", () => {
    const latin = "the pages and the users of the site ".repeat(10);
    expect(detectLanguage(latin).english).toBe(true);
    expect(
      detectLanguage(
        latin + "ありがとうございますありがとうございます".repeat(4),
      ).english,
    ).toBe(false);
  });
  it("marks Japanese as unspaced and Hindi as spaced", () => {
    expect(
      detectLanguage("検索エンジンのための技術的な作業です。").spaced,
    ).toBe(false);
    expect(detectLanguage("तकनीकी एसईओ क्या है").spaced).toBe(true);
  });
});

describe("direct answer", () => {
  // Literal thresholds on purpose: a changed config value must fail here.
  const w = {
    minWords: 15,
    maxWords: 90,
    weight: R.directAnswer.weight,
    missingTopic: 0.5,
  };
  it.each([
    ["one under the minimum", para(w.minWords - 1), 0],
    ["exactly the minimum", para(w.minWords), 1],
    ["exactly the maximum", para(w.maxWords), 1],
    ["one over the maximum", para(w.maxWords + 1), 0],
    ["a question", `Technical SEO ${filler(20)}?`, 0],
    ["right length but no topic", para(30, "Crawling"), w.missingTopic],
  ])("%s", (_name, opening, share) => {
    const item = find(
      "aeo",
      "direct-answer",
      `${opening}\n\n## Next\n${para(25)}`,
    );
    expect(earnedShare(item)).toBe(share);
  });

  // Live QA: a perfect 24-word answer scored 0/15.
  it("accepts the 24-word answer from the QA session and explains it", () => {
    const item = find(
      "aeo",
      "direct-answer",
      "Technical SEO is the work that helps search engines crawl, render and index your pages. It covers site speed, crawlability, sitemaps and structured data.",
    );
    expect(item.passed).toBe(true);
    expect(item.detail).toMatch(/24 words \(aim for 15–90\)/);
  });

  it("states the word count and what is missing when it fails", () => {
    const item = find("aeo", "direct-answer", para(12, "Crawling"));
    expect(item.detail).toContain("12 words; aim for 15–90");
    expect(item.detail).toContain("does not name the topic");
  });

  it("works for a Devanagari answer", () => {
    const item = find(
      "aeo",
      "direct-answer",
      "तकनीकी एसईओ वह काम है जो खोज इंजनों को आपके पेज पढ़ने, समझने और सूचीबद्ध करने में मदद करता है। इसमें साइट की गति, क्रॉल करने की क्षमता, साइटमैप और संरचित डेटा शामिल हैं।",
      { targetKeyword: "तकनीकी एसईओ" },
    );
    expect(item.passed).toBe(true);
  });

  it("is not counted for a script without spaces", () => {
    const item = find(
      "aeo",
      "direct-answer",
      "技術的なSEOは検索エンジンがサイトを理解しやすくする作業です。ページの速度やサイトマップを整えます。",
    );
    expect(item.weight).toBe(0);
    expect(item.detail).toContain("Not counted");
  });

  it("asks for text when the body is empty", () => {
    const item = find("aeo", "direct-answer", "");
    expect(item.weight).toBe(w.weight);
    expect(item.earned).toBe(0);
  });
});

describe("question-led sections", () => {
  const q = (heading: string, words: number) =>
    `## ${heading}\n${para(words, "Technical SEO")}\n\n`;
  const min = 20;
  const max = 90;
  it.each([
    ["two answered", q("What is it?", 30) + q("How does it work?", 40), 1],
    ["one answered", q("What is it?", 30) + q("Notes", 30), 0.5],
    ["none", q("Notes", 30), 0],
    [
      "answer one word short",
      q("What is it?", min - 1) + q("Why?", min - 1),
      0,
    ],
    ["answer at the minimum", q("What is it?", min) + q("Why?", min), 1],
    ["answer at the maximum", q("What is it?", max) + q("Why?", max), 1],
    [
      "answer one word too long",
      q("What is it?", max + 1) + q("Why?", max + 1),
      0,
    ],
    [
      "a question word without a question mark",
      q("How to start", 30) + q("Why it matters", 30),
      1,
    ],
  ])("%s", (_name, content, share) => {
    expect(earnedShare(find("aeo", "question-sections", content))).toBe(share);
  });

  it("needs the answer right under the heading, not after a list", () => {
    const content = `## What is it?\n- one\n- two\n\n${para(30)}\n\n## Why?\n- one\n\n${para(30)}`;
    expect(find("aeo", "question-sections", content).earned).toBe(0);
  });

  it("names the weak sections so the writer can fix them", () => {
    const item = find("aeo", "question-sections", q("What is it?", 5));
    expect(item.detail).toContain("“What is it?” (5 words)");
  });

  it("works without a brief, with Hindi question marks", () => {
    const answer =
      "तकनीकी एसईओ वह काम है जो खोज इंजनों को आपके पेज पढ़ने और समझने में मदद करता है और साइट की गति तथा संरचना को बेहतर बनाता है ताकि पाठक जल्दी जवाब पा सकें।";
    const content = `## तकनीकी एसईओ क्या है?\n${answer}\n\n## यह कैसे काम करता है?\n${answer}`;
    expect(
      earnedShare(
        find("aeo", "question-sections", content, {
          targetKeyword: "तकनीकी एसईओ",
        }),
      ),
    ).toBe(1);
  });

  // Live QA: three answered question H2s and no "FAQ" heading.
  it("earns question-led and FAQ credit from three answered questions", () => {
    const content =
      q("What is it?", 30) +
      q("Why does it matter?", 30) +
      q("How do I start?", 30);
    expect(find("aeo", "question-sections", content).passed).toBe(true);
    const faq = find("aeo", "faq", content);
    expect(faq.passed).toBe(true);
    expect(faq.detail).toContain("3 question headings are answered directly");
  });

  it("does not give FAQ credit for two answered questions and no FAQ", () => {
    const content = q("What is it?", 30) + q("Why does it matter?", 30);
    const faq = find("aeo", "faq", content);
    expect(faq.earned).toBe(0);
    expect(faq.weight).toBe(R.faq.weight);
  });
});

describe("specific facts", () => {
  const run = (content: string, over = {}) =>
    find("aeo", "facts", content, over);
  it.each([
    ["no numbers", `${sentence(30)} ${sentence(30)}`, 0],
    [
      "one fact in a short article",
      `${sentence(30)} Founded in 2019 by two people.`,
      1,
    ],
    [
      "a percentage",
      "Crawl errors fell by 40% after the fix and the site loads fast.",
      1,
    ],
  ])("%s", (_name, content, share) => {
    expect(earnedShare(run(content))).toBe(share);
  });
  it("needs one per 300 words", () => {
    const body = (words: number, facts: number) =>
      [
        ...Array.from({ length: facts }, () => "It grew 12 times."),
        ...Array.from({ length: Math.ceil(words / 10) }, () => sentence(10)),
      ].join(" ");
    expect(earnedShare(run(body(600, 1)))).toBe(0.5);
    expect(earnedShare(run(body(600, 2)))).toBe(1);
    expect(earnedShare(run(body(299, 1)))).toBe(1);
  });
  it("counts Devanagari and other Unicode digits", () => {
    const item = run("यह लेख २०२६ में अपडेट किया गया और इसमें ५ चरण हैं।");
    expect(item.passed).toBe(true);
    expect(item.detail).toContain("1 sentence");
  });
  it("counts digits in a language with no spaces", () => {
    expect(run("2026年に検索の仕組みが変わりました。").passed).toBe(true);
  });
  it("does not count digits in URLs or heading numbers", () => {
    expect(
      run(`## Step 1\n${sentence(20)} [Docs](https://example.org/v2/page9)`)
        .earned,
    ).toBe(0);
  });
});

describe("name things clearly", () => {
  const run = (content: string) => find("aeo", "entities", content);
  // Live QA: a simple list-heavy article reported 23 "names".
  it("does not count list items, table cells or sentence starts", () => {
    const list = Array.from({ length: 25 }, (_, i) => `- Check item ${i}`).join(
      "\n",
    );
    const table =
      "| Option | Price |\n| --- | --- |\n| Basic | 10 |\n| Pro | 20 |";
    const content = `Start here. This guide explains steps.\n\n${list}\n\n${table}\n\nThen we measure results. Next we review.`;
    expect(countEntities(["Check the list", "Review the notes"])).toBe(0);
    expect(run(content).earned).toBe(0);
    expect(run(content).detail).toContain("0 distinct names");
  });
  it("counts capitalised names inside sentences and multi-word names", () => {
    expect(
      countEntities(["We compared Google Search Console with Ahrefs today."]),
    ).toBe(2);
    expect(countEntities(["Google Search Central documents it."])).toBe(1);
    expect(countEntities(["We compared Google Search Console, Ahrefs."])).toBe(
      2,
    );
    expect(
      countEntities(["I think so. Then I tested it. However, Bing differs."]),
    ).toBe(1);
  });
  it("deduplicates repeated names", () => {
    expect(
      countEntities(["We use Ahrefs and Ahrefs again, plus ahrefs."]),
    ).toBe(1);
  });
  it("is credited proportionally to the minimum", () => {
    expect(earnedShare(run("We tested Ahrefs for a week."))).toBe(0.5);
    expect(earnedShare(run("We tested Ahrefs and Semrush for a week."))).toBe(
      1,
    );
  });
  it("is not counted for non-Latin scripts", () => {
    const item = run("तकनीकी एसईओ वेबसाइट को खोज इंजनों के लिए आसान बनाता है।");
    expect(item.weight).toBe(0);
    expect(item.detail).toContain("Not counted");
  });
});

describe("several target topics", () => {
  const body = `${para(30)}\n\n## How does technical SEO work?\n\n${para(30)}`;
  it.each([
    ["direct-answer", "aeo"],
    ["topic-placement", "seo"],
  ] as const)("%s scores the first listed topic", (id, mode) => {
    const one = find(mode, id, body, { metaDescription: "" });
    const many = find(mode, id, body, {
      targetKeyword: "technical SEO, site audit checklist",
    });
    expect(many.earned).toBe(one.earned);
    expect(many.earned).toBeGreaterThan(0);
  });
});
