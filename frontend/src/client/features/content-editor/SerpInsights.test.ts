import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { SearchBrief } from "./contentEditorApi";
import { SerpInsights } from "./SerpInsights";

const brief = (over: Partial<SearchBrief> = {}): SearchBrief => ({
  keyword: "crawl budget",
  locationCode: 2840,
  languageCode: "en",
  fetchedAt: "2026-12-13T00:00:00Z",
  questions: [],
  competitors: [],
  terms: [],
  subtopics: [],
  serpRead: true,
  aiOverview: {
    text: "Crawl budget is how many pages Googlebot crawls.",
    references: [
      {
        url: "https://site1.test/page",
        domain: "site1.test",
        title: "Crawl guide",
        text: "Googlebot crawls fewer pages on slow servers.",
      },
    ],
    terms: ["server speed", "duplicate pages"],
    citesYou: false,
  },
  featuredSnippet: {
    url: "https://site2.test/page",
    domain: "site2.test",
    title: "Crawl budget factors",
    text: "",
    format: "table",
  },
  relatedSearches: ["crawl rate"],
  serpFeatures: ["ai_overview", "video", "short_videos", "made_up"],
  ...over,
});

const render = (value: SearchBrief, content = "") =>
  renderToStaticMarkup(createElement(SerpInsights, { brief: value, content }));

describe("SerpInsights", () => {
  it("asks for a refresh on a brief built before the SERP was read", () => {
    const html = render(brief({ serpRead: false }));
    expect(html).toContain("Refresh it to add them");
    expect(html).not.toContain("AI Overview</h3>");
  });

  it("shows the overview, its cited pages and which phrases the draft covers", () => {
    const html = render(brief(), "Server speed matters.");
    expect(html).toContain("Google&#x27;s AI Overview");
    expect(html).toContain("Does not cite you yet");
    expect(html).toContain("Googlebot crawls fewer pages on slow servers.");
    expect(html).toMatch(/bg-success\/10[^>]*>server speed<\/li>/);
    expect(html).toMatch(/bg-warning\/10[^>]*>duplicate pages<\/li>/);
    expect(html).toContain('rel="noreferrer noopener"');
    expect(html).toContain("Featured answer: a table");
    expect(html).toContain("crawl rate");
    // Known types only, once each; sections shown elsewhere are not repeated.
    expect(html).toContain("Google also shows videos, short videos");
    expect(html).not.toContain("made_up");
  });

  it("says when the site is cited, and when there is no overview", () => {
    expect(
      render(brief({ aiOverview: { ...brief().aiOverview!, citesYou: true } })),
    ).toContain("Cites your site");
    const none = render(
      brief({
        aiOverview: null,
        featuredSnippet: null,
        relatedSearches: [],
        serpFeatures: [],
      }),
    );
    expect(none).toContain("no AI Overview");
    expect(none).not.toContain("Featured answer");
    expect(none).not.toContain("Related searches");
    expect(none).not.toContain("Google also shows");
  });
});
