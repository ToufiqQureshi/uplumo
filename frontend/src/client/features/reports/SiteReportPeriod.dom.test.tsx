// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ReportDateRange } from "./SiteReportPeriod";
import {
  buttonNamed,
  click,
  named,
  type,
} from "@/client/components/domTestKit";

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

let host: HTMLDivElement;
let root: Root;
const onApply = vi.fn();

beforeEach(() => {
  onApply.mockReset();
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-11-20T10:00:00Z"));
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  document.body.innerHTML = "";
  vi.useRealTimers();
});

function show(
  period: Parameters<typeof ReportDateRange>[0]["period"] = { key: 28 },
  compare: Parameters<typeof ReportDateRange>[0]["compare"] = {
    mode: "previous",
  },
) {
  act(() =>
    root.render(
      <ReportDateRange period={period} compare={compare} onApply={onApply} />,
    ),
  );
  act(() => host.querySelector("button")?.click());
}

it("applies a preset period and a year-over-year comparison in one go", () => {
  show();
  click('[role="radio"]', "Last 7 days");
  click('[role="tab"]', "Compare");
  click('[role="radio"]', "Compare last 7 days year over year");
  expect(onApply).not.toHaveBeenCalled();
  click("button", "Apply");
  expect(onApply).toHaveBeenCalledTimes(1);
  expect(onApply).toHaveBeenCalledWith({ key: 7 }, { mode: "year" });
});

it("moves a calendar month to the month comparison, and applies custom dates", () => {
  show();
  click('[role="radio"]', "Last month");
  click('[role="tab"]', "Compare");
  expect(
    named(
      '[role="radio"]',
      "Compare last month with the previous month",
    ).getAttribute("aria-checked"),
  ).toBe("true");
  click('[role="radio"]', "Custom");
  type("Comparison start date", "2026-08-01");
  type("Comparison end date", "2026-08-31");
  click("button", "Apply");
  expect(onApply).toHaveBeenCalledWith(
    { key: "last-month", startDate: "2026-10-01", endDate: "2026-10-31" },
    { mode: "custom", startDate: "2026-08-01", endDate: "2026-08-31" },
  );
});

it("refuses comparison dates the server would refuse, before Apply", () => {
  show({ key: 7 });
  click('[role="tab"]', "Compare");
  click('[role="radio"]', "Custom");
  type("Comparison start date", "2026-09-01");
  type("Comparison end date", "2026-10-31");
  expect(document.body.querySelector('[role="alert"]')?.textContent).toContain(
    "at most 3 days longer",
  );
  expect(buttonNamed("Apply").disabled).toBe(true);
});

it("greys out the month comparison for a range longer than a month", () => {
  show({ key: 90 });
  click('[role="tab"]', "Compare");
  expect(document.body.textContent).toContain("longer than a month");
  click('[role="radio"]', "Compare last 90 days with the previous month");
  expect(
    named(
      '[role="radio"]',
      "Compare last 90 days to previous period",
    ).getAttribute("aria-checked"),
  ).toBe("true");
});

it("keeps This month off until the month has a day with final data", () => {
  vi.setSystemTime(new Date("2026-11-02T10:00:00Z"));
  show();
  expect(document.body.textContent).toContain(
    "Google data is ready three days",
  );
  click('[role="radio"]', "This month");
  click("button", "Apply");
  expect(onApply).toHaveBeenCalledWith({ key: 28 }, { mode: "previous" });
});
