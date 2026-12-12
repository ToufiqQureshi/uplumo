// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ApiError } from "@/client/lib/uplumoApi";
import type * as MemoryApi from "./growmyMemoryApi";
import { addFact, deleteFact, getMemory, type Memory } from "./growmyMemoryApi";
import { GrowMyMemory } from "./GrowMyMemory";

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => <a>{children}</a>,
}));

vi.mock("./growmyMemoryApi", async (importOriginal) => ({
  ...(await importOriginal<typeof MemoryApi>()),
  getMemory: vi.fn(),
  addFact: vi.fn(),
  updateFact: vi.fn(),
  deleteFact: vi.fn(),
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const questions: Memory["questions"] = [
  {
    topic: "business",
    question: "What does this website sell?",
    placeholder: "",
  },
  { topic: "audience", question: "Who are your customers?", placeholder: "" },
];

const empty: Memory = { facts: [], questions, max: 30 };

const known: Memory = {
  facts: [
    {
      id: "f1",
      topic: "business",
      fact: "Leather bags",
      source: "owner",
      createdAt: "2026-12-10T08:00:00Z",
    },
    {
      id: "f2",
      topic: "audience",
      fact: "Agencies in the UK",
      source: "growmy",
      createdAt: "2026-12-10T08:00:00Z",
    },
  ],
  questions: [],
  max: 30,
};

/** A promise the test settles by hand. */
function later<T>() {
  const hand: { resolve?: (value: T) => void } = {};
  const promise = new Promise<T>((done) => {
    hand.resolve = done;
  });
  return { promise, resolve: (value: T) => hand.resolve?.(value) };
}

let host: HTMLDivElement;
let root: Root;

async function settle() {
  for (let i = 0; i < 6; i++) {
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
  }
}

async function show() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  await act(async () => {
    root.render(
      <QueryClientProvider client={client}>
        <GrowMyMemory projectId="p1" />
      </QueryClientProvider>,
    );
  });
  await settle();
}

function button(name: string) {
  const found = [...host.querySelectorAll("button")].find(
    (b) =>
      b.textContent?.trim() === name || b.getAttribute("aria-label") === name,
  );
  if (!found) throw new Error(`no button ${name}`);
  return found;
}

async function type(input: HTMLInputElement, text: string) {
  await act(async () => {
    /* oxlint-disable typescript-eslint(unbound-method) */
    const set = Object.getOwnPropertyDescriptor(
      HTMLInputElement.prototype,
      "value",
    )?.set;
    set?.call(input, text);
    /* oxlint-enable typescript-eslint(unbound-method) */
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });
}

beforeEach(() => {
  vi.mocked(getMemory).mockReset().mockResolvedValue(empty);
  vi.mocked(addFact).mockReset();
  vi.mocked(deleteFact).mockReset();
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

it("asks one question at a time and saves the answer under its topic", async () => {
  vi.mocked(addFact).mockResolvedValue({
    facts: [known.facts[0]],
    questions: [questions[1]],
    max: 30,
  });
  await show();
  expect(host.textContent).toContain(
    "GrowMy asks: What does this website sell?2 questions left",
  );
  expect(host.textContent).not.toContain("Who are your customers?");
  await type(
    host.querySelector<HTMLInputElement>("#growmy-question")!,
    "Leather bags",
  );
  await act(async () => button("Save").click());
  await settle();
  expect(addFact).toHaveBeenCalledWith("p1", {
    topic: "business",
    fact: "Leather bags",
  });
  expect(host.textContent).toContain("Leather bags");
  // The next question, with what is really left.
  expect(host.textContent).toContain(
    "GrowMy asks: Who are your customers?1 question left",
  );
});

it("moves to the next question on Later without asking the server", async () => {
  await show();
  await act(async () => button("Later").click());
  expect(host.textContent).toContain(
    "GrowMy asks: Who are your customers?1 question left",
  );
  expect(addFact).not.toHaveBeenCalled();
});

it("deletes a fact", async () => {
  vi.mocked(getMemory).mockResolvedValue(known);
  vi.mocked(deleteFact).mockResolvedValue({
    ...known,
    facts: [known.facts[1]],
  });
  await show();
  expect(host.textContent).not.toContain("GrowMy asks");
  expect(host.textContent).toContain("saved from the chat");
  await act(async () => button("Delete: Leather bags").click());
  await settle();
  expect(deleteFact).toHaveBeenCalledWith("p1", "f1");
  expect(host.querySelector('[aria-label="Delete: Leather bags"]')).toBeNull();
});

it("brings a deleted fact back once on Undo, under its topic", async () => {
  vi.mocked(getMemory).mockResolvedValue(known);
  vi.mocked(deleteFact).mockResolvedValue({
    ...known,
    facts: [known.facts[1]],
  });
  const saving = later<Memory>();
  vi.mocked(addFact).mockReturnValue(saving.promise);
  await show();
  await act(async () => button("Delete: Leather bags").click());
  await settle();
  expect(host.textContent).toContain("Deleted: Leather bags");
  // A second click while the first is saving sends nothing more.
  const undo = button("Undo");
  await act(async () => undo.click());
  await act(async () => undo.click());
  expect(addFact).toHaveBeenCalledTimes(1);
  expect(addFact).toHaveBeenCalledWith("p1", {
    topic: "business",
    fact: "Leather bags",
  });
  await act(async () => saving.resolve(known));
  await settle();
  expect(host.textContent).not.toContain("Deleted:");
  expect(button("Delete: Leather bags")).toBeTruthy();
});

it("offers Undo again when bringing the fact back fails", async () => {
  vi.mocked(getMemory).mockResolvedValue(known);
  vi.mocked(deleteFact).mockResolvedValue({
    ...known,
    facts: [known.facts[1]],
  });
  vi.mocked(addFact).mockRejectedValue(
    new ApiError(400, "invalid_request", "Delete one first."),
  );
  await show();
  await act(async () => button("Delete: Leather bags").click());
  await settle();
  await act(async () => button("Undo").click());
  await settle();
  expect(host.textContent).toContain("Delete one first.");
  expect(host.textContent).toContain("Deleted: Leather bags");
});

it("stops offering Undo once something else is added", async () => {
  vi.mocked(getMemory).mockResolvedValue(known);
  vi.mocked(deleteFact).mockResolvedValue({
    ...known,
    facts: [known.facts[1]],
  });
  vi.mocked(addFact).mockResolvedValue(known);
  await show();
  await act(async () => button("Delete: Leather bags").click());
  await settle();
  await type(
    host.querySelector<HTMLInputElement>(
      'input[aria-label="Something GrowMy should know"]',
    )!,
    "Ships worldwide",
  );
  await act(async () => button("Add").click());
  await settle();
  expect(host.textContent).not.toContain("Deleted:");
});

it("cancels an edit without saving, by button or Escape", async () => {
  vi.mocked(getMemory).mockResolvedValue(known);
  await show();
  for (const leave of ["button", "escape"]) {
    await act(async () => button("Edit: Leather bags").click());
    const input = host.querySelector<HTMLInputElement>(
      'input[aria-label="Edit fact"]',
    )!;
    await type(input, "Changed");
    await act(async () => {
      if (leave === "button") button("Cancel").click();
      else
        input.dispatchEvent(
          new KeyboardEvent("keydown", { key: "Escape", bubbles: true }),
        );
    });
    expect(host.querySelector('input[aria-label="Edit fact"]')).toBeNull();
    expect(host.textContent).toContain("Leather bags");
    expect(host.textContent).not.toContain("Changed");
  }
});

it("keeps what was typed when GrowMy refuses it", async () => {
  vi.mocked(getMemory).mockResolvedValue(known);
  vi.mocked(addFact).mockRejectedValue(
    new ApiError(400, "invalid_request", "GrowMy already knows this."),
  );
  await show();
  const box = host.querySelector<HTMLInputElement>(
    'input[aria-label="Something GrowMy should know"]',
  )!;
  await type(box, "Leather bags");
  await act(async () => button("Add").click());
  await settle();
  expect(host.textContent).toContain("GrowMy already knows this.");
  expect(box.value).toBe("Leather bags");
});

it("shows Context page facts read-only, outside GrowMy's own limit", async () => {
  vi.mocked(getMemory).mockResolvedValue({
    ...known,
    max: 2,
    facts: [
      ...known.facts,
      {
        id: "ctx_business_overview",
        topic: "business",
        fact: "Boutique hotel in Jaipur",
        source: "context",
        createdAt: "0001-01-01T00:00:00Z",
      },
    ],
  });
  await show();
  expect(host.textContent).toContain("Boutique hotel in Jaipur");
  expect(host.textContent).toContain("Edit on the Context page");
  expect(host.textContent).toContain("2 of 2.");
  expect(
    host.querySelector('[aria-label="Delete: Boutique hotel in Jaipur"]'),
  ).toBeNull();
  expect(
    host.querySelector('[aria-label="Edit: Boutique hotel in Jaipur"]'),
  ).toBeNull();
});

it("stops offering to add once the memory is full", async () => {
  vi.mocked(getMemory).mockResolvedValue({ ...known, max: 2 });
  await show();
  expect(host.textContent).toContain("Delete one to add more.");
  expect(
    host.querySelector('input[aria-label="Something GrowMy should know"]'),
  ).toBeNull();
});
