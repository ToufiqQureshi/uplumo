import { describe, expect, it } from "vitest";
import type { TrackingAnswer } from "@/client/features/ai-search/trackingApi";
import { DASHBOARD_CARDS } from "./dashboardLayout";
import {
  aiNextStep,
  answersLabel,
  gapFix,
  checkPending,
  citedInstead,
  latestChecks,
  noCheckYet,
  shareChange,
  shareHint,
} from "./aiVisibilityInsight";

describe("noCheckYet", () => {
  const prompts = { prompts: [{ text: "q", topic: "", paused: false }] };
  it("asks to set up only when nothing is saved", () => {
    expect(noCheckYet(null, [])).toBe("setup");
    expect(noCheckYet({ prompts: [] }, [])).toBe("setup");
  });
  it("says a check is on its way once questions are saved", () => {
    // Seen live 12 Dec 2026: the card asked to set up tracking while the
    // first check was queued.
    expect(noCheckYet(prompts, [run("r1", "queued", 0)])).toBe("running");
    expect(noCheckYet(prompts, [run("r1", "running", 0)])).toBe("running");
    expect(noCheckYet(prompts, [])).toBe("saved");
  });
  it("says the last check got no answers when it failed", () => {
    expect(noCheckYet(prompts, [run("r1", "failed", 0)])).toBe("failed");
    expect(noCheckYet(prompts, [run("r1", "completed", 0)])).toBe("failed");
  });
});

describe("checkPending", () => {
  it("polls only while a check is queued or running", () => {
    expect(checkPending([run("r1", "queued", 0)])).toBe(true);
    expect(
      checkPending([run("r2", "completed"), run("r1", "running", 0)]),
    ).toBe(true);
    expect(checkPending([run("r1", "completed")])).toBe(false);
    expect(checkPending([])).toBe(false);
  });
});

const run = (id: string, status: string, answered = 3) => ({
  id,
  status,
  answered,
  mentioned: 1,
  cited: 0,
});

function answer(
  status: string,
  citations: { domain: string | null; matchedBrand: boolean }[],
): TrackingAnswer {
  return {
    id: "a",
    prompt: "q",
    topic: "t",
    engine: "chat_gpt",
    status,
    answer: "x",
    errorCode: "",
    collectedAt: null,
    brands: [],
    recommended: [],
    sentiment: "",
    sentimentQuote: "",
    sentimentReason: "",
    details: {
      searchQueries: [],
      searchResults: [],
      ads: [],
      businesses: [],
      products: [],
      googleResults: [],
    },
    citations: citations.map((c) => ({
      url: `https://${c.domain ?? "x.test"}/p`,
      title: null,
      ...c,
    })),
  };
}

describe("AI visibility insight", () => {
  it("counts a partial check, which still holds real answers", () => {
    const [latest, previous] = latestChecks([
      run("running", "running"),
      run("partial", "partial"),
      run("empty", "completed", 0),
      run("old", "completed"),
    ]);
    expect(latest?.id).toBe("partial");
    expect(previous?.id).toBe("old");
  });

  it("lists the domains AI cited instead of you, once per answer", () => {
    const rows = citedInstead([
      answer("completed", [
        { domain: "www.rival.test", matchedBrand: false },
        { domain: "rival.test", matchedBrand: false },
        { domain: "you.test", matchedBrand: true },
      ]),
      answer("completed", [
        { domain: "rival.test", matchedBrand: false },
        { domain: "blog.test", matchedBrand: false },
      ]),
      answer("failed", [{ domain: "ignored.test", matchedBrand: false }]),
    ]);
    expect(rows).toEqual([
      { domain: "rival.test", answersCiting: 2 },
      { domain: "blog.test", answersCiting: 1 },
    ]);
  });

  it("points each next step at the page that fixes it", () => {
    expect(aiNextStep(0, 0).to).toBe("content-editor");
    expect(aiNextStep(0.5, 0).to).toBe("content-editor");
    expect(aiNextStep(0.5, 0.5).to).toBe("prompt-tracking");
  });

  it("shows the change against the previous check", () => {
    expect(shareChange(0.4, 0.2)).toBe("↑ from 20%");
    expect(shareChange(0.1, 0.3)).toBe("↓ from 30%");
    expect(shareChange(0.4, 0.4)).toBe("");
    expect(shareChange(0.4, undefined)).toBe("");
  });

  it("puts AI visibility first on a new dashboard", () => {
    expect(DASHBOARD_CARDS[0].id).toBe("ai_visibility");
  });
});

describe("answersLabel and shareHint", () => {
  // Seen live 17 Dec 2026: "Last check Dec 12 · 1 answers" and a bare 0%.
  it.each([
    [0, "0 answers"],
    [1, "1 answer"],
    [2, "2 answers"],
    [1200, "1,200 answers"],
  ])("%i -> %s", (n, want) => {
    expect(answersLabel(n)).toBe(want);
  });
  it("shows the count behind a share unless it changed", () => {
    expect(shareHint(0, 1, "")).toBe("0 of 1 answer");
    expect(shareHint(3, 10, "")).toBe("3 of 10 answers");
    expect(shareHint(3, 10, "↑ from 20%")).toBe("↑ from 20%");
  });
});

describe("gapFix", () => {
  // Seen live 17 Dec 2026: "See why and fix it" opened setup at an anchor
  // that does not exist.
  it("writes the page AI should cite, with the question as keyword", () => {
    expect(
      gapFix({
        kind: "write",
        label: "Write this page",
        keyword: "best seo tool",
      }),
    ).toEqual({ screen: "content-editor", keyword: "best seo tool" });
  });
  it("tracks the businesses AI names instead", () => {
    expect(gapFix({ kind: "track", label: "Track these competitors" })).toEqual(
      {
        screen: "setup",
        keyword: undefined,
      },
    );
  });
});
