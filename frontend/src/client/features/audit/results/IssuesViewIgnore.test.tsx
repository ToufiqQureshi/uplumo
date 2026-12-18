// @vitest-environment happy-dom
import { act, createElement } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { IssuesView } from "./IssuesView";
import { ignoreIssue, unignoreIssue } from "@/client/features/audit/auditApi";

vi.mock("@tanstack/react-router", async (original) => ({
  ...(await original<object>()),
  useParams: () => ({ projectId: "p1" }),
  useNavigate: () => vi.fn(),
}));
vi.mock("@/client/features/audit/auditApi", async (original) => ({
  ...(await original<object>()),
  ignoreIssue: vi.fn(),
  unignoreIssue: vi.fn(),
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const row = (pageUrl: string, issueType: string) => ({
  id: `${issueType}-${pageUrl}`,
  pageId: pageUrl,
  pageUrl,
  issueType,
  severity: "critical" as const,
  detailsJson: null,
});
const a = "https://example.com/a";
const b = "https://example.com/b";

let root: Root;
let host: HTMLDivElement;
function render(
  issues: ReturnType<typeof row>[],
  ignoredIssues: ReturnType<typeof row>[],
) {
  act(() =>
    root.render(
      createElement(
        QueryClientProvider,
        { client: new QueryClient() },
        createElement(IssuesView, {
          checksComplete: true,
          issues,
          ignoredIssues,
          pages: [],
          tabs: null,
        }),
      ),
    ),
  );
}
const button = (text: string | undefined, label?: string) =>
  [...host.querySelectorAll("button")].find((el) =>
    label
      ? el.getAttribute("aria-label") === label
      : el.textContent?.includes(text ?? ""),
  );

beforeEach(() => {
  vi.mocked(ignoreIssue).mockResolvedValue({ status: "ignored" });
  vi.mocked(unignoreIssue).mockResolvedValue({ status: "restored" });
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});
afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.clearAllMocks();
});

it("shows page counts without ignored pages and an Ignored (N) section", () => {
  render([row(a, "missing-title")], [row(b, "missing-title")]);
  expect(host.textContent).toContain("1 page");
  act(() => button("Missing title tag")?.click());
  expect(button(undefined, `Ignore: ${a}`)).toBeDefined();
  // Collapsed until opened.
  expect(button(undefined, `Restore: ${b}`)).toBeUndefined();
  act(() => button("Ignored (1)")?.click());
  expect(button(undefined, `Restore: ${b}`)).toBeDefined();
});

it("ignores one page with a single non-retried request", async () => {
  render([row(a, "missing-title")], []);
  act(() => button("Missing title tag")?.click());
  await act(async () => button(undefined, `Ignore: ${a}`)?.click());
  expect(ignoreIssue).toHaveBeenCalledTimes(1);
  expect(ignoreIssue).toHaveBeenCalledWith({
    data: { projectId: "p1", issueType: "missing-title", pageUrl: a },
  });
});

it("moves an issue with every page ignored to a collapsed group and restores it", async () => {
  render([row(a, "missing-h1")], [row(b, "missing-title")]);
  expect(host.textContent).toContain("Ignored issues (1)");
  expect(host.textContent).not.toContain("Missing title tag");
  act(() => button("Ignored issues (1)")?.click());
  expect(host.textContent).toContain("Missing title tag");
  act(() => button("Missing title tag")?.click());
  act(() => button("Ignored (1)")?.click());
  await act(async () => button(undefined, `Restore: ${b}`)?.click());
  expect(unignoreIssue).toHaveBeenCalledWith({
    data: { projectId: "p1", issueType: "missing-title", pageUrl: b },
  });
});
