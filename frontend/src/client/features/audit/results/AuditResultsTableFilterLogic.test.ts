import { describe, it, expect } from "vitest";
import { cycleSortOrder } from "./AuditResultsTableFilterLogic";

describe("cycleSortOrder", () => {
  it("cycles through ascending, descending, and default for a column", () => {
    const columnId = "wordCount";
    const defaultSort = [{ id: "url", desc: false }];

    // First click: start with ascending sort on Words column
    const afterFirst = cycleSortOrder(columnId, defaultSort);
    expect(afterFirst).toEqual([{ id: columnId, desc: false }]);

    // Second click: switch to descending sort
    const afterSecond = cycleSortOrder(columnId, afterFirst);
    expect(afterSecond).toEqual([{ id: columnId, desc: true }]);

    // Third click: reset to default (URL ascending)
    const afterThird = cycleSortOrder(columnId, afterSecond);
    expect(afterThird).toEqual([{ id: "url", desc: false }]);
  });

  it("starts ascending when no sort is active on the column", () => {
    const result = cycleSortOrder("responseTimeMs", [
      { id: "url", desc: false },
    ]);
    expect(result).toEqual([{ id: "responseTimeMs", desc: false }]);
  });

  it("cycles back to default when sorting descending", () => {
    const result = cycleSortOrder("h1Count", [{ id: "h1Count", desc: true }]);
    expect(result).toEqual([{ id: "url", desc: false }]);
  });
});
