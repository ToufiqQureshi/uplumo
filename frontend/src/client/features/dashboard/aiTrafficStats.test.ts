import { describe, expect, it } from "vitest";
import { aiLeadVisitors } from "./aiTrafficStats";

describe("aiLeadVisitors", () => {
  it("returns 0 for empty sourceLeads", () => {
    expect(aiLeadVisitors([])).toBe(0);
  });

  it("returns 0 when ai channel is not in sourceLeads", () => {
    expect(
      aiLeadVisitors([
        { channel: "search", visitors: 100, leadVisitors: 10 },
        { channel: "social", visitors: 50, leadVisitors: 5 },
      ]),
    ).toBe(0);
  });

  it("returns leadVisitors for ai channel", () => {
    expect(
      aiLeadVisitors([
        { channel: "search", visitors: 100, leadVisitors: 10 },
        { channel: "ai", visitors: 30, leadVisitors: 3 },
        { channel: "social", visitors: 50, leadVisitors: 5 },
      ]),
    ).toBe(3);
  });
});
