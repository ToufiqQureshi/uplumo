// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type * as Api from "./reportBuilderApi";
import { ReportBuilder } from "./ReportBuilder";
import { getReportOptions, previewReport } from "./reportBuilderApi";
import { click, type } from "@/client/components/domTestKit";

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => <a>{children}</a>,
  useNavigate: () => vi.fn(),
}));
vi.mock("./ReportScheduleDialog", () => ({ ReportScheduleButton: () => null }));
vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));
vi.mock("./reportBuilderApi", async (importOriginal) => ({
  ...(await importOriginal<typeof Api>()),
  previewReport: vi.fn(),
  getReportOptions: vi.fn(),
  listLayouts: vi.fn().mockResolvedValue([]),
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

let host: HTMLDivElement;
let root: Root;

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date", "setTimeout", "clearTimeout"] });
  vi.setSystemTime(new Date("2026-11-20T10:00:00Z"));
  vi.mocked(previewReport)
    .mockReset()
    .mockResolvedValue({
      html: "<p>report</p>",
      skipped: [],
      period: { label: "x", compare: "y" },
    });
  vi.mocked(getReportOptions).mockReset().mockResolvedValue({
    sources: {},
    pages: [],
    keywords: [],
    competitors: [],
    prompts: [],
  });
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  document.body.innerHTML = "";
  vi.useRealTimers();
});

const settle = () =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(2000);
  });

it("reads the preview again only after Apply, with the chosen comparison dates", async () => {
  act(() =>
    root.render(
      <QueryClientProvider client={new QueryClient()}>
        <ReportBuilder projectId="p1" />
      </QueryClientProvider>,
    ),
  );
  await settle();
  expect(previewReport).toHaveBeenCalledTimes(1);
  expect(vi.mocked(previewReport).mock.calls[0][1]).toMatchObject({
    periodDays: 28,
    compare: "previous",
  });

  // Open the dialog and change everything: still nothing is requested.
  const group = document.body.querySelector(
    '[aria-label="Period and comparison"]',
  );
  act(() => group?.querySelector("button")?.click());
  click('[role="radio"]', "Last 7 days");
  click('[role="tab"]', "Compare");
  click('[role="radio"]', "Custom");
  type("Comparison start date", "2026-10-05");
  type("Comparison end date", "2026-10-11");
  await settle();
  expect(previewReport).toHaveBeenCalledTimes(1);
  expect(getReportOptions).toHaveBeenCalledTimes(1);

  // Cancel discards it all.
  click("button", "Cancel");
  await settle();
  expect(previewReport).toHaveBeenCalledTimes(1);

  // Choose again and Apply: exactly one more preview with the payload.
  act(() => group?.querySelector("button")?.click());
  click('[role="radio"]', "Last 7 days");
  click('[role="tab"]', "Compare");
  click('[role="radio"]', "Custom");
  type("Comparison start date", "2026-10-05");
  type("Comparison end date", "2026-10-11");
  click("button", "Apply");
  await settle();
  expect(previewReport).toHaveBeenCalledTimes(2);
  expect(vi.mocked(previewReport).mock.calls[1][1]).toMatchObject({
    periodDays: 7,
    compare: "custom",
    compareStartDate: "2026-10-05",
    compareEndDate: "2026-10-11",
  });
}, 20_000);
