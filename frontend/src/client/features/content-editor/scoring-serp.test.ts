import { describe, expect, it } from "vitest";
import { scoreContent, type ContentBrief } from "./scoring";
import { SCORING_RULES } from "./scoring-config";
import { base, para } from "./scoring-test-helpers";

const serpBrief = (over: Partial<ContentBrief> = {}): ContentBrief => ({
  collectedAt: "2026-12-13T00:00:00Z",
  terms: [],
  subtopics: [],
  questions: [],
  competitorTexts: [],
  serpRead: true,
  aiOverviewTerms: ["server speed", "duplicate pages"],
  snippetFormat: null,
  relatedSearches: [],
  ...over,
});

const check = (
  mode: "seo" | "aeo",
  id: string,
  content: string,
  brief: ContentBrief | undefined,
) => {
  const found = scoreContent(mode, { ...base, content }, brief).checks.find(
    (item) => item.id === id,
  );
  if (!found) throw new Error(`no check ${id}`);
  return found;
};

describe("AI Overview coverage", () => {
  it("is not counted without a brief, with an old brief or with no overview", () => {
    expect(check("aeo", "ai-overview", para(40), undefined).weight).toBe(0);
    const old = check(
      "aeo",
      "ai-overview",
      para(40),
      serpBrief({ serpRead: false }),
    );
    expect(old.weight).toBe(0);
    expect(old.detail).toContain("Refresh");
    const none = check(
      "aeo",
      "ai-overview",
      para(40),
      serpBrief({ aiOverviewTerms: null }),
    );
    expect(none.weight).toBe(0);
    expect(none.detail).toContain("no AI Overview");
    expect(
      check("aeo", "ai-overview", para(40), serpBrief({ aiOverviewTerms: [] }))
        .weight,
    ).toBe(0);
  });

  it("earns a share per phrase, in any word order, and names what is missing", () => {
    const half = check(
      "aeo",
      "ai-overview",
      `${para(30)}\n\nSpeed of the server matters most.`,
      serpBrief(),
    );
    expect(half.weight).toBe(SCORING_RULES.aiOverview.weight);
    expect(half.earned).toBe(SCORING_RULES.aiOverview.weight / 2);
    expect(half.detail).toContain("1/2");
    expect(half.detail).toContain("Missing: duplicate pages");
    const full = check(
      "aeo",
      "ai-overview",
      `${para(30)}\n\nServer speed and duplicate pages both matter.`,
      serpBrief(),
    );
    expect(full.passed).toBe(true);
  });

  it("matches Unicode phrases", () => {
    const hindi = check(
      "aeo",
      "ai-overview",
      `${para(30)}\n\nदक्षिण भारत की साड़ियाँ।`,
      serpBrief({ aiOverviewTerms: ["दक्षिण भारत"] }),
    );
    expect(hindi.passed).toBe(true);
  });
});

describe("related searches", () => {
  it("counts a search when all its meaningful words are present, up to the scored limit", () => {
    const searches = Array.from(
      { length: SCORING_RULES.relatedSearches.scored + 4 },
      (_, i) => `crawl rate topic${i}`,
    );
    const content = `${para(30)}\n\nCrawl rate for topic0 and topic1.`;
    const result = check(
      "seo",
      "related-searches",
      content,
      serpBrief({ relatedSearches: searches }),
    );
    expect(result.detail).toContain(
      `2/${SCORING_RULES.relatedSearches.scored}`,
    );
    expect(result.earned).toBeCloseTo(
      (SCORING_RULES.relatedSearches.weight * 2) /
        SCORING_RULES.relatedSearches.scored,
    );
  });

  it("is not counted when Google showed none or the brief is old", () => {
    expect(check("seo", "related-searches", para(30), serpBrief()).weight).toBe(
      0,
    );
    expect(
      check(
        "seo",
        "related-searches",
        para(30),
        serpBrief({ serpRead: false, relatedSearches: ["a b"] }),
      ).weight,
    ).toBe(0);
  });
});

describe("answer format", () => {
  const list = `${para(30)}\n\n- One step\n- Two step\n- Three step`;
  const table = `${para(30)}\n\n| A | B |\n| --- | --- |\n| 1 | 2 |`;

  it("asks for a list when Google's featured answer is a list", () => {
    const brief = serpBrief({ snippetFormat: "list" });
    expect(check("seo", "answer-format", para(30), brief).earned).toBe(0);
    expect(check("seo", "answer-format", list, brief).passed).toBe(true);
    expect(check("seo", "answer-format", table, brief).passed).toBe(false);
  });

  it("asks for a table when Google's featured answer is a table", () => {
    const brief = serpBrief({ snippetFormat: "table" });
    expect(check("seo", "answer-format", table, brief).passed).toBe(true);
    expect(check("seo", "answer-format", list, brief).passed).toBe(false);
  });

  it("leaves paragraphs and missing snippets to other checks", () => {
    for (const snippetFormat of ["paragraph", null] as const) {
      expect(
        check("seo", "answer-format", para(30), serpBrief({ snippetFormat }))
          .weight,
      ).toBe(0);
    }
  });
});

describe("brief questions", () => {
  it("scores only the questions the brief panel shows", () => {
    const max = SCORING_RULES.briefQuestions.maxQuestions;
    const questions = Array.from(
      { length: max + 5 },
      (_, i) => `What is step ${i}?`,
    );
    const answered = questions
      .slice(0, max)
      .map((q) => `## ${q}\n\n${para(20, "Step")}`)
      .join("\n\n");
    const result = check(
      "aeo",
      "question-coverage",
      `${para(30)}\n\n${answered}`,
      serpBrief({ questions }),
    );
    expect(result.detail).toContain(`${max}/${max}`);
    expect(result.passed).toBe(true);
  });
});
