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
import { GrowMyAnswer, parseChart, screenLink } from "./GrowMyAnswer";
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
  expect(host.textContent).toContain("Costs no credits.");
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

it("links only this website's known screens as buttons", () => {
  expect(screenLink("/p/p1/fix-it", "p1")).toBe("/p/p1/fix-it");
  expect(screenLink("/p/p1/search-performance?tab=x", "p1")).toBe(
    "/p/p1/search-performance?tab=x",
  );
  expect(screenLink("/p/other/fix-it", "p1")).toBeNull();
  expect(screenLink("/p/p1/settings", "p1")).toBeNull();
  expect(screenLink("https://evil.test/p/p1/fix-it", "p1")).toBeNull();
  expect(screenLink(undefined, "p1")).toBeNull();
});

const points = (n: number) =>
  Array.from({ length: n }, (_, i) => ({ label: `d${i}`, value: i }));

it("draws only valid charts", () => {
  expect(
    parseChart(
      JSON.stringify({ title: "Clicks", kind: "line", points: points(3) }),
    ),
  ).not.toBeNull();
  expect(
    parseChart(
      JSON.stringify({ title: "Clicks", kind: "pie", points: points(3) }),
    ),
  ).toBeNull();
  expect(
    parseChart(
      JSON.stringify({ title: "Clicks", kind: "bar", points: points(32) }),
    ),
  ).toBeNull();
  expect(parseChart("not json")).toBeNull();
});

it("renders an answer's screen link as a button", async () => {
  await render(
    <GrowMyAnswer projectId="p1">
      {
        "Fix it here: [Open Fix it](/p/p1/fix-it) or read [docs](https://example.com)."
      }
    </GrowMyAnswer>,
  );
  await act(async () => button("Open Fix it").click());
  expect(navigate).toHaveBeenCalledWith({ href: "/p/p1/fix-it" });
  expect(
    host.querySelector(
      'a[href="https://example.com/"], a[href="https://example.com"]',
    ),
  ).not.toBeNull();
});
