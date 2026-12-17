// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type * as AgentApi from "./growmyAgentApi";
import {
  approveTask,
  dismissTask,
  getReport,
  getTasks,
  writeReport,
  type Report,
  type Task,
} from "./growmyAgentApi";
import { Health } from "./GrowMyHealth";
import { GrowMyReport } from "./GrowMyReport";
import { GrowMyWork } from "./GrowMyWork";

const navigate = vi.fn();
vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => navigate,
}));
vi.mock("./growmyAgentApi", async (importOriginal) => ({
  ...(await importOriginal<typeof AgentApi>()),
  getReport: vi.fn(),
  writeReport: vi.fn(),
  getTasks: vi.fn(),
  approveTask: vi.fn(),
  dismissTask: vi.fn(),
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const report: Report = {
  week: "2026-W50",
  generatedAt: "2026-12-07T08:00:00Z",
  periodStart: "2026-11-08",
  periodEnd: "2026-12-05",
  headline: "Clicks are up 20%.",
  summary: "Clicks rose because the pricing page climbed. Fix its title first.",
  numbers: [
    { label: "Clicks", value: 120, previous: 100, source: "Search Console" },
  ],
  findings: [
    {
      group: "action",
      kind: "losing_page",
      title: "Rewrite the pricing title",
      detail: "It lost 20 clicks.",
      path: "/p/p1/fix-it",
      why: "Pricing is where buyers decide.",
      next: "Rewrite its title in Fix it.",
    },
    {
      group: "win",
      kind: "traffic_up",
      title: "Blog traffic rose",
      detail: "",
      path: "",
      why: "",
      next: "",
    },
  ],
  trend: [],
  audit: null,
};

const ready = {
  latest: {
    id: "r1",
    week: "2026-W50",
    trigger: "job" as const,
    status: "ready" as const,
    report,
    credits: 14,
    error: "",
    createdAt: "2026-12-07T08:00:00Z",
  },
  current: null,
  canWrite: false,
  available: true,
};

const none = { latest: null, current: null, canWrite: true, available: true };

const proposed: Task = {
  id: "t1",
  kind: "site_audit",
  status: "proposed",
  reason: "This website has no site audit yet.",
  refId: "",
  error: "",
  createdAt: "2026-12-07T08:00:00Z",
  updatedAt: "2026-12-07T08:00:00Z",
};

/** A promise the test settles when it chooses. */
function deferred<T>() {
  const box: { resolve?: (value: T) => void } = {};
  const promise = new Promise<T>((done) => {
    box.resolve = done;
  });
  return { promise, resolve: (value: T) => box.resolve?.(value) };
}

let host: HTMLDivElement;
let root: Root;

async function settle() {
  for (let i = 0; i < 6; i++) {
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
  }
}

async function render(node: React.ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  await act(async () => {
    root.render(
      <QueryClientProvider client={client}>{node}</QueryClientProvider>,
    );
  });
  await settle();
}

function button(name: string) {
  const found = [...host.querySelectorAll("button")].find((b) =>
    b.textContent?.includes(name),
  );
  if (!found) throw new Error(`no button ${name}`);
  return found;
}

beforeEach(() => {
  navigate.mockReset();
  vi.mocked(getReport).mockReset().mockResolvedValue(ready);
  vi.mocked(writeReport).mockReset();
  vi.mocked(getTasks).mockReset().mockResolvedValue({ tasks: [] });
  vi.mocked(approveTask).mockReset();
  vi.mocked(dismissTask).mockReset();
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

it("shows GrowMy's explanation with a way to act and to ask", async () => {
  const onAsk = vi.fn();
  await render(<GrowMyReport projectId="p1" onAsk={onAsk} />);
  const text = host.textContent ?? "";
  expect(text).toContain("Clicks rose because the pricing page climbed.");
  expect(text).toContain("Why it matters: Pricing is where buyers decide.");
  expect(text).toContain("Next step: Rewrite its title in Fix it.");
  expect(text).toContain("14 GrowMy credits");
  expect(text).not.toContain("Write this week's report");
  await act(async () => button("Open").click());
  expect(navigate).toHaveBeenCalledWith({ href: "/p/p1/fix-it" });
  await act(async () => button("Ask GrowMy").click());
  expect(onAsk).toHaveBeenCalledWith(
    "Tell me more about: Rewrite the pricing title",
  );
  expect(writeReport).not.toHaveBeenCalled();
});

it("writes the first report only when the owner clicks", async () => {
  vi.mocked(getReport).mockResolvedValue(none);
  vi.mocked(writeReport).mockResolvedValue(ready);
  await render(<GrowMyReport projectId="p1" onAsk={vi.fn()} />);
  expect(writeReport).not.toHaveBeenCalled();
  expect(host.textContent).toContain("usually 10–20 GrowMy credits");
  await act(async () => button("Write this week's report").click());
  await settle();
  expect(writeReport).toHaveBeenCalledTimes(1);
  expect(host.textContent).toContain("Pricing is where buyers decide.");
});

it("says when the report failed and offers to try again", async () => {
  vi.mocked(getReport).mockResolvedValue({
    ...none,
    current: {
      ...ready.latest,
      status: "failed",
      report: null,
      error: "GrowMy has used this period's GrowMy credits.",
    },
  });
  await render(<GrowMyReport projectId="p1" onAsk={vi.fn()} />);
  expect(host.textContent).toContain(
    "GrowMy has used this period's GrowMy credits.",
  );
  expect(button("Write this week's report")).toBeTruthy();
});

it("runs proposed work only after approval", async () => {
  vi.mocked(getTasks).mockResolvedValue({ tasks: [proposed] });
  vi.mocked(approveTask).mockResolvedValue({
    tasks: [{ ...proposed, status: "running", refId: "aud_1" }],
  });
  await render(<GrowMyWork projectId="p1" />);
  expect(host.textContent).toContain("Run a full site audit");
  expect(host.textContent).toContain("Cost: no credits.");
  expect(approveTask).not.toHaveBeenCalled();
  await act(async () => button("Approve").click());
  await settle();
  expect(approveTask).toHaveBeenCalledWith("p1", "t1");
  expect(host.textContent).toContain("Auditing your website.");
});

it("lets the owner clear work that could not start", async () => {
  vi.mocked(getTasks).mockResolvedValue({
    tasks: [
      {
        ...proposed,
        status: "failed",
        error: "Add the website's address in the project settings first.",
      },
    ],
  });
  vi.mocked(dismissTask).mockResolvedValue({
    tasks: [{ ...proposed, status: "dismissed" }],
  });
  await render(<GrowMyWork projectId="p1" />);
  expect(host.textContent).toContain("Add the website's address");
  await act(async () => button("Dismiss").click());
  await settle();
  expect(dismissTask).toHaveBeenCalledWith("p1", "t1");
  expect(host.textContent).toBe("");
});

it("shows nothing when GrowMy has no work", async () => {
  vi.mocked(getTasks).mockResolvedValue({
    tasks: [{ ...proposed, status: "dismissed" }],
  });
  await render(<GrowMyWork projectId="p1" />);
  expect(host.textContent).toBe("");
});

it("does not repeat a finding's detail under GrowMy's why", async () => {
  await render(<GrowMyReport projectId="p1" onAsk={vi.fn()} />);
  expect(host.textContent).not.toContain("It lost 20 clicks.");
  expect(host.textContent).toContain("Blog traffic rose");
});

it("says when a newer site audit is not in the report", async () => {
  vi.mocked(getReport).mockResolvedValue({
    ...ready,
    latestAuditAt: "2026-12-09T06:00:00Z",
  });
  await render(<GrowMyReport projectId="p1" onAsk={vi.fn()} />);
  expect(host.textContent).toContain(
    "Your site audit from Dec 9 is not in it.",
  );
});

it("says nothing about the audit the report already read", async () => {
  vi.mocked(getReport).mockResolvedValue({
    ...ready,
    latestAuditAt: "2026-12-06T06:00:00Z",
  });
  await render(<GrowMyReport projectId="p1" onAsk={vi.fn()} />);
  expect(host.textContent).not.toContain("is not in it");
});

it("shows when finished work finished and where its results are", async () => {
  vi.mocked(getTasks).mockResolvedValue({
    tasks: [
      {
        ...proposed,
        status: "done",
        refId: "aud_1",
        updatedAt: "2026-12-12T06:09:00Z",
      },
    ],
  });
  await render(<GrowMyWork projectId="p1" />);
  expect(host.textContent).toContain("Site audit finished Dec 12.");
  await act(async () => button("See the results").click());
  expect(navigate).toHaveBeenCalledWith({
    to: "/p/$projectId/audit",
    params: { projectId: "p1" },
  });
});

const trend = [
  { date: "2026-11-09", clicks: 1, impressions: 9 },
  { date: "2026-11-10", clicks: 2, impressions: 9 },
];
const audit = {
  completedAt: "2026-12-06T00:00:00Z",
  pages: 10,
  critical: 1,
  issues: [],
};

it.each([
  ["Google clicks per day", { ...report, trend }],
  ["Site audit", { ...report, audit }],
  ["Website health", { ...report, trend, audit }],
])("titles the data card %s by what it shows", async (title, r) => {
  await render(<Health projectId="p1" report={r} />);
  expect(host.querySelector('[data-slot="card-title"]')?.textContent).toBe(
    title,
  );
});

// Seen live 17 Dec 2026: without GrowMy's words the summary repeated the
// headline word for word.
it("shows the headline once when GrowMy added no summary", async () => {
  vi.mocked(getReport).mockResolvedValue({
    ...ready,
    latest: {
      ...ready.latest,
      report: { ...report, summary: report.headline },
    },
  });
  await render(<GrowMyReport projectId="p1" onAsk={vi.fn()} />);
  const text = host.textContent ?? "";
  expect(text.split(report.headline).length - 1).toBe(1);
});

it("writes once on a double click", async () => {
  vi.mocked(getReport).mockResolvedValue(none);
  const pending = deferred<typeof ready>();
  vi.mocked(writeReport).mockReturnValue(pending.promise);
  await render(<GrowMyReport projectId="p1" onAsk={vi.fn()} />);
  const write = button("Write this week's report");
  await act(async () => {
    write.click();
    write.click();
  });
  await act(async () => pending.resolve(ready));
  await settle();
  expect(writeReport).toHaveBeenCalledTimes(1);
});

it("shows what a finding could win", async () => {
  vi.mocked(getReport).mockResolvedValue({
    ...ready,
    latest: {
      ...ready.latest,
      report: {
        ...report,
        findings: [{ ...report.findings[0], impactClicks: 6.4 }],
      },
    },
  });
  await render(<GrowMyReport projectId="p1" onAsk={vi.fn()} />);
  expect(host.textContent).toContain("~6 clicks a month");
});

// Seen live 17 Dec 2026: the audit's issue names were cut into "widthor …"
// on a bar chart's axis.
it("lists the audit's issues by name and opens Site Audit", async () => {
  await render(
    <Health
      projectId="p1"
      report={{
        ...report,
        trend,
        audit: {
          completedAt: "2026-12-12T06:09:00Z",
          pages: 10,
          critical: 1,
          issues: [
            {
              title: "Images lack width or height",
              severity: "warning",
              pages: 5,
            },
            {
              title: "The site sends no HSTS header",
              severity: "critical",
              pages: 1,
            },
          ],
        },
      }}
    />,
  );
  // Grid children shrink, or the chart pushes the page wider than a phone
  // (seen live 17 Dec 2026 at 375px).
  const parts = host.querySelectorAll('[data-slot="card-content"] > div');
  expect([...parts].every((d) => d.classList.contains("min-w-0"))).toBe(true);
  const items = [...host.querySelectorAll("li")].map((li) => li.textContent);
  expect(items).toEqual([
    "Images lack width or height5 pages",
    "The site sends no HSTS header1 page",
  ]);
  await act(async () => button("Open Site Audit").click());
  expect(navigate).toHaveBeenCalledWith({
    to: "/p/$projectId/audit",
    params: { projectId: "p1" },
  });
});
