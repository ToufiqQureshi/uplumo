// @vitest-environment happy-dom
import { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, it, vi } from "vitest";
import { DashboardShortcuts } from "./DashboardShortcuts";

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  Link: ({ children }: { children: React.ReactNode }) => <a>{children}</a>,
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

it.each([
  [true, "See which searches bring clicks."],
  [false, "Connect Search Console to see which searches bring clicks."],
])(
  "Search Console connected %s: the Google shortcut says %s",
  (connected, line) => {
    const host = document.createElement("div");
    const root = createRoot(host);
    act(() =>
      root.render(
        <DashboardShortcuts projectId="p1" gscConnected={connected} />,
      ),
    );
    expect(host.textContent).toContain(line);
    expect(host.textContent).not.toContain("Connect Search Console or see");
    act(() => root.unmount());
  },
);
