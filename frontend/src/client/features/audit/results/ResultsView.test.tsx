// @vitest-environment happy-dom
import { act, createElement } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { auditResultsSchema } from "@/client/features/audit/auditApi";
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

function render(issues: ReturnType<typeof issue>[]) {
  act(() =>
    root.render(
      createElement(
        QueryClientProvider,
        { client: new QueryClient() },
        createElement(ResultsView, {
          projectId: "p1",
          data: data(issues),
          tab: "issues",
          onTabChange: () => {},
        }),
      ),
    ),
  );
  return host.textContent ?? "";
}

it("shows queued external checks as a notice, not as an issue", () => {
  const text = render([
    issue("missing-title", "critical"),
    issue("external-checks-pending", "info"),
  ]);
  expect(text).toContain("still being checked");
  expect(text).not.toContain("External link checks are queued");
  expect(text).toMatch(/Issues found\s*1/);
});

it("shows no notice when the checks are done", () => {
  expect(render([issue("missing-title", "critical")])).not.toContain(
    "still being checked",
  );
});

it("accepts saved free-plan results with homepage Lighthouse checks", () => {
  const report = data([]);
  report.audit.config.lighthouseStrategy = "homepage";
  expect(auditResultsSchema.parse(report).audit.config.lighthouseStrategy).toBe(
    "homepage",
  );
});

it("shows unavailable measurements and withholds readiness for limited reports", () => {
  const text = render([]);
  expect(text).toContain("This report has limited coverage");
  expect(text).toMatch(/Avg response\s*Unavailable/);
  expect(text).not.toContain("AI readiness");
});
