// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { SetupState } from "./AnalyticsPage";

vi.mock("./TrackingCodeCard", () => ({ TrackingCodeCard: () => null }));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

let host: HTMLDivElement;
let root: Root;
let onCheckAgain: ReturnType<typeof vi.fn<() => void>>;

beforeEach(() => {
  onCheckAgain = vi.fn<() => void>();
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

const show = (isChecking: boolean) =>
  act(() =>
    root.render(
      <SetupState
        projectId="p1"
        days={30}
        onCheckAgain={onCheckAgain}
        isChecking={isChecking}
      />,
    ),
  );

const button = () => host.querySelector("button")!;

it("says the check found no visits once it has finished", () => {
  // Seen live 12 Dec 2026: the button refetched and the screen did not change.
  show(false);
  expect(host.querySelector('[role="status"]')).toBeNull();
  act(() => button().click());
  expect(onCheckAgain).toHaveBeenCalledTimes(1);
  show(true);
  expect(button().textContent).toBe("Checking…");
  expect(host.querySelector('[role="status"]')).toBeNull();
  show(false);
  expect(host.querySelector('[role="status"]')?.textContent).toContain(
    "Still no visits at",
  );
});
