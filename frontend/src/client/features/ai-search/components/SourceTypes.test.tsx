import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { Source } from "../sourceTypes";
import { SourceTypes } from "./SourceTypes";

const source = (over: Partial<Source>): Source => ({
  site: "site.example",
  kind: "content",
  name: "site.example",
  answers: 1,
  withoutYou: 0,
  profiles: [],
  youListed: false,
  pages: [],
  ...over,
});

describe("SourceTypes", () => {
  it("is hidden when AI cited no other site", () => {
    expect(
      renderToStaticMarkup(
        <SourceTypes sources={{ business: [], listing: [], content: [] }} />,
      ),
    ).toBe("");
  });

  it("shows only groups with sites and says where the customer is missing", () => {
    const html = renderToStaticMarkup(
      <SourceTypes
        sources={{
          business: [],
          listing: [
            source({
              site: "dir.example",
              kind: "listing",
              answers: 3,
              withoutYou: 2,
              profiles: ["Rival Inn"],
              pages: [
                { url: "https://dir.example/rival-inn", title: "Rival Inn" },
              ],
            }),
            source({ site: "mine.example", kind: "listing", youListed: true }),
          ],
          content: [
            source({
              site: "news.example",
              pages: [{ url: "https://news.example/a", title: "Best stays" }],
            }),
          ],
        }}
      />,
    );
    expect(html).not.toContain("Competitor websites");
    expect(html).toContain("Listings and profiles");
    expect(html).toContain("No page about you was cited here");
    expect(html).toContain("Pages about Rival Inn");
    expect(html).toContain('href="https://dir.example/rival-inn"');
    expect(html).toContain("2 without you");
    expect(html).toContain("AI read your page here");
    expect(html).toContain('href="https://news.example/a"');
    expect(html).toContain("Best stays");
  });

  it("lists five sites per group and counts the rest", () => {
    const many = Array.from({ length: 7 }, (_, i) =>
      source({
        site: `s${i}.example`,
        kind: "business",
        name: `Biz ${i}`,
        pages: [{ url: `https://s${i}.example/rooms`, title: "" }],
      }),
    );
    const html = renderToStaticMarkup(
      <SourceTypes sources={{ business: many, listing: [], content: [] }} />,
    );
    expect(html).toContain("Biz 4");
    expect(html).toContain('href="https://s0.example/rooms"');
    expect(html).not.toContain("Biz 5");
    expect(html).toContain("and 2 more");
  });
});
