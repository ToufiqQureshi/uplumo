// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { apiRequest } from "@/client/lib/uplumoApi";
import { PlagiarismCard, plainText } from "./PlagiarismCard";

vi.mock("@/client/features/billing/usageApi", () => ({
  useBillingUsage: () => ({
    data: {
      costs: [
        {
          feature: "ai_writing",
          action: "plagiarism_check",
          unit: "check",
          credits: 40,
        },
      ],
    },
  }),
}));
vi.mock("@/client/lib/uplumoApi", () => ({
  apiRequest: vi.fn(),
  ApiError: class extends Error {},
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

let host: HTMLDivElement;
let root: Root;
const long = `<p>${"Agencies track rankings every week with Uplumo. ".repeat(12)}</p><script>x()</script>`;

async function show(content: string) {
  const client = new QueryClient();
  await act(async () => {
    root.render(
      <QueryClientProvider client={client}>
        <PlagiarismCard projectId="p1" content={content} />
      </QueryClientProvider>,
    );
  });
}

function button() {
  return [...host.querySelectorAll("button")].find((b) =>
    b.textContent?.includes("Check plagiarism"),
  )!;
}

beforeEach(() => {
  vi.mocked(apiRequest).mockReset();
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

const found = {
  checked: 6,
  found: 1,
  original: 83,
  sources: [
    {
      url: "https://copier.example/post",
      domain: "copier.example",
      title: "Copied post",
      sentences: 1,
    },
  ],
  credits: 40,
  reused: false,
};

it("shows the price from billing and checks only on a click, once", async () => {
  let resolve: ((value: typeof found) => void) | undefined;
  const reply = new Promise<typeof found>((done) => {
    resolve = done;
  });
  vi.mocked(apiRequest).mockReturnValue(reply);
  await show(long);
  expect(apiRequest).not.toHaveBeenCalled();
  expect(button().textContent).toBe("Check plagiarism (40 credits)");
  await act(async () => {
    button().click();
    button().click();
  });
  expect(apiRequest).toHaveBeenCalledTimes(1);
  const [path, , method, body] = vi.mocked(apiRequest).mock.calls[0];
  expect([path, method]).toEqual([
    "/api/v1/projects/p1/content/plagiarism",
    "POST",
  ]);
  expect(JSON.stringify(body)).toMatch(
    /^\{"text":"Agencies track rankings[^<]*Uplumo\.","idempotencyKey":"[^"]+"\}$/,
  );
  await act(async () => {
    resolve?.(found);
    await reply;
  });
  await vi.waitFor(() => expect(host.textContent).toContain("83% original"));
  expect(host.textContent).toContain("1 of 6 sentences found elsewhere");
  expect(
    host.querySelector('a[href="https://copier.example/post"]'),
  ).not.toBeNull();
});

it("waits for 60 words before it can run", async () => {
  await show("<p>Too short to check.</p>");
  expect(button().disabled).toBe(true);
  expect(host.textContent).toContain("Write at least 60 words first.");
});

it("reads the draft's text without markup", () => {
  expect(plainText("<h2>Title</h2><p>One <strong>two</strong></p>")).toBe(
    "TitleOne two",
  );
});
