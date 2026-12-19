// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { apiRequest } from "@/client/lib/uplumoApi";
import { PlagiarismCard, creditsFor, plainText } from "./PlagiarismCard";

vi.mock("@/client/lib/uplumoApi", () => ({
  apiRequest: vi.fn(),
  ApiError: class extends Error {},
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const price = {
  minWords: 60,
  maxWords: 3000,
  baseWords: 200,
  stepWords: 100,
  credits: Array.from({ length: 29 }, (_, i) => 39 + i * 13),
};
const found = {
  words: 300,
  largest: 120,
  sources: [
    {
      url: "https://copier.example/post",
      domain: "copier.example",
      title: "Copied post",
      snippet: "agencies track rankings",
      words: 120,
    },
  ],
  credits: 52,
  reused: false,
};

let host: HTMLDivElement;
let root: Root;
const draft = (n: number) =>
  `<p>${Array.from({ length: n }, (_, i) => `word${i}`).join(" ")}</p><script>x()</script>`;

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
  );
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

it("shows the price for this draft's length and checks only on a click, once", async () => {
  let resolve: ((value: typeof found) => void) | undefined;
  const reply = new Promise<typeof found>((done) => {
    resolve = done;
  });
  vi.mocked(apiRequest).mockImplementation((path: string) =>
    path.endsWith("/price") ? Promise.resolve(price) : reply,
  );
  await show(draft(300));
  await vi.waitFor(() =>
    expect(button()?.textContent).toBe("Check plagiarism (52 credits)"),
  );
  expect(apiRequest).toHaveBeenCalledTimes(1);
  await act(async () => {
    button()?.click();
    button()?.click();
  });
  expect(apiRequest).toHaveBeenCalledTimes(2);
  const [path, , method, body] = vi.mocked(apiRequest).mock.calls[1];
  expect([path, method]).toEqual([
    "/api/v1/projects/p1/content/plagiarism",
    "POST",
  ]);
  expect(JSON.stringify(body)).toMatch(
    /^\{"text":"word0 [^<x]*word299","credits":52,"idempotencyKey":"[^"]+"\}$/,
  );
  await act(async () => {
    resolve?.(found);
    await reply;
  });
  await vi.waitFor(() =>
    expect(host.textContent).toContain("Found on 1 other site"),
  );
  expect(host.textContent).toContain("largest match 120 of 300 words");
  expect(
    host.querySelector('a[href="https://copier.example/post"]'),
  ).not.toBeNull();
});

it("is hidden when the check is not offered", async () => {
  vi.mocked(apiRequest).mockRejectedValue(new Error("not found"));
  await show(draft(300));
  await vi.waitFor(() => expect(apiRequest).toHaveBeenCalled());
  expect(host.textContent).toBe("");
});

it("waits for enough words and refuses drafts over the limit", async () => {
  vi.mocked(apiRequest).mockResolvedValue(price);
  await show(draft(20));
  await vi.waitFor(() => expect(button()?.disabled).toBe(true));
  expect(host.textContent).toContain("Write at least 60 words first.");
  await show(draft(3001));
  expect(button()?.disabled).toBe(true);
  expect(host.textContent).toContain("Checks take up to 3,000 words");
});

it("prices by Copyscape's steps", () => {
  expect(creditsFor(price, 60)).toBe(39);
  expect(creditsFor(price, 200)).toBe(39);
  expect(creditsFor(price, 201)).toBe(52);
  expect(creditsFor(price, 3000)).toBe(39 + 28 * 13);
});

it("reads the draft's text without markup", () => {
  expect(plainText("<h2>Title</h2><p>One <strong>two</strong></p>")).toBe(
    "Title One two",
  );
});
