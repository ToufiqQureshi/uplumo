import { describe, expect, it } from "vitest";
import { previewDocument } from "./ReportPreviewFrame";
import {
  defaultLayout,
  duplicateWidget,
  findWidget,
  move,
  newWidget,
  readyLayout,
  removeWidget,
  updateWidget,
  WIDGET_TYPES,
  widgetCount,
} from "./reportLayout";
import { catalogEntry, SOURCES } from "./widgetCatalog";

describe("report layout", () => {
  it("offers every widget the server knows exactly once", () => {
    const offered = SOURCES.flatMap((s) => s.widgets.map((w) => w.type));
    expect(offered).toHaveLength(WIDGET_TYPES.length);
    expect(new Set(offered)).toEqual(new Set(WIDGET_TYPES));
  });

  it("starts with the report most agencies send, inside the server's limits", () => {
    const layout = defaultLayout("#0b6bcb");
    expect(layout.theme).toEqual({
      accent: "#0b6bcb",
      font: "sans",
      cover: "presentation",
      showChanges: true,
    });
    expect(layout.pages.map((p) => p.title)).toEqual([
      "Summary",
      "AI visibility",
      "Rankings vs competitors",
      "Google Search",
      "Website traffic",
      "Uplumo Analytics",
      "Local visibility",
      "Site health and links",
    ]);
    // Full detail: every widget a source offers, except chosen items,
    // free-form headings and goals, which need the author's input.
    const used = new Set(
      layout.pages.flatMap((p) => p.widgets.map((w) => w.type)),
    );
    const missing = WIDGET_TYPES.filter((t) => !used.has(t));
    expect(new Set(missing)).toEqual(
      new Set(["ga4_chosen_pages", "gsc_chosen_pages", "heading", "goals"]),
    );
    expect(widgetCount(layout)).toBeLessThanOrEqual(60);
    const ids = layout.pages.flatMap((p) => [
      p.id,
      ...p.widgets.map((w) => w.id),
    ]);
    expect(new Set(ids).size).toBe(ids.length);
    for (const id of ids) expect(id).toMatch(/^[A-Za-z0-9_-]{1,40}$/);
  });

  it("gives a new widget its catalog defaults", () => {
    const pages = newWidget("gsc_chosen_pages");
    expect(pages.options).toEqual({
      metrics: ["clicks", "impressions", "ctr", "position"],
      view: "table",
      items: [],
    });
    expect(newWidget("text", "Hello").options.text).toBe("Hello");
    expect(newWidget("heading").options.text).toBe(
      catalogEntry("heading").label,
    );
    expect(newWidget("ga4_sources_trend").options).toEqual({});
  });

  it("moves, edits, copies and removes widgets without touching others", () => {
    const layout = defaultLayout();
    const [first, second] = layout.pages[1].widgets;
    expect(move([1, 2, 3], 0, 2)).toEqual([2, 3, 1]);
    expect(move([1, 2, 3], 0, 9)).toEqual([1, 2, 3]);

    const renamed = updateWidget(layout, first.id, (w) => ({
      ...w,
      title: "Clicks",
    }));
    expect(findWidget(renamed, first.id)?.widget.title).toBe("Clicks");
    expect(findWidget(renamed, second.id)?.widget).toBe(second);

    const copied = duplicateWidget(layout, first.id);
    const widgets = copied.pages[1].widgets;
    expect(widgets).toHaveLength(layout.pages[1].widgets.length + 1);
    expect(widgets[1]).toEqual({ ...first, id: widgets[1].id });
    expect(widgets[1].id).not.toBe(first.id);

    expect(findWidget(removeWidget(layout, first.id), first.id)).toBeNull();
    expect(widgetCount(removeWidget(layout, "missing"))).toBe(
      widgetCount(layout),
    );
  });
});

describe("preview frame", () => {
  const html =
    "<!doctype html><html><head><title>R</title></head><body></body></html>";

  it("shows only the open page and outlines the selected widget, with the report CSP", () => {
    const doc = previewDocument(html, "p-1", "w-2");
    expect(doc).toContain("default-src 'none'");
    expect(doc).not.toContain("frame-ancestors");
    expect(doc).toContain(".page:not(#page-p-1){display:none}");
    expect(doc).toContain("#w-w-2{outline");
  });

  it("cannot be used to inject CSS through an id", () => {
    const doc = previewDocument(html, "x}body{display:none", null);
    expect(doc).toContain(".page:not(#page-xbodydisplaynone)");
  });
});

describe("readyLayout", () => {
  it("leaves out notes and goals that are still being typed", () => {
    const layout = defaultLayout();
    const goals = newWidget("goals");
    goals.options.goals = [
      { metric: "clicks", target: 1200 },
      { metric: "leads", target: 0 },
      { metric: "top10", target: Number.NaN },
    ];
    layout.pages[0].widgets.push(goals);
    layout.notes = [
      { date: "2026-11-12", text: "Site moved" },
      { date: "", text: "No date yet" },
      { date: "2026-11-14", text: "   " },
    ];
    const ready = readyLayout(layout);
    expect(ready.notes).toEqual([{ date: "2026-11-12", text: "Site moved" }]);
    expect(ready.pages[0].widgets.at(-1)?.options.goals).toEqual([
      { metric: "clicks", target: 1200 },
    ]);
    expect(readyLayout(defaultLayout()).notes).toBeUndefined();
    // The builder's own copy is untouched.
    expect(layout.notes).toHaveLength(3);
  });
});
