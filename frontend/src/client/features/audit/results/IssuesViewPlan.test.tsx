// @vitest-environment happy-dom
import { act, createElement } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { IssuesView } from "./IssuesView";
import type { AuditResultsData } from "./types";

vi.mock("@tanstack/react-router", async (original) => ({
  ...(await original<object>()),
  useParams: () => ({ projectId: "p1" }),
  useNavigate: () => vi.fn(),
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

type Row = AuditResultsData["issues"][number];
const row = (
  issueType: string,
  pageUrl: string,
  details: Record<string, unknown> | null = null,
): Row => ({
  id: `${issueType}:${pageUrl}`,
  pageId: null,
  pageUrl,
  issueType,
  severity: "warning",
  detailsJson: details ? JSON.stringify(details) : null,
});

const issues: Row[] = [
  row("host-not-redirected", "https://shop.example/", {
    siteWide: true,
    url: "https://www.shop.example/",
    statusCode: 200,
    shouldRedirectTo: "https://shop.example/",
  }),
  row("images-missing-alt", "https://shop.example/a"),
  row("images-missing-alt", "https://shop.example/b"),
  row("duplicate-title", "https://shop.example/a", {
    groupSize: 3,
    otherUrls: ["https://shop.example/b", "https://shop.example/c"],
  }),
];

let root: Root;
let host: HTMLDivElement;
beforeEach(() => {
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  act(() =>
    root.render(
      createElement(
        QueryClientProvider,
        { client: new QueryClient() },
        createElement(IssuesView, {
          checksComplete: true,
          issues,
          pages: [],
          tabs: null,
        }),
      ),
    ),
  );
});
afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

const button = (label: string) =>
  [...host.querySelectorAll("button")].find(
    (b) =>
      b.getAttribute("aria-label") === label ||
      b.textContent?.startsWith(label),
  );
const rowTitles = () =>
  [...host.querySelectorAll("[id^='issue-']")].map((el) => el.id);

it("lists the site-wide fix first, with who does it", () => {
  const plan = host.querySelector("section[aria-labelledby]");
  const items = [...(plan?.querySelectorAll("li") ?? [])].map(
    (li) => li.textContent,
  );
  expect(items[0]).toContain("The site opens with and without www");
  expect(items[0]).toContain("Developer");
  expect(items[0]).toContain("Whole site");
  expect(items.some((text) => text?.includes("1 group (3 pages)"))).toBe(true);
});

it("labels rows by their real scope, not by row count", () => {
  const scope = (type: string) =>
    host.querySelector(`#issue-${type} button`)?.textContent;
  expect(scope("host-not-redirected")).toContain("Whole site");
  expect(scope("duplicate-title")).toContain("1 group (3 pages)");
  expect(scope("images-missing-alt")).toContain("2 pages");
});

it("opens the issue with its evidence from Show pages", () => {
  act(() => button("Show pages: The site opens with and without www")?.click());
  const opened = host.querySelector("#issue-host-not-redirected");
  expect(opened?.textContent).toContain(
    "Should redirect to: https://shop.example/",
  );
  expect(opened?.textContent).not.toContain("Site wide");
});

it("filters the issues by who fixes them", () => {
  expect(rowTitles()).toHaveLength(3);
  act(() => button("Content")?.click());
  // Duplicate titles are rewritten by whoever writes the copy, so they show
  // for Content as well as SEO.
  expect(rowTitles()).toHaveLength(2);
  expect(rowTitles()).toEqual(
    expect.arrayContaining([
      "issue-duplicate-title",
      "issue-images-missing-alt",
    ]),
  );
  act(() => button("Developer")?.click());
  expect(rowTitles()).toEqual(["issue-host-not-redirected"]);
});
