// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import {
  DateRangeDialog,
  type CompareOption,
  type DateRangeErrors,
  type DateRangeValue,
  type PeriodChoice,
  type PeriodPreset,
} from "./DateRangeDialog";
import { formatDateRange, windowBefore } from "@/client/lib/dateWindows";
import { buttonNamed, click, named, type } from "./domTestKit";

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

let host: HTMLDivElement;
let root: Root;
const onApply = vi.fn();

const presets: PeriodPreset[] = [
  {
    key: "28",
    label: "Last 28 days",
    dates: { startDate: "2026-11-01", endDate: "2026-11-28" },
  },
  {
    key: "7",
    label: "Last 7 days",
    dates: { startDate: "2026-11-22", endDate: "2026-11-28" },
  },
  {
    key: "month",
    label: "Last month",
    dates: { startDate: "2026-10-01", endDate: "2026-10-31" },
  },
  {
    key: "gone",
    label: "This month",
    dates: { startDate: "2026-12-01", endDate: "2026-12-01" },
    disabledReason: "No day with final data yet.",
  },
];

const words = (key: string) =>
  key === "month"
    ? "last month"
    : key === "custom"
      ? "this period"
      : `last ${key} days`;

function compareOptions(period: PeriodChoice): CompareOption[] {
  const earlier = windowBefore(period);
  return [
    {
      mode: "previous",
      label: `Compare ${words(period.key)} to previous period`,
      dates: earlier,
    },
    {
      mode: "year",
      label: `Compare ${words(period.key)} year over year`,
      dates: {
        startDate: period.startDate.replace("2026", "2025"),
        endDate: period.endDate.replace("2026", "2025"),
      },
    },
    {
      mode: "month",
      label: "Compare with the previous month",
      dates: { startDate: "2026-09-01", endDate: "2026-09-30" },
      preferred: period.key === "month",
    },
    { mode: "custom", label: "Custom", custom: true, dates: earlier },
  ];
}

function validate(value: DateRangeValue): DateRangeErrors {
  return {
    compare:
      value.compare.endDate >= value.period.startDate
        ? "The comparison must end before the period starts."
        : null,
  };
}

const applied: DateRangeValue = {
  period: { key: "28", startDate: "2026-11-01", endDate: "2026-11-28" },
  compare: { mode: "previous", startDate: "2026-10-04", endDate: "2026-10-31" },
};

beforeEach(() => {
  onApply.mockReset();
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  act(() =>
    root.render(
      <DateRangeDialog
        value={applied}
        presets={presets}
        compareOptions={compareOptions}
        periodBounds={{ max: "2026-11-28" }}
        validate={validate}
        onApply={onApply}
      />,
    ),
  );
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  document.body.innerHTML = "";
});

const open = () => {
  const trigger = host.querySelector("button");
  if (!trigger) throw new Error("no trigger");
  act(() => trigger.click());
};
const checked = (name: string) =>
  named('[role="radio"]', name).getAttribute("aria-checked");

it("shows the period and what it is compared with, and opens without applying", () => {
  const trigger = host.querySelector("button");
  expect(trigger?.textContent).toContain(formatDateRange(applied.period));
  expect(trigger?.textContent).toContain(
    `vs ${formatDateRange(applied.compare)}`,
  );
  open();
  expect(document.body.textContent).toContain("Date range");
  expect(checked("Last 28 days")).toBe("true");
  expect(onApply).not.toHaveBeenCalled();
});

it("applies nothing until Apply, then once", () => {
  open();
  click('[role="radio"]', "Last 7 days");
  click('[role="tab"]', "Compare");
  click('[role="radio"]', "Compare last 7 days year over year");
  expect(onApply).not.toHaveBeenCalled();
  click("button", "Apply");
  expect(onApply).toHaveBeenCalledTimes(1);
  expect(onApply).toHaveBeenCalledWith({
    period: { key: "7", startDate: "2026-11-22", endDate: "2026-11-28" },
    compare: { mode: "year", startDate: "2025-11-22", endDate: "2025-11-28" },
  });
});

it("Cancel discards the draft", () => {
  open();
  click('[role="radio"]', "Last 7 days");
  click("button", "Cancel");
  expect(onApply).not.toHaveBeenCalled();
  open();
  expect(checked("Last 28 days")).toBe("true");
  expect(checked("Last 7 days")).toBe("false");
});

it("names the comparison from the chosen period, with its dates", () => {
  open();
  click('[role="radio"]', "Last month");
  click('[role="tab"]', "Compare");
  expect(checked("Compare with the previous month")).toBe("true");
  expect(document.body.textContent).toContain(
    "Compare last month year over year",
  );
  expect(document.body.textContent).toContain(
    formatDateRange({ startDate: "2025-10-01", endDate: "2025-10-31" }),
  );
});

