// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { getProjects } from "@/client/features/projects/projectApi";
import { GrowMyAnswer, parseChart, screenLink } from "./GrowMyAnswer";

const navigate = vi.fn();
vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => navigate,
}));
vi.mock("@/client/features/projects/projectApi", () => ({
  getProjects: vi.fn(),
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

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
  vi.mocked(getProjects)
    .mockReset()
    .mockResolvedValue([
      {
        id: "p1",
        name: "Acme",
        domain: "acme.com",
        locationCode: 2840,
        languageCode: "en",
        createdAt: "2026-11-01T00:00:00Z",
      },
    ]);
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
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

it("shows a link to the website's own page as its path", async () => {
  await render(
    <GrowMyAnswer projectId="p1">
      {"Top: https://acme.com/free-seo-audit and https://other.io/x"}
    </GrowMyAnswer>,
  );
  await settle();
  const own = host.querySelector('a[href="https://acme.com/free-seo-audit"]');
  expect(own?.textContent).toBe("/free-seo-audit");
  expect(own?.getAttribute("title")).toBe("https://acme.com/free-seo-audit");
  expect(host.querySelector('a[href="https://other.io/x"]')?.textContent).toBe(
    "https://other.io/x",
  );
});

it("shows the website's own URL in a code span as its path", async () => {
  const table = [
    "| Page | Clicks |",
    "| --- | --- |",
    "| `https://acme.com/pricing` | 6 |",
    "| `https://other.io/x` | 1 |",
  ].join(String.fromCharCode(10));
  await render(<GrowMyAnswer projectId="p1">{table}</GrowMyAnswer>);
  await settle();
  const cells = [...host.querySelectorAll("td code")].map((c) => c.textContent);
  expect(cells).toEqual(["/pricing", "https://other.io/x"]);
});
