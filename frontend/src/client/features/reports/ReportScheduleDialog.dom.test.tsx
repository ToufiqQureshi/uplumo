// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type * as Api from "./reportScheduleApi";
import { defaultLayout } from "./reportLayout";
import { ScheduleDialog } from "./ReportScheduleDialog";
import {
  deleteSchedule,
  saveSchedule,
  type ReportScheduleState,
} from "./reportScheduleApi";

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => <a>{children}</a>,
}));
vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));
vi.mock("./reportScheduleApi", async (importOriginal) => ({
  ...(await importOriginal<typeof Api>()),
  saveSchedule: vi.fn(),
  deleteSchedule: vi.fn(),
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const layout = defaultLayout("#7c3aed");
const none: ReportScheduleState = {
  available: true,
  paid: true,
  schedule: null,
};
const existing: ReportScheduleState = {
  available: true,
  paid: true,
  schedule: {
    titlePrefix: "SEO report",
    recipients: ["boss@example.com"],
    replyTo: "me@example.com",
    enabled: true,
    nextSendAt: "2027-01-04",
    updatedAt: "2026-12-01T00:00:00Z",
    runs: [
      {
        month: "2026-11",
        status: "sent",
        sentAt: "2026-12-04T00:01:00Z",
        reportId: "r1",
      },
    ],
  },
};

let host: HTMLDivElement;
let root: Root;
const onClose = vi.fn();

beforeEach(() => {
  vi.mocked(saveSchedule).mockReset().mockResolvedValue(existing);
  vi.mocked(deleteSchedule).mockReset().mockResolvedValue(none);
  onClose.mockReset();
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

function show(state: ReportScheduleState) {
  act(() =>
    root.render(
      <QueryClientProvider client={new QueryClient()}>
        <ScheduleDialog
          projectId="p1"
          layout={layout}
          state={state}
          onClose={onClose}
        />
      </QueryClientProvider>,
    ),
  );
}

function button(label: string) {
  const found = [...document.querySelectorAll("button")].find(
    (b) => b.textContent?.trim() === label,
  );
  if (!found) throw new Error(`no ${label} button`);
  return found;
}

function type(value: string) {
  const input = document.querySelector<HTMLInputElement>(
    "#schedule-recipients",
  )!;
  act(() => {
    Reflect.getOwnPropertyDescriptor(
      HTMLInputElement.prototype,
      "value",
    )?.set?.call(input, value);
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });
}

it("will not save without valid recipients and says why", () => {
  show(none);
  expect(button("Save schedule").disabled).toBe(true);
  type("client@example.com, not-an-email");
  expect(document.body.textContent).toContain("is not a valid email address");
  expect(button("Save schedule").disabled).toBe(true);
  type("a@x.com b@x.com c@x.com d@x.com e@x.com f@x.com");
  expect(document.body.textContent).toContain("Add up to 5 email addresses");
  expect(button("Save schedule").disabled).toBe(true);
  expect(saveSchedule).not.toHaveBeenCalled();
});

it("saves lower-cased, de-duplicated recipients with the builder's layout", async () => {
  show(none);
  type("Client@Example.com; client@example.com  boss@example.com");
  await act(async () => button("Save schedule").click());
  expect(saveSchedule).toHaveBeenCalledOnce();
  expect(saveSchedule).toHaveBeenCalledWith("p1", {
    layout,
    recipients: ["client@example.com", "boss@example.com"],
    enabled: true,
  });
  expect(onClose).toHaveBeenCalled();
});

it("shows the schedule and deletes it", async () => {
  show(existing);
  expect(document.body.textContent).toContain("Next email: 4 Jan 2027");
  expect(document.body.textContent).toContain(
    "Last sent: November 2026 report",
  );
  expect(document.body.textContent).toContain("the 4th of each month");
  await act(async () => button("Delete schedule").click());
  expect(deleteSchedule).toHaveBeenCalledWith("p1");
  expect(saveSchedule).not.toHaveBeenCalled();
});

it("explains the paid plan instead of failing", () => {
  show({ ...none, paid: false });
  type("client@example.com");
  expect(document.body.textContent).toContain("need a paid plan");
  expect(button("Save schedule").disabled).toBe(true);
});
