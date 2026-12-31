// @vitest-environment happy-dom
import { act, createElement } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { getAuditLighthouseIssues } from "@/client/features/audit/auditApi";
import { ResultsView } from "./ResultsView";
import type { AuditResultsData } from "./types";

vi.mock("@tanstack/react-router", async (original) => ({
  ...(await original<object>()),
  Link: ({ children }: { children: unknown }) => children,
  useParams: () => ({ projectId: "p1" }),
  useNavigate: () => vi.fn(),
}));
vi.mock("@/client/features/audit/auditApi", async (original) => ({
  ...(await original<object>()),
  listIgnoredIssues: vi.fn(async () => ({ ignored: [] })),
  getAuditLighthouseIssues: vi.fn(),
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
// Cards below the stats read their own data; this test does not need it.
vi.stubGlobal(
  "fetch",
  vi.fn(() => new Promise(() => {})),
);

const issue = (issueType: string, severity: "critical" | "info") => ({
  id: issueType,
  pageId: null,
  pageUrl: "https://example.test/",
  issueType,
  severity,
  detailsJson: null,
});

function data(issues: ReturnType<typeof issue>[]): AuditResultsData {
  return {
    audit: {
      id: "audit",
      startUrl: "https://example.test",
      status: "completed",
      pagesCrawled: 1,
      pagesTotal: 1,
      startedAt: "2026-12-11T00:00:00Z",
      completedAt: "2026-12-11T00:01:00Z",
      config: {
        maxPages: 10,
        lighthouseStrategy: "none",
        renderJavaScript: false,
      },
    },
    pages: [],
    lighthouse: [],
    issues,
  };
}

let root: Root;
let host: HTMLDivElement;
beforeEach(() => {
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});
afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

function render(results: AuditResultsData) {
  act(() =>
    root.render(
      createElement(
        QueryClientProvider,
        { client: new QueryClient() },
        createElement(ResultsView, {
          projectId: "p1",
          data: results,
          tab: "issues",
          onTabChange: () => {},
          siteBlocked: false,
        }),
      ),
    ),
  );
  return host.textContent ?? "";
}

it("shows queued external checks as a notice, not as an issue", () => {
  const text = render(
    data([
      issue("missing-title", "critical"),
      issue("external-checks-pending", "info"),
    ]),
  );
  expect(text).toContain("still being checked");
  expect(text).not.toContain("External link checks are queued");
  expect(text).toMatch(/Issues found\s*1/);
});

it("shows no notice when the checks are done", () => {
  expect(render(data([issue("missing-title", "critical")]))).not.toContain(
    "still being checked",
  );
});

it("keeps crawl and provider results on one page and loads speed details on demand", async () => {
  const fetchDetails = vi.mocked(getAuditLighthouseIssues);
  fetchDetails.mockResolvedValue({
    id: "speed-1",
    finalUrl: "https://example.test/contact",
    strategy: "mobile",
    createdAt: "2026-12-11T00:00:00Z",
    hasIssueDetails: true,
    scores: null,
    metrics: null,
    fieldData: {
      status: "available",
      scope: "origin",
      source: "crux",
      metrics: [
        {
          key: "lcp",
          percentile: 2000,
          category: "good",
          good: 0.8,
          needsImprovement: 0.15,
          poor: 0.05,
        },
      ],
    },
    issues: [],
  });
  const results = data([issue("missing-title", "critical")]);
  results.lighthouse = [
    {
      id: "speed-1",
      pageId: "page-1",
      url: "https://example.test/contact",
      strategy: "mobile",
      performanceScore: 85,
      accessibilityScore: 90,
      bestPracticesScore: 95,
      seoScore: 100,
      lcpMs: 3000,
      cls: null,
      inpMs: null,
      ttfbMs: null,
      errorMessage: null,
      hasPayload: true,
      payloadSizeBytes: null,
    },
  ];
  render(results);
  expect(host.querySelector("#audit-issues")).not.toBeNull();
  expect(host.querySelector("#audit-pages")).not.toBeNull();
  expect(host.querySelector("#audit-performance")?.textContent).toContain(
    "/contact",
  );
  expect(host.querySelector("#audit-sources")).not.toBeNull();
  expect(fetchDetails).not.toHaveBeenCalled();

  const detailsButton = [...host.querySelectorAll("button")].find(
    (button) => button.textContent === "View details",
  );
  await act(async () => detailsButton?.click());
  await act(async () => {
    await vi.waitFor(() =>
      expect(host.textContent).toContain("Real visitors, last 28 days"),
    );
  });
  expect(fetchDetails).toHaveBeenCalledExactlyOnceWith({
    data: { projectId: "p1", resultId: "speed-1" },
  });
  expect(host.querySelector("#audit-issues")).not.toBeNull();
});
