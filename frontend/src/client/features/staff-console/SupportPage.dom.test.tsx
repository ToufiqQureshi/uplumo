// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { z } from "zod";
import { SupportPage } from "./SupportPage";
import { supportReportsQueryOptions, type SupportReport } from "./staffApi";

// Owner, 19 Dec 2026: complaints sent from /support did not show in the
// staff console.

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

let host: HTMLDivElement;
let root: Root;

const report: SupportReport = {
  id: "t-1",
  createdAt: "2026-12-19T08:00:00Z",
  kind: "billing",
  description: "I was charged twice.\nPlease check.",
  pagePath: "/billing",
  appVersion: "abc123",
  requestId: "",
  reporterEmail: "owner@example.test",
  organizationId: "org-1",
  organizationName: "Acme",
  screenshotUrl:
    "https://uplumo.com/api/v1/support/screenshots/t-1?exp=1&sig=ab",
  notifiedAt: null,
  emailAttempts: 2,
  status: "open",
  closedAt: null,
  replies: [],
};

beforeEach(() => {
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

async function show(reports: SupportReport[]) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, staleTime: Infinity } },
  });
  client.setQueryData(supportReportsQueryOptions().queryKey, { reports });
  await act(async () => {
    root.render(
      <QueryClientProvider client={client}>
        <SupportPage />
      </QueryClientProvider>,
    );
  });
}

it("shows each report with who sent it, its screenshot and email status", async () => {
  await show([report]);
  const text = host.textContent ?? "";
  expect(text).toContain("Billing");
  expect(text).toContain("owner@example.test");
  expect(text).toContain("Acme");
  expect(text).toContain("I was charged twice.");
  expect(text).toContain("Email not sent yet (2 tries)");
  expect(host.querySelector("img")?.getAttribute("src")).toBe(
    report.screenshotUrl,
  );
  expect(
    host.querySelector('a[href="mailto:owner@example.test"]'),
  ).not.toBeNull();
});

it("says so when nobody has sent a report", async () => {
  await show([]);
  expect(host.textContent).toContain("No support reports yet.");
  expect(host.querySelector("img")).toBeNull();
});

it("shows no image for a report without a screenshot", async () => {
  await show([
    { ...report, screenshotUrl: "", notifiedAt: "2026-12-19T08:01:00Z" },
  ]);
  expect(host.querySelector("img")).toBeNull();
  expect(host.textContent).toContain("Emailed to support");
});

// Owner, 19 Dec 2026: staff answer complaints from the console, from
// support@uplumo.com, signed with their name and Team Uplumo.

const sentSchema = z.object({
  body: z.string().optional(),
  status: z.string().optional(),
  idempotencyKey: z.string().optional(),
});

/** The JSON body the page sent. */
function sent(request?: RequestInit) {
  const raw = typeof request?.body === "string" ? request.body : "{}";
  return sentSchema.parse(JSON.parse(raw));
}

function stubFetch() {
  const fetcher = vi.fn(async (url: string, request?: RequestInit) => {
    if (request?.method !== "POST") return Response.json({ reports: [report] });
    const body = sent(request);
    return url.endsWith("/status")
      ? Response.json({ status: body.status })
      : Response.json(
          {
            id: "r-1",
            staffName: "Asha",
            staffEmail: "asha@example.test",
            body: body.body,
            createdAt: "2026-12-19T09:00:00Z",
            sentAt: null,
            attempts: 0,
          },
          { status: 201 },
        );
  });
  vi.stubGlobal("fetch", fetcher);
  return fetcher;
}

/** The POSTs the page sent, leaving out the list it reloads after each. */
function posts(fetcher: ReturnType<typeof stubFetch>) {
  return fetcher.mock.calls.filter(([, r]) => r?.method === "POST");
}

function type(text: string) {
  const box = host.querySelector("textarea");
  if (!box) throw new Error("no reply box");
  act(() => {
    Object.getOwnPropertyDescriptor(
      HTMLTextAreaElement.prototype,
      "value",
    )?.set?.call(box, text);
    box.dispatchEvent(new Event("input", { bubbles: true }));
  });
}

function button(label: string) {
  const found = [...host.querySelectorAll("button")].find((b) =>
    b.textContent?.startsWith(label),
  );
  if (!found) throw new Error(`no ${label} button`);
  return found;
}

it("sends one reply per click with a fresh key for the next reply", async () => {
  await show([report]);
  const fetcher = stubFetch();
  expect(host.textContent).toContain("Waiting for reply");
  expect(button("Send reply").disabled).toBe(true);
  type("We refunded the second charge.");
  await act(async () => {
    button("Send reply").click();
    button("Send reply").click();
  });
  await vi.waitFor(() =>
    expect(host.querySelector("textarea")?.value).toBe(""),
  );
  expect(posts(fetcher)).toHaveLength(1);
  const [url, request] = posts(fetcher)[0] ?? [];
  expect(url).toContain("/api/v1/staff/support/t-1/replies");
  const first = sent(request);
  expect(first.body).toBe("We refunded the second charge.");
  type("One more thing.");
  await act(async () => button("Send reply").click());
  await vi.waitFor(() => expect(posts(fetcher)).toHaveLength(2));
  const second = sent(posts(fetcher)[1]?.[1]);
  expect(second.idempotencyKey).not.toBe(first.idempotencyKey);
});

it("shows replies with who sent them, and hides the reply box once closed", async () => {
  const replied: SupportReport = {
    ...report,
    status: "closed",
    closedAt: "2026-12-19T10:00:00Z",
    replies: [
      {
        id: "r-1",
        staffName: "Asha",
        staffEmail: "asha@example.test",
        body: "Refunded.",
        createdAt: "2026-12-19T09:00:00Z",
        sentAt: "2026-12-19T09:01:00Z",
        attempts: 1,
      },
    ],
  };
  await show([replied, { ...report, id: "t-2" }]);
  expect(host.textContent).toContain("Open (1)");
  expect(host.textContent).toContain("Closed (1)");
  expect(host.textContent).not.toContain("Refunded.");
  await act(async () => button("Closed").click());
  const text = host.textContent ?? "";
  expect(text).toContain("Refunded.");
  expect(text).toContain("Asha (asha@example.test)");
  expect(text).toContain("Emailed to customer");
  expect(host.querySelector("textarea")).toBeNull();
  const fetcher = stubFetch();
  await act(async () => button("Reopen").click());
  await vi.waitFor(() => expect(posts(fetcher)).toHaveLength(1));
  expect(posts(fetcher)[0]?.[0]).toContain("/t-1/status");
  expect(sent(posts(fetcher)[0]?.[1]).status).toBe("open");
});