it("keeps the kind of comparison when the period changes", () => {
  open();
  click('[role="tab"]', "Compare");
  click('[role="radio"]', "Compare last 28 days year over year");
  click('[role="tab"]', "Date range");
  click('[role="radio"]', "Last 7 days");
  click('[role="tab"]', "Compare");
  expect(checked("Compare last 7 days year over year")).toBe("true");
});

it("shows a preset that cannot be chosen greyed out with its reason", () => {
  open();
  expect(document.body.textContent).toContain("No day with final data yet.");
  click('[role="radio"]', "This month");
  expect(checked("Last 28 days")).toBe("true");
});

it("takes typed dates for a custom period and applies them as custom", () => {
  open();
  click('[role="radio"]', "Custom");
  type("Period start date", "2026-11-10");
  type("Period end date", "2026-11-20");
  expect(checked("Custom")).toBe("true");
  click("button", "Apply");
  expect(onApply).toHaveBeenCalledWith(
    expect.objectContaining({
      period: { key: "custom", startDate: "2026-11-10", endDate: "2026-11-20" },
    }),
  );
});

it("takes typed dates for a custom comparison and keeps them when the period changes", () => {
  open();
  click('[role="tab"]', "Compare");
  click('[role="radio"]', "Custom");
  type("Comparison start date", "2026-09-01");
  type("Comparison end date", "2026-09-28");
  click('[role="tab"]', "Date range");
  click('[role="radio"]', "Last 7 days");
  click("button", "Apply");
  expect(onApply).toHaveBeenCalledWith({
    period: { key: "7", startDate: "2026-11-22", endDate: "2026-11-28" },
    compare: { mode: "custom", startDate: "2026-09-01", endDate: "2026-09-28" },
  });
});

it("shows both date ranges and labels the custom comparison fields", () => {
  open();
  click('[role="tab"]', "Compare");
  click('[role="radio"]', "Custom");
  expect(document.body.textContent).toContain("Report dates");
  expect(document.body.textContent).toContain("Compare with");
  expect(document.body.textContent).toContain(formatDateRange(applied.period));
  expect(
    document.body.querySelectorAll('input[placeholder="YYYY-MM-DD"]'),
  ).toHaveLength(2);
  expect(document.body.textContent).toContain("Start date");
  expect(document.body.textContent).toContain("End date");
});

it("picks a date from the in-app calendar and keeps days after the data limit off", () => {
  open();
  click('[role="radio"]', "Custom");
  click("button", "Pick period end date");
  const dayButton = (day: string) =>
    document.body.querySelector<HTMLButtonElement>(
      `[data-day="${day}"] button`,
    );
  expect(dayButton("2026-11-29")?.disabled).toBe(true);
  const end = dayButton("2026-11-21");
  expect(end).not.toBeNull();
  act(() => end?.click());
  expect(onApply).not.toHaveBeenCalled();
  click("button", "Apply");
  expect(onApply).toHaveBeenCalledWith(
    expect.objectContaining({
      period: { key: "custom", startDate: "2026-11-01", endDate: "2026-11-21" },
    }),
  );
});

it("drops a custom comparison the new period overlaps", () => {
  open();
  click('[role="tab"]', "Compare");
  click('[role="radio"]', "Custom");
  type("Comparison start date", "2026-10-20");
  type("Comparison end date", "2026-10-31");
  click('[role="tab"]', "Date range");
  click('[role="radio"]', "Last month");
  click('[role="tab"]', "Compare");
  expect(checked("Compare with the previous month")).toBe("true");
});

it("shows the validator's message and keeps Apply off until it is fixed", () => {
  open();
  click('[role="tab"]', "Compare");
  click('[role="radio"]', "Custom");
  type("Comparison start date", "2026-10-20");
  type("Comparison end date", "2026-11-10");
  expect(document.body.querySelector('[role="alert"]')?.textContent).toBe(
    "The comparison must end before the period starts.",
  );
  const apply = buttonNamed("Apply");
  expect(apply.disabled).toBe(true);
  click("button", "Apply");
  expect(onApply).not.toHaveBeenCalled();
  type("Comparison end date", "2026-10-31");
  expect(document.body.querySelector('[role="alert"]')).toBeNull();
  expect(buttonNamed("Apply").disabled).toBe(false);
});

it("never applies an impossible date even when the validator allows it", () => {
  open();
  click('[role="radio"]', "Custom");
  type("Period end date", "2026-02-30");
  expect(document.body.querySelector('[role="alert"]')?.textContent).toContain(
    "valid start and end dates",
  );
  expect(buttonNamed("Apply").disabled).toBe(true);
});
