// @vitest-environment happy-dom
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { BriefProgress } from "./BriefProgress";

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

it("moves through the steps as the brief runs", () => {
  const host = document.createElement("div");
  const root = createRoot(host);
  act(() => root.render(<BriefProgress />));
  expect(host.textContent).toContain("Searching Google for your topic… 0s");

  act(() => {
    vi.advanceTimersByTime(30_000);
  });
  expect(host.textContent).toContain("Opening the top pages… 30s");

  act(() => {
    vi.advanceTimersByTime(80_000);
  });
  expect(host.textContent).toContain("Putting the brief together… 110s");
  expect(host.textContent).toContain("usually takes 1–2 minutes");
  act(() => root.unmount());
});
