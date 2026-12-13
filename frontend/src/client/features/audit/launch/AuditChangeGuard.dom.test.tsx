// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it } from "vitest";
import type { AuditHistory } from "@/client/features/audit/auditApi";
import { AuditChangeGuard } from "./AuditChangeGuard";

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const audit = (id: string, startedAt: string): AuditHistory[number] => ({
  id,
  startUrl: "https://example.com",
  status: "completed",
  pagesCrawled: 10,
  pagesTotal: 10,
  ranLighthouse: false,
  startedAt,
  completedAt: startedAt,
});

let host: HTMLDivElement;
let root: Root;

beforeEach(() => {
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

function show(history: AuditHistory) {
  act(() =>
    root.render(
      <QueryClientProvider client={new QueryClient()}>
        <AuditChangeGuard projectId="p1" history={history} />
      </QueryClientProvider>,
    ),
  );
}

it("shows nothing until two audits of the same start URL can be compared", () => {
  show([]);
  expect(host.textContent).toBe("");
  show([audit("a1", "2026-12-10T08:00:00Z")]);
  expect(host.textContent).toBe("");
  show([
    audit("a2", "2026-12-11T08:00:00Z"),
    audit("a1", "2026-12-10T08:00:00Z"),
  ]);
  expect(host.textContent).toContain("SEO change guard");
  expect(host.textContent).toContain("Compare audits");
});
