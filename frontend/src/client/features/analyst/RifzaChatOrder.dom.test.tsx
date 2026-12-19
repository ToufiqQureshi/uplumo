// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type * as ChatApi from "./rifzaChatApi";
import { askRifza, getTurns, listChats, type RifzaTurn } from "./rifzaChatApi";
import type { Brief } from "./analystApi";
import { RifzaChat } from "./RifzaChat";

// Where a new answer lands in GrowMy's chat, and that it is scrolled into
// view.

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children?: React.ReactNode }) => <a>{children}</a>,
  useNavigate: () => vi.fn(),
}));
vi.mock("./rifzaChatApi", async (importOriginal) => ({
  ...(await importOriginal<typeof ChatApi>()),
  getTurns: vi.fn(),
  askRifza: vi.fn(),
  listChats: vi.fn(),
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const brief: Brief = {
  week: "2026-W51",
  projectName: "Acme",
  generatedAt: "2026-12-14T08:00:00Z",
  periodStart: "2026-11-15",
  periodEnd: "2026-12-12",
  headline: "Clicks are up.",
  numbers: [],
  actions: [
    { kind: "x", title: "Rewrite the pricing title", detail: "", path: "/" },
  ],
  wins: [],
  watch: [],
  sources: {
    searchConsole: true,
    analytics: false,
    rankings: false,
    opportunities: false,
    audit: false,
  },
  empty: false,
};

const answered: RifzaTurn = {
  id: "t1",
  question: "How is my site?",
  answer: "Clicks rose.",
  tools: [],
  credits: 3,
  fundedBy: "rifza",
  status: "done",
  error: "",
  createdAt: "2026-12-19T08:00:00Z",
};

let host: HTMLDivElement;
let root: Root;
let finishAsk: (turn: RifzaTurn) => void = () => {};

async function settle() {
  for (let i = 0; i < 6; i++) {
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
  }
}

function button(name: string) {
  const found = [...host.querySelectorAll("button")].find((b) =>
    b.textContent?.includes(name),
  );
  if (!found) throw new Error(`no button ${name}`);
  return found;
}

function turnsAre(turns: RifzaTurn[]) {
  vi.mocked(getTurns).mockResolvedValue({
    turns,
    chatId: "cht_1",
    available: true,
  });
}

async function show() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  await act(async () => {
    root.render(
      <QueryClientProvider client={client}>
        <RifzaChat projectId="p1" brief={brief} />
      </QueryClientProvider>,
    );
  });
  await settle();
}

async function askAndWait(text: string) {
  const box = host.querySelector("textarea")!;
  await act(async () => {
    /* oxlint-disable typescript-eslint(unbound-method) */
    Object.getOwnPropertyDescriptor(
      HTMLTextAreaElement.prototype,
      "value",
    )?.set?.call(box, text);
    /* oxlint-enable typescript-eslint(unbound-method) */
    box.dispatchEvent(new Event("input", { bubbles: true }));
  });
  await act(async () => button("Ask").click());
  await settle();
}

beforeEach(() => {
  turnsAre([]);
  vi.mocked(listChats).mockReset().mockResolvedValue({ chats: [] });
  vi.mocked(askRifza)
    .mockReset()
    .mockReturnValue(
      new Promise((resolve) => {
        finishAsk = resolve;
      }),
    );
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

// Seen live 19 Dec 2026: a quick reply asked before a typed question stayed
// at the bottom, so the new answer showed above it, out of view.
it("shows a new answer after the quick replies asked before it", async () => {
  await show();
  await act(async () => button("What should I do first?").click());
  await askAndWait("Why?");
  turnsAre([{ ...answered, id: "t2", answer: "Newest answer" }]);
  await act(async () => finishAsk({ ...answered, id: "t2" }));
  await settle();
  const items = [
    ...host.querySelectorAll('[data-testid="growmy-chat-scroll"] ol > li'),
  ];
  expect(items.at(0)?.textContent).toContain("Rewrite the pricing title");
  expect(items.at(-1)?.textContent).toContain("Newest answer");
});

// A question waiting for its answer becomes the answer: the number of
// messages stays the same, and the chat must still scroll to it.
it("scrolls to a new answer even when the number of messages stays the same", async () => {
  turnsAre([answered]);
  const height = vi.spyOn(HTMLElement.prototype, "scrollHeight", "get");
  height.mockReturnValue(100);
  await show();
  const scroller = host.querySelector<HTMLElement>(
    '[data-testid="growmy-chat-scroll"]',
  )!;
  await askAndWait("Why?");
  height.mockReturnValue(900);
  turnsAre([answered, { ...answered, id: "t2" }]);
  await act(async () => finishAsk({ ...answered, id: "t2" }));
  await settle();
  expect(scroller.scrollTop).toBe(900);
  height.mockRestore();
});
