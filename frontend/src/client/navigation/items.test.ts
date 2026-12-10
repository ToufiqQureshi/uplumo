import { describe, expect, it } from "vitest";
import { getProjectNavGroups } from "@/client/navigation/items";

describe("getProjectNavGroups", () => {
  const items = getProjectNavGroups("p1").flatMap((group) => group.items);
  const pages = items.flatMap((item) => item.tabs ?? [item]);

  it("keeps every page reachable exactly once from the sidebar or a tab", () => {
    const routes = pages.map((page) => String(page.link.to));
    expect(new Set(routes).size).toBe(routes.length);
    expect(routes).toHaveLength(17);
    expect(routes).not.toContain("/p/$projectId/sam");
  });

  it("links GrowMy and Fix it from the sidebar", () => {
    const rows = items.map((item) => String(item.link.to));
    expect(rows).toContain("/p/$projectId/growmy");
    expect(rows).toContain("/p/$projectId/fix-it");
  });

  it("shows twelve sidebar rows", () => {
    // Keyword research is a tab of Content Editor; domain lookup and
    // backlinks are tabs of Rank Tracking.
    expect(items).toHaveLength(12);
  });

  it("opens a tabbed row on its first tab", () => {
    for (const item of items.filter((row) => row.tabs)) {
      expect(item.link.to).toBe(item.tabs![0].link.to);
    }
  });
});
