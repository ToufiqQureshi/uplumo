// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it } from "vitest";
import { SupportPage } from "./SupportPage";
import { supportReportsQueryOptions, type SupportReport } from "./staffApi";

// Owner, 19 Dec 2026: complaints sent from /support did not show in the
// staff console.

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

let host: HTMLDivElement;
let root: Root;

const report: SupportReport = {
  id: "t-1",
  createdAt: "2026-12-19T08:00:00Z",
  kind: "billing",
  description: "I was charged twice.\nPlease check.",
  pagePath: "/billing",
  appVersion: "abc123",
  requestId: "",
  reporterEmail: "owner@example.test",
  organizationId: "org-1",
  organizationName: "Acme",
  screenshotUrl:
    "https://uplumo.com/api/v1/support/screenshots/t-1?exp=1&sig=ab",
  notifiedAt: null,
  emailAttempts: 2,
};

beforeEach(() => {
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

async function show(reports: SupportReport[]) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, staleTime: Infinity } },
  });
  client.setQueryData(supportReportsQueryOptions().queryKey, { reports });
  await act(async () => {
    root.render(
      <QueryClientProvider client={client}>
        <SupportPage />
      </QueryClientProvider>,
    );
  });
}

it("shows each report with who sent it, its screenshot and email status", async () => {
  await show([report]);
  const text = host.textContent ?? "";
  expect(text).toContain("Billing");
  expect(text).toContain("owner@example.test");
  expect(text).toContain("Acme");
  expect(text).toContain("I was charged twice.");
  expect(text).toContain("Email not sent yet (2 tries)");
  expect(host.querySelector("img")?.getAttribute("src")).toBe(
    report.screenshotUrl,
  );
  expect(
    host.querySelector('a[href="mailto:owner@example.test"]'),
  ).not.toBeNull();
});

it("says so when nobody has sent a report", async () => {
  await show([]);
  expect(host.textContent).toContain("No support reports yet.");
  expect(host.querySelector("img")).toBeNull();
});

it("shows no image for a report without a screenshot", async () => {
  await show([
    { ...report, screenshotUrl: "", notifiedAt: "2026-12-19T08:01:00Z" },
  ]);
  expect(host.querySelector("img")).toBeNull();
  expect(host.textContent).toContain("Emailed to support");
});
