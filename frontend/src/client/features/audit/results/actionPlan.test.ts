import { expect, it } from "vitest";
import { buildActionPlan, scopeLabel } from "./actionPlan";
import type { AuditResultsData } from "./types";

type Row = AuditResultsData["issues"][number];

function issue(
  issueType: string,
  pageUrl: string,
  details?: Record<string, unknown>,
): Row {
  return {
    id: `${issueType}:${pageUrl}`,
    pageId: null,
    pageUrl,
    issueType,
    severity: "warning",
    detailsJson: details ? JSON.stringify(details) : null,
  };
}

const pages = (count: number, prefix = "https://shop.example/p") =>
  Array.from({ length: count }, (_, index) => `${prefix}${index}`);

it("puts one site-wide redirect above many small page fixes", () => {
  const plan = buildActionPlan(
    [
      issue("host-not-redirected", "https://shop.example/", {
        siteWide: true,
        url: "https://www.shop.example/",
      }),
      ...pages(20).map((url) => issue("images-missing-alt", url)),
      ...pages(3).map((url) => issue("missing-meta-description", url)),
    ],
    40,
  );
  expect(plan.map((item) => item.issueType)).toEqual([
    "host-not-redirected",
    "images-missing-alt",
    "missing-meta-description",
  ]);
  expect(plan[0]).toMatchObject({
    siteWide: true,
    pageCount: 40,
    owners: ["developer", "seo"],
  });
  expect(plan[1]).toMatchObject({
    pageCount: 20,
    owners: ["content"],
  });
});

it("counts a site-wide setting on the pages it was seen on", () => {
  const [hsts] = buildActionPlan(
    [
      issue("missing-hsts", "https://shop.example/", {
        siteWide: true,
        pagesWithout: 35,
        pagesChecked: 36,
      }),
    ],
    50,
  );
  expect(hsts).toMatchObject({ pageCount: 35, siteWide: true });
  expect(scopeLabel(hsts)).toBe("Whole site (seen on 35 pages)");
});

it("treats each duplicate group as one decision", () => {
  const [titles] = buildActionPlan(
    [
      issue("duplicate-title", "https://shop.example/a", { groupSize: 3 }),
      issue("duplicate-title", "https://shop.example/b", { groupSize: 2 }),
    ],
    10,
  );
  expect(titles).toMatchObject({ groupCount: 2, pageCount: 5 });
  expect(scopeLabel(titles)).toBe("2 groups (5 pages)");
});

it("leaves out notes about the crawl and unknown issue types", () => {
  const plan = buildActionPlan(
    [
      issue("external-checks-incomplete", "https://shop.example/"),
      issue("a-type-from-the-future", "https://shop.example/"),
    ],
    5,
  );
  expect(plan).toEqual([]);
});

it("shows at most the plan size, and nothing for an empty audit", () => {
  const types = [
    "missing-title",
    "missing-h1",
    "thin-content",
    "missing-meta-description",
    "multiple-h1",
    "title-too-long",
    "images-missing-alt",
    "heading-order-skip",
  ];
  const plan = buildActionPlan(
    types.map((type) => issue(type, "https://shop.example/")),
    1,
    5,
  );
  expect(plan).toHaveLength(5);
  expect(plan[0]?.issueType).toBe("missing-title");
  expect(buildActionPlan([], 0)).toEqual([]);
  expect(scopeLabel({ siteWide: false, pageCount: 1, groupCount: null })).toBe(
    "1 page",
  );
});

it("does not bury an AI search crawler block below minor issues on many URLs", () => {
  const plan = buildActionPlan(
    [
      ...pages(30).map((url) => issue("images-missing-alt", url)),
      issue("ai-crawlers-blocked", "https://shop.example/robots.txt"),
    ],
    30,
  );
  expect(plan[0]?.issueType).toBe("ai-crawlers-blocked");
});
