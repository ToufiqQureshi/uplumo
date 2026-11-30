// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { CompareWith, SiteReportPeriod } from "./SiteReportPeriod";

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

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
  vi.useRealTimers();
});

function button(label: string) {
  const found = [...host.querySelectorAll("button")].find(
    (b) => b.textContent?.trim() === label,
  );
  if (!found) throw new Error(`no ${label} button`);
  return found;
}

it("sends the chosen comparison and marks it pressed", () => {
  const onChange = vi.fn();
  act(() => root.render(<CompareWith value="previous" onChange={onChange} />));
  expect(button("Previous period").getAttribute("aria-pressed")).toBe("true");
  act(() => button("Same period last year").click());
  expect(onChange).toHaveBeenCalledWith("year");
  act(() => button("Previous month").click());
  expect(onChange).toHaveBeenLastCalledWith("month");
});

it("offers This month only once the month has a day with final data", () => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-11-02T10:00:00Z"));
  const onChange = vi.fn();
  act(() =>
    root.render(<SiteReportPeriod period={{ key: 28 }} onChange={onChange} />),
  );
  expect(button("This month").disabled).toBe(true);
  act(() => button("Last month").click());
  expect(onChange).toHaveBeenCalledWith({
    key: "last-month",
    startDate: "2026-10-01",
    endDate: "2026-10-31",
  });

  vi.setSystemTime(new Date("2026-11-20T10:00:00Z"));
  act(() =>
    root.render(<SiteReportPeriod period={{ key: 7 }} onChange={onChange} />),
  );
  expect(button("This month").disabled).toBe(false);
  act(() => button("This month").click());
  expect(onChange).toHaveBeenLastCalledWith({
    key: "this-month",
    startDate: "2026-11-01",
    endDate: "2026-11-17",
  });
});
