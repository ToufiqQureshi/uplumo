import { describe, expect, it } from "vitest";
import { ApiError } from "@/client/lib/uplumoApi";
import {
  evidenceLine,
  formatMetric,
  otherAffectedUrls,
  reportScope,
  unavailableMessage,
} from "./PublicRoleReport";

describe("unavailableMessage", () => {
  it.each([
    [new ApiError(404, "not_found", "x"), /expired or was revoked/],
    [new ApiError(429, "rate_limited", "x"), /Too many requests/],
    [new ApiError(0, "invalid_response", "x"), /could not load/],
    [new Error("boom"), /could not load/],
  ])("explains %s", (error, expected) => {
    expect(unavailableMessage(error)).toMatch(expected);
  });
});

describe("evidenceLine", () => {
  it("words details like the issues screen", () => {
    expect(
      evidenceLine({
        pageUrl: "https://example.com/blog",
        details: { lcpMs: 4111.209255963038, device: "mobile" },
      }),
    ).toBe("https://example.com/blog - Mobile · LCP 4.1 s");
  });

  it("joins lists with commas", () => {
    expect(
      evidenceLine({
        pageUrl: "https://example.com/robots.txt",
        details: { crawlers: ["ChatGPT-User", "Amazonbot"] },
      }),
    ).toBe("https://example.com/robots.txt - ChatGPT-User, Amazonbot");
  });
});

describe("evidence from the site-wide checks", () => {
  it("names the pages that link to a broken URL", () => {
    expect(
      evidenceLine({
        pageUrl: "https://shop.example/sales@shop.example",
        details: {
          linkCount: 2,
          linkedFrom: [
            { url: "https://shop.example/contact", anchor: "Email us" },
            { url: "https://shop.example/" },
          ],
          statusCode: 404,
        },
      }),
    ).toBe(
      "https://shop.example/sales@shop.example - Linked from 2 pages · Linked from: https://shop.example/contact (“Email us”), https://shop.example/ · HTTP 404",
    );
  });

  it("says how many pages a site-wide setting was missing on", () => {
    expect(
      evidenceLine({
        pageUrl: "https://shop.example/",
        details: { siteWide: true, pagesWithout: 35, pagesChecked: 36 },
      }),
    ).toBe("https://shop.example/ - Missing on 35 of 36 pages checked");
  });

  it("shows the page alone when nothing else is known", () => {
    expect(
      evidenceLine({ pageUrl: "https://shop.example/a", details: {} }),
    ).toBe("https://shop.example/a");
  });

  it.each([
    [
      { affectedUrlCount: 1, evidence: [{ details: { siteWide: true } }] },
      "Whole site",
    ],
    [
      { affectedUrlCount: 3, evidence: [{ details: { groupSize: 4 } }] },
      "3 groups",
    ],
    [{ affectedUrlCount: 1, evidence: [] }, "1 page"],
    [{ affectedUrlCount: 12, evidence: [{ details: {} }] }, "12 pages"],
  ])("labels the scope of %j as %s", (issue, expected) => {
    expect(reportScope(issue)).toBe(expected);
  });
});

describe("otherAffectedUrls", () => {
  it("drops pages already listed with their details", () => {
    expect(
      otherAffectedUrls({
        affectedUrls: ["https://example.com/a", "https://example.com/b"],
        evidence: [{ pageUrl: "https://example.com/a" }],
      }),
    ).toEqual(["https://example.com/b"]);
  });

  it("keeps every page when nothing was detailed", () => {
    expect(
      otherAffectedUrls({
        affectedUrls: ["https://例え.jp/ページ"],
        evidence: [],
      }),
    ).toEqual(["https://例え.jp/ページ"]);
  });
});

describe("formatMetric", () => {
  it.each([
    [null, "ms", "-"],
    [180.4, "ms", "180 ms"],
    [2512, "ms", "2.5 s"],
    [0.1234, "score", "0.12"],
  ] as const)("formats %s %s", (value, unit, expected) => {
    expect(formatMetric(value, unit)).toBe(expected);
  });
});

describe("evidenceLine for the new checks", () => {
  it("names the missing share tags and the broken JSON-LD", () => {
    expect(
      evidenceLine({
        pageUrl: "https://example.com/",
        details: { missing: ["og:title", "og:image"] },
      }),
    ).toBe("https://example.com/ - Missing: og:title, og:image");
    expect(
      evidenceLine({
        pageUrl: "https://example.com/",
        details: { brokenBlocks: 1, blocks: 2 },
      }),
    ).toBe(
      "https://example.com/ - 2 JSON-LD blocks on the page · 1 JSON-LD block broken",
    );
  });
});
