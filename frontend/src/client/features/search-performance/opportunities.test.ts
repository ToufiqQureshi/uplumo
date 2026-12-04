import { describe, expect, it } from "vitest";
import {
  formatClicks,
  formatRunDate,
  groupByKind,
  lacksCreditsForNextRun,
  newArticleDraft,
  nextRunLine,
  runNotice,
  weekdayLabel,
} from "./opportunities";
import type {
  Opportunity,
  OpportunityRun,
} from "@/client/features/search-performance/opportunitiesApi";

function card(overrides: Partial<Opportunity> = {}): Opportunity {
  return {
    id: "o1",
    kind: "striking_distance",
    action: "edit_page",
    query: "red shoes",
    page: "https://example.com/red",
    impactClicks: 12,
    metrics: {
      position: 11,
      clicks: 5,
      impressions: 500,
      ctr: 0.01,
      windowDays: 91,
    },
    enrichment: null,
    steps: ["Do it."],
    status: "new",
    statusAt: null,
    createdAt: "2026-12-09T10:00:00Z",
    ...overrides,
  };
}

function run(overrides: Partial<OpportunityRun> = {}): OpportunityRun {
  return {
    id: "r1",
    week: "2026-W50",
    trigger: "schedule",
    status: "completed",
    free: false,
    maxCredits: 23,
    creditsCharged: 21,
    opportunities: 5,
    skipReason: "",
    error: "",
    startedAt: "2026-12-09T06:00:00Z",
    finishedAt: null,
    ...overrides,
  };
}

describe("groupByKind", () => {
  it("groups by kind, biggest card first, and leaves empty kinds out", () => {
    const groups = groupByKind([
      card({ id: "a", kind: "decay", impactClicks: 5 }),
      card({ id: "b", kind: "striking_distance", impactClicks: 3 }),
      card({ id: "c", kind: "striking_distance", impactClicks: 9 }),
    ]);
    expect(groups.map((g) => g.kind)).toEqual(["striking_distance", "decay"]);
    expect(groups[0].items.map((i) => i.id)).toEqual(["c", "b"]);
    expect(groupByKind([])).toEqual([]);
  });
});

describe("schedule text", () => {
  it("names the exact maximum, never an estimate", () => {
    expect(
      nextRunLine({ nextRun: "2026-12-08", maxCredits: 23, credits: 1234 }),
    ).toBe("Next run: Tue, Dec 8, at most 23 credits; you have 1,234 credits.");
    expect(
      nextRunLine({ nextRun: "2026-12-08", maxCredits: 23, credits: null }),
    ).toBe("Next run: Tue, Dec 8, at most 23 credits.");
    expect(
      nextRunLine({ nextRun: "2026-12-08", maxCredits: 0, credits: 5 }),
    ).toBe("Next run: Tue, Dec 8. It uses no credits.");
    expect(nextRunLine({ maxCredits: 23, credits: 5 })).toBeNull();
    expect(
      nextRunLine({ nextRun: "2026-12-08", maxCredits: 23, credits: 1 }),
    ).not.toMatch(/about|around|approximately/i);
  });

  it("warns only when the credits cannot cover the maximum", () => {
    expect(lacksCreditsForNextRun(23, 22)).toBe(true);
    expect(lacksCreditsForNextRun(23, 23)).toBe(false);
    expect(lacksCreditsForNextRun(23, null)).toBe(false);
    expect(lacksCreditsForNextRun(0, 0)).toBe(false);
  });

  it("labels days and dates without a time zone shift", () => {
    expect(weekdayLabel(0)).toBe("Sunday");
    expect(weekdayLabel(2)).toBe("Tuesday");
    expect(formatRunDate("2026-12-31")).toBe("Thu, Dec 31");
    expect(formatRunDate("nonsense")).toBe("nonsense");
  });

  it("says why a run gave nothing", () => {
    expect(runNotice(run())).toBeNull();
    expect(runNotice(run({ status: "running" }))).toMatch(/Running now/);
    expect(
      runNotice(run({ status: "skipped", skipReason: "not_enough_credits" })),
    ).toMatch(/needed up to 23 credits.*Nothing was charged/);
    expect(
      runNotice(run({ status: "skipped", skipReason: "gsc_not_connected" })),
    ).toMatch(/not connected/);
    expect(runNotice(run({ status: "failed" }))).toMatch(/could not finish/);
  });

  it("shows one decimal for small click gains", () => {
    expect(formatClicks(4.26)).toBe("4.3");
    expect(formatClicks(1234.6)).toBe("1,235");
  });
});

describe("newArticleDraft", () => {
  it("builds the outline from questions and shared sections, free", () => {
    const draft = newArticleDraft(
      card({
        kind: "content_gap",
        action: "new_article",
        page: "",
        query: "how to clean suede shoes",
        enrichment: {
          volume: null,
          difficulty: null,
          cpc: null,
          labsStatus: "ok",
          serpStatus: "ok",
          topResults: [],
          features: {
            peopleAlsoAsk: true,
            featuredSnippet: false,
            aiOverview: false,
          },
          questions: ["Can you wash suede?", "can you wash suede?"],
          competitors: [
            { url: "a", title: "A", headings: ["Tools you need", "Steps"] },
            {
              url: "b",
              title: "B",
              headings: ["Tools  you need", "Aftercare"],
            },
          ],
        },
      }),
    );
    expect(draft.title).toBe("How to clean suede shoes");
    expect(draft.targetKeyword).toBe("how to clean suede shoes");
    expect(draft.slug).toBe("how-to-clean-suede-shoes");
    expect(draft.content).toBe(
      "## Can you wash suede?\n\n## Tools you need\n\n",
    );
  });

  it("handles unicode, no enrichment and the heading cap", () => {
    const hindi = newArticleDraft(card({ query: "जूते कैसे चुनें" }));
    expect(hindi.slug).toBe("जूते-कैसे-चुनें");
    expect(hindi.content).toBe("");
    const many = newArticleDraft(
      card({
        enrichment: {
          volume: null,
          difficulty: null,
          cpc: null,
          labsStatus: "ok",
          serpStatus: "ok",
          topResults: [],
          features: {
            peopleAlsoAsk: false,
            featuredSnippet: false,
            aiOverview: false,
          },
          questions: Array.from({ length: 30 }, (_, i) => `Question ${i}?`),
          competitors: [],
        },
      }),
    );
    expect(many.content.match(/^## /gm)).toHaveLength(8);
  });
});
