// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it } from "vitest";
import { WeekdaySelect } from "./RifzaPage";

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

let host: HTMLDivElement;
let root: Root;

beforeEach(() => {
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

it("shows the chosen day's name, not its number", () => {
  act(() => root.render(<WeekdaySelect weekday={1} onChange={() => {}} />));
  const trigger = host.querySelector('[aria-label="Day"]');
  expect(trigger?.textContent).toContain("Monday");
  expect(trigger?.textContent).not.toMatch(/^\s*1\s*$/);
});
