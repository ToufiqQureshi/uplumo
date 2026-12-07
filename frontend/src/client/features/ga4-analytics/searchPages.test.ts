import { beforeEach, describe, expect, it } from "vitest";
import type { Ga4SearchPage, Ga4SearchPages } from "./ga4Api";
import { analyseSearchPages } from "./searchPages";

function page(
  path: string,
  clicks: number,
  visits: Ga4SearchPage["visits"],
): Ga4SearchPage {
  return {
    page: `https://example.test${path}`,
    clicks,
    impressions: clicks * 20,
    position: 5,
    topQueries: [],
    visits,
  };
}

let data: Ga4SearchPages;

beforeEach(() => {
  data = {
    range: { startDate: "2026-11-01", endDate: "2026-11-28" },
    matched: 4,
    pages: [
      // Site organic rate: 30 key events / 1,000 visits = 3%.
      page("/pricing", 300, {
        sessions: 400,
        engagementRate: 0.6,
        keyEvents: 0,
        sessionKeyEventRate: 0,
      }),
      page("/demo", 100, {
        sessions: 100,
        engagementRate: 0.7,
        keyEvents: 20,
        sessionKeyEventRate: 0.2,
      }),
      page("/blog/a", 200, {
        sessions: 400,
        engagementRate: 0.3,
        keyEvents: 10,
        sessionKeyEventRate: 0.025,
      }),
      page("/guide", 80, {
        sessions: 100,
        engagementRate: 0.7,
        keyEvents: 0,
        sessionKeyEventRate: 0,
      }),
      page("/untagged", 50, null),
      page("/tiny", 5, null),
      page("/tiny-visits", 40, {
        sessions: 4,
        engagementRate: 0,
        keyEvents: 0,
        sessionKeyEventRate: 0,
      }),
    ],
  };
});

describe("search pages analysis", () => {
  it("names each kind of page with the real numbers", () => {
    const { notes, summary } = analyseSearchPages(data);
    const note = (path: string) => notes.get(`https://example.test${path}`);
    expect(note("/pricing")).toBe("no_key_events");
    expect(note("/guide")).toBe("no_key_events");
    expect(note("/demo")).toBe("converts_well");
    expect(note("/untagged")).toBe("not_in_analytics");
    expect(summary).toEqual([
      "2 pages get 380 search clicks but no key events: check their call to action.",
      "1 page turns search visits into key events at twice your site's rate or more: these are worth ranking higher.",
      "1 page has search clicks but no organic visits in Analytics: check the Analytics tag on it.",
      "1 page loses search visitors much faster than your other search pages.",
    ]);
    expect(note("/blog/a")).toBe("low_engagement");
  });

  it("calls a page a good converter only at twice the site's rate", () => {
    const visits = (keyEvents: number) => ({
      sessions: 100,
      engagementRate: 0.5,
      keyEvents,
      sessionKeyEventRate: keyEvents / 100,
    });
    // Site rate: 12 / 300 = 4%. 5% is better, but not twice as good.
    const { notes } = analyseSearchPages({
      ...data,
      pages: [
        page("/a", 50, visits(3)),
        page("/b", 50, visits(5)),
        page("/c", 50, visits(4)),
      ],
    });
    expect(notes.size).toBe(0);
  });

  it("never judges pages with a handful of clicks or visits", () => {
    const { notes } = analyseSearchPages(data);
    expect(notes.has("https://example.test/tiny")).toBe(false);
    expect(notes.has("https://example.test/tiny-visits")).toBe(false);
  });

  it("says nothing about key events when the site records none", () => {
    data.pages = data.pages.map((p) =>
      p.visits
        ? {
            ...p,
            visits: { ...p.visits, keyEvents: 0, sessionKeyEventRate: 0 },
          }
        : p,
    );
    const { notes, summary } = analyseSearchPages(data);
    expect([...notes.values()]).not.toContain("no_key_events");
    expect([...notes.values()]).not.toContain("converts_well");
    // Engagement still counts: /blog/a at 30% against ~51% for search pages.
    expect(notes.get("https://example.test/blog/a")).toBe("low_engagement");
    expect(summary.some((line) => line.includes("key events"))).toBe(false);
  });

  it("handles no pages and pages Analytics never saw", () => {
    expect(analyseSearchPages({ ...data, pages: [] }).summary).toEqual([]);
    const unseen = analyseSearchPages({
      ...data,
      pages: [page("/a", 30, null), page("/b", 30, null)],
    });
    expect(unseen.summary).toEqual([
      "2 pages have search clicks but no organic visits in Analytics: check the Analytics tag on them.",
    ]);
  });
});
