import { expect, it } from "vitest";
import { formatCount, formatPeriod } from "./analystApi";

it("writes counts and periods in plain English", () => {
  expect(formatCount(1240.4)).toBe("1,240");
  expect(formatPeriod("2026-11-06", "2026-12-03")).toBe("6 Nov to 3 Dec 2026");
});
