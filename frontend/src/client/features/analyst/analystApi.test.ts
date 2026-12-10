import { expect, it } from "vitest";
import { formatChange, formatCount, formatPeriod } from "./analystApi";

const n = (value: number, previous: number | null) => ({
  label: "Clicks",
  value,
  previous,
  source: "Search Console",
});

it("shows the change only when there is an earlier number", () => {
  expect(formatChange(n(124, 100))).toBe("+24%");
  expect(formatChange(n(80, 100))).toBe("-20%");
  expect(formatChange(n(100, 100))).toBe("0%");
  expect(formatChange(n(5, 0))).toBeNull();
  expect(formatChange(n(5, null))).toBeNull();
});

it("writes counts and periods in plain English", () => {
  expect(formatCount(1240.4)).toBe("1,240");
  expect(formatPeriod("2026-11-06", "2026-12-03")).toBe("6 Nov to 3 Dec 2026");
});
