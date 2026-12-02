// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type * as Api from "./reportBuilderApi";
import { ReportBuilder } from "./ReportBuilder";
import {
  generateReport,
  getReportOptions,
  loadReport,
  previewReport,
} from "./reportBuilderApi";
import { defaultLayout, newWidget, type Layout } from "./reportLayout";
import { click, named, type } from "@/client/components/domTestKit";

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => <a>{children}</a>,
  useNavigate: () => vi.fn(),
}));
const scheduled = vi.hoisted((): { layout?: Layout } => ({}));
vi.mock("./ReportScheduleDialog", () => ({
  ReportScheduleButton: ({ layout }: { layout: Layout }) => {
    scheduled.layout = layout;
    return null;
  },
}));
vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));
vi.mock("./reportBuilderApi", async (importOriginal) => ({
  ...(await importOriginal<typeof Api>()),
  previewReport: vi.fn(),
  getReportOptions: vi.fn(),
  loadReport: vi.fn(),
  generateReport: vi.fn(),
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
    .mockImplementation((_projectId, input) =>
      Promise.resolve({
        html: "<p>report</p>",
        skipped: [],
        period: { label: "x", compare: "y" },
        text: autoText(input.layout),
      }),
    );
  vi.mocked(loadReport).mockReset();
  vi.mocked(generateReport).mockReset().mockResolvedValue({
    reportId: "r1",
    title: "t",
    shareToken: null,
    skipped: [],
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

/** What the server writes from the numbers: one line per summary widget and
 *  a sentence per page. */
function autoText(layout: Layout) {
  const widgets: Record<string, Api.AutoText["widgets"][string]> = {};
  const pages: Record<string, string> = {};
  for (const page of layout.pages) {
    pages[page.id] = `Clicks rose on ${page.title}.`;
    for (const w of page.widgets) {
      if (w.type === "summary")
        widgets[w.id] = [
          {
            title: "At a glance",
            lines: [{ tone: "up", title: "Clicks grew 7 → 8" }],
          },
        ];
    }
  }
  return { widgets, pages };
}

function lastPreviewLayout() {
  return vi.mocked(previewReport).mock.calls.at(-1)?.[1].layout;
}

function selectWidget(label: string) {
  const button = [...document.body.querySelectorAll("button")].find((b) =>
    b.textContent?.startsWith(label),
  );
  if (!button) throw new Error(`no widget ${label}`);
  act(() => button.click());
}

function typeText(name: string, value: string) {
  const area = named("textarea, input", name);
  act(() => {
    const proto =
      area instanceof HTMLTextAreaElement
        ? HTMLTextAreaElement.prototype
        : HTMLInputElement.prototype;
    /* oxlint-disable typescript-eslint(unbound-method) */
    Object.getOwnPropertyDescriptor(proto, "value")?.set?.call(area, value);
    /* oxlint-enable typescript-eslint(unbound-method) */
    area.dispatchEvent(new Event("input", { bubbles: true }));
  });
}

it("lets the author rewrite the summary, comment on a widget and replace a page sentence", async () => {
  act(() =>
    root.render(
      <QueryClientProvider client={new QueryClient()}>
        <ReportBuilder projectId="p1" />
      </QueryClientProvider>,
    ),
  );
  await settle();
  selectWidget("What happened");
  click("button", "Edit the words");
  typeText("Line 1 under heading 1", "Bookings grew after the Diwali offer");
  typeText("Comment for the client", "The dip on 12 Nov was the site move.");
  typeText(
    `Sentence under ${defaultLayout().pages[0].title}`,
    "Our own opening line.",
  );
  await settle();
  const layout = lastPreviewLayout();
  const summary = layout?.pages[0].widgets.find((w) => w.type === "summary");
  expect(summary?.options).toMatchObject({
    edited: true,
    note: "The dip on 12 Nov was the site move.",
    lines: [
      {
        title: "At a glance",
        lines: [{ tone: "up", title: "Bookings grew after the Diwali offer" }],
      },
    ],
  });
  expect(layout?.pages[0].intro).toBe("Our own opening line.");

  // Back to the numbers' words.
  click("button", "Use the numbers' words");
  await settle();
  const reset = lastPreviewLayout()?.pages[0].widgets.find(
    (w) => w.type === "summary",
  );
  expect(reset?.options.edited).toBe(false);
  expect(reset?.options.lines).toBeUndefined();
}, 20_000);

it("opens a saved report and updates it in place", async () => {
  const layout = defaultLayout();
  vi.mocked(loadReport).mockResolvedValue({
    reportId: "r9",
    title: "Shalimar · November",
    periodDays: 0,
    startDate: "2026-11-01",
    endDate: "2026-11-17",
    compare: "custom",
    compareStartDate: "2026-10-15",
    compareEndDate: "2026-10-31",
    layout,
  });
  act(() =>
    root.render(
      <QueryClientProvider client={new QueryClient()}>
        <ReportBuilder projectId="p1" editReportId="r9" />
      </QueryClientProvider>,
    ),
  );
  await settle();
  expect(loadReport).toHaveBeenCalledWith("p1", "r9");
  expect(named("input", "Report title")).toHaveProperty(
    "value",
    "Shalimar · November",
  );
  expect(vi.mocked(previewReport).mock.calls[0][1]).toMatchObject({
    startDate: "2026-11-01",
    endDate: "2026-11-17",
    compare: "custom",
    compareStartDate: "2026-10-15",
    compareEndDate: "2026-10-31",
  });
  click("button", "Update report");
  click('[role="dialog"] button', "Update report");
  await settle();
  expect(generateReport).toHaveBeenCalledTimes(1);
  expect(vi.mocked(generateReport).mock.calls[0][1]).toMatchObject({
    reportId: "r9",
    title: "Shalimar · November",
  });
}, 20_000);

it("explains when a report cannot be opened in the builder", async () => {
  vi.mocked(loadReport).mockRejectedValue(
    new Error("This report was not made with the report builder."),
  );
  act(() =>
    root.render(
      <QueryClientProvider client={new QueryClient()}>
        <ReportBuilder projectId="p1" editReportId="old" />
      </QueryClientProvider>,
    ),
  );
  await settle();
  expect(document.body.textContent).toContain(
    "This report was not made with the report builder.",
  );
  expect(previewReport).not.toHaveBeenCalled();
});

it("sends goals and chart notes once they are complete", async () => {
  const layout = defaultLayout();
  layout.pages[0].widgets.push(newWidget("goals"));
  vi.mocked(loadReport).mockResolvedValue({
    reportId: "r1",
    title: "Goals",
    periodDays: 28,
    compare: "previous",
    layout,
  });
  act(() =>
    root.render(
      <QueryClientProvider client={new QueryClient()}>
        <ReportBuilder projectId="p1" editReportId="r1" />
      </QueryClientProvider>,
    ),
  );
  await settle();
  selectWidget("Goals");
  click("button", "Add goal");
  await settle();
  const goals = () =>
    lastPreviewLayout()?.pages[0].widgets.find((w) => w.type === "goals")
      ?.options.goals;
  expect(goals()).toEqual([]); // no target yet: nothing to check
  typeText("Goal 1 target", "1200");
  await settle();
  expect(goals()).toEqual([{ metric: "clicks", target: 1200 }]);

  click("button", "Chart notes");
  click("button", "Add note");
  typeText("Note 1 text", "Site moved to the new design");
  await settle();
  expect(lastPreviewLayout()?.notes).toBeUndefined(); // no date yet
  typeText("Note 1 date", "2026-11-12");
  await settle();
  expect(lastPreviewLayout()?.notes).toEqual([
    { date: "2026-11-12", text: "Site moved to the new design" },
  ]);
  // The monthly email gets the design: whole goals, no one-off notes.
  expect(scheduled.layout).toMatchObject({ notes: undefined });
  expect(
    scheduled.layout?.pages[0].widgets.find((w) => w.type === "goals")?.options
      .goals,
  ).toEqual([{ metric: "clicks", target: 1200 }]);
}, 20_000);
