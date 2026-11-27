// @vitest-environment happy-dom
import { act, createElement } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { AiVisibilityTabs, ResearchSwitch } from "./AiVisibilityTabs";

const location = vi.hoisted(() => ({ pathname: "" }));

vi.mock("@tanstack/react-router", () => ({
  useLocation: () => location,
  Link: ({
    to,
    children,
    ...rest
  }: {
    to: string;
    children: React.ReactNode;
    params: unknown;
  }) => {
    const { params: _params, ...attributes } = rest as Record<string, unknown>;
    return createElement("a", { href: to, ...attributes }, children);
  },
}));

let container: HTMLDivElement;
let root: Root;

beforeEach(() => {
  container = document.createElement("div");
  document.body.append(container);
  root = createRoot(container);
});

afterEach(() => {
  act(() => root.unmount());
  container.remove();
});

function at(pathname: string, element: React.ReactElement) {
  location.pathname = pathname;
  act(() => root.render(element));
  return [...container.querySelectorAll("a")].map((a) => ({
    label: a.textContent,
    current: a.getAttribute("aria-current") === "page",
  }));
}

it("shows four tabs", () => {
  const tabs = at(
    "/p/p1/ai-visibility",
    createElement(AiVisibilityTabs, { projectId: "p1" }),
  );
  expect(tabs.map((t) => t.label)).toEqual([
    "Overview",
    "Answers",
    "Research",
    "Setup",
  ]);
});

it.each([
  ["/p/p1/ai-visibility", "Overview"],
  ["/p/p1/ai-visibility/", "Overview"],
  ["/p/p1/ai-visibility/prompts", "Answers"],
  ["/p/p1/ai-visibility/test", "Research"],
  ["/p/p1/ai-visibility/research", "Research"],
  ["/p/p1/ai-visibility/setup", "Setup"],
])("marks exactly one tab current on %s", (pathname, label) => {
  const tabs = at(
    pathname,
    createElement(AiVisibilityTabs, { projectId: "p1" }),
  );
  expect(tabs.filter((t) => t.current).map((t) => t.label)).toEqual([label]);
});

it("marks the open research tool", () => {
  const tools = at(
    "/p/p1/ai-visibility/research",
    createElement(ResearchSwitch, { projectId: "p1" }),
  );
  expect(tools).toEqual([
    { label: "Test a question", current: false },
    { label: "Look up any brand", current: true },
  ]);
});
