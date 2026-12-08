import { describe, expect, it } from "vitest";
import type {
  RankTrackingAIOverview,
  RankTrackingCompetitor,
  RankTrackingRow,
} from "@/types/schemas/rank-tracking";
import { CompetitorsTab } from "./CompetitorsTab";
import { summarizeCompetitors } from "./competitors";

const comp = (rank: number, domain: string): RankTrackingCompetitor => ({
  rank,
  domain,
  url: `https://${domain}/`,
  title: "",
});

const row = (
  keyword: string,
  position: number | null,
  competitors?: RankTrackingCompetitor[],
  aiOverview?: RankTrackingAIOverview | null,
): RankTrackingRow => {
  const device = {
    position,
    previousPosition: null,
    rankingUrl: null,
    serpFeatures: [],
    competitors,
    aiOverview,
  };
  return {
    trackingKeywordId: keyword,
    keyword,
    matchCase: false,
    searchVolume: null,
    keywordDifficulty: null,
    cpc: null,
    desktop: device,
    mobile: { ...device, competitors: [] },
  };
};

describe("summarizeCompetitors", () => {
  it("returns nothing for no rows", () => {
    expect(summarizeCompetitors([], "desktop", "me.com")).toEqual({
      checked: 0,
      competitors: [],
    });
  });

  it("ignores rows that were never checked or have no results for the device", () => {
    const rows = [row("a", null), row("b", null, [])];
    expect(summarizeCompetitors(rows, "desktop", "me.com").checked).toBe(0);
    const r = row("c", 1, [comp(1, "me.com"), comp(2, "x.com")]);
    expect(summarizeCompetitors([r], "mobile", "me.com").checked).toBe(0);
  });

  it("excludes the tracked domain, its subdomains and www, and strips www", () => {
    const r = row("k", 2, [
      comp(1, "WWW.Rival.com"),
      comp(2, "www.me.com"),
      comp(3, "blog.me.com"),
      comp(4, "notme.com"),
    ]);
    const s = summarizeCompetitors([r], "desktop", "WWW.me.com");
    expect(s.competitors.map((c) => c.domain)).toEqual([
      "rival.com",
      "notme.com",
    ]);
    expect(s.competitors[0].aboveYou).toBe(1);
    expect(s.competitors[1].aboveYou).toBe(0);
  });

  it("handles unicode domains", () => {
    const r = row("k", 3, [comp(1, "Müller.de"), comp(2, "例え.jp")]);
    const s = summarizeCompetitors([r], "desktop", "me.com");
    expect(new Set(s.competitors.map((c) => c.domain))).toEqual(
      new Set(["müller.de", "例え.jp"]),
    );
  });

  it("counts not ranking as above you and computes best/avg", () => {
    const rows = [
      row("a", null, [comp(4, "x.com")]),
      row("b", 5, [comp(2, "x.com"), comp(9, "x.com")]),
      row("c", 1, [comp(7, "x.com")]),
    ];
    const [x] = summarizeCompetitors(rows, "desktop", "me.com").competitors;
    expect(x.keywords).toBe(3);
    expect(x.aboveYou).toBe(2);
    expect(x.bestRank).toBe(2);
    expect(x.avgRank).toBe(4.3);
    expect(x.details[0]).toEqual({ keyword: "b", rank: 2, yourRank: 5 });
    expect(x.details.at(-1)).toEqual({ keyword: "c", rank: 7, yourRank: 1 });
  });

  it("orders by aboveYou, then keywords, then domain", () => {
    const rows = [
      row("a", 5, [
        comp(1, "b.com"),
        comp(2, "a.com"),
        comp(3, "c.com"),
        comp(9, "d.com"),
      ]),
      row("b", 5, [comp(1, "c.com"), comp(2, "d.com")]),
    ];
    const order = summarizeCompetitors(rows, "desktop", "me.com").competitors;
    // c: above on 2 of 2; d: above on 1 of 2; a and b: above on 1 of 1.
    expect(order.map((c) => c.domain)).toEqual([
      "c.com",
      "d.com",
      "a.com",
      "b.com",
    ]);
  });

  it("counts AI Overview citations once per keyword", () => {
    const ai: RankTrackingAIOverview = {
      cited: false,
      sources: [
        { domain: "www.x.com", url: "", title: "" },
        { domain: "x.com", url: "", title: "" },
      ],
    };
    const rows = [
      row("a", 3, [comp(1, "x.com")], ai),
      row("b", 3, [comp(1, "x.com")], null),
    ];
    const [x] = summarizeCompetitors(rows, "desktop", "me.com").competitors;
    expect(x.aiCited).toBe(1);
  });

  it("exports the tab component", () => {
    expect(typeof CompetitorsTab).toBe("function");
  });

  it("skips google.com redirect results stored before breadcrumbs were read", () => {
    const rows = [
      row("k", null, [
        {
          rank: 1,
          url: "https://google.com/goto?url=abc",
          domain: "google.com",
          title: "",
        },
        {
          rank: 2,
          url: "https://www.google.com/goto?url=x",
          domain: "google.com",
          title: "",
        },
        {
          rank: 3,
          url: "https://google.com/travel/hotels",
          domain: "google.com",
          title: "",
        },
      ]),
    ];
    const s = summarizeCompetitors(rows, "desktop", "me.com");
    expect(s.competitors.map((c) => c.domain)).toEqual(["google.com"]);
    // Only the real google.com page (rank 3) counts, not the redirects.
    expect(s.competitors[0].bestRank).toBe(3);
  });

  it("counts a site's mobile host as the same competitor", () => {
    const rows = [
      row("a", null, [comp(1, "m.facebook.com"), comp(2, "www.facebook.com")]),
      row("b", null, [comp(3, "facebook.com")]),
    ];
    const s = summarizeCompetitors(rows, "desktop", "me.com");
    expect(s.competitors.map((c) => [c.domain, c.keywords])).toEqual([
      ["facebook.com", 2],
    ]);
  });
});
