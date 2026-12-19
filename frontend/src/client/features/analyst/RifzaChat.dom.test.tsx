// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ApiError } from "@/client/lib/uplumoApi";
import type * as ChatApi from "./rifzaChatApi";
import {
  approveTurn,
  askRifza,
  getTurns,
  listChats,
  newChat,
  type RifzaTurn,
} from "./rifzaChatApi";
import type { Brief } from "./analystApi";
import { RifzaChat } from "./RifzaChat";

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children?: React.ReactNode }) => <a>{children}</a>,
  useNavigate: () => vi.fn(),
}));
vi.mock("@/client/features/projects/projectApi", () => ({
  getProjects: vi.fn().mockResolvedValue([]),
}));
vi.mock("./rifzaChatApi", async (importOriginal) => ({
  ...(await importOriginal<typeof ChatApi>()),
  getTurns: vi.fn(),
  askRifza: vi.fn(),
  newChat: vi.fn(),
  listChats: vi.fn(),
  approveTurn: vi.fn(),
}));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const brief: Brief = {
  week: "2026-W50",
  projectName: "Acme",
  generatedAt: "2026-12-07T08:00:00Z",
  periodStart: "2026-11-08",
  periodEnd: "2026-12-05",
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
  answer: "**Clicks rose 20%.**",
  tools: ["search_console", "keyword_metrics"],
  credits: 37,
  fundedBy: "rifza",
  status: "done",
  error: "",
  createdAt: "2026-12-07T08:00:00Z",
};

let host: HTMLDivElement;
let root: Root;

async function settle() {
  for (let i = 0; i < 6; i++) {
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
  }
}

async function show(withBrief: Brief | null = brief) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  await act(async () => {
    root.render(
      <QueryClientProvider client={client}>
        <RifzaChat projectId="p1" brief={withBrief} />
      </QueryClientProvider>,
    );
  });
  await settle();
}

function button(name: string) {
  const found = [...host.querySelectorAll("button")].find((b) =>
    b.textContent?.includes(name),
  );
  if (!found) throw new Error(`no button ${name}`);
  return found;
}

async function type(text: string) {
  const box = host.querySelector("textarea")!;
  await act(async () => {
    // React ignores a plain `box.value = ...`, so the native setter is used.
    /* oxlint-disable typescript-eslint(unbound-method) */
    const set = Object.getOwnPropertyDescriptor(
      HTMLTextAreaElement.prototype,
      "value",
    )?.set;
    set?.call(box, text);
    /* oxlint-enable typescript-eslint(unbound-method) */
    box.dispatchEvent(new Event("input", { bubbles: true }));
  });
}

beforeEach(() => {
  vi.mocked(getTurns).mockReset().mockResolvedValue({
    turns: [],
    chatId: "cht_1",
    available: true,
  });
  vi.mocked(listChats).mockReset().mockResolvedValue({ chats: [] });
  vi.mocked(newChat).mockReset();
  vi.mocked(askRifza).mockReset();
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

it("answers quick replies from the brief without asking the server", async () => {
  await show();
  await act(async () => button("What should I do first?").click());
  expect(host.textContent).toContain("Rewrite the pricing title");
  expect(askRifza).not.toHaveBeenCalled();
});

it("shows an answer with the tools it used and what it cost", async () => {
  vi.mocked(getTurns).mockResolvedValue({
    turns: [answered],
    chatId: "cht_1",
    available: true,
  });
  await show();
  const text = host.textContent ?? "";
  expect(text).toContain("Clicks rose 20%.");
  expect(text).toContain("Used Search Console, live keyword data.");
  expect(text).toContain("37 GrowMy credits.");
});

it("gives the room to the conversation once a chat has messages", async () => {
  await show();
  expect(host.textContent).toContain("Answers from your Search Console");
  vi.mocked(getTurns).mockResolvedValue({
    turns: [answered],
    chatId: "cht_1",
    available: true,
  });
  act(() => root.unmount());
  root = createRoot(host);
  await show();
  expect(host.textContent).not.toContain("Answers from your Search Console");
  // Quick replies stay one click away, in one scrolling row.
  expect(button("What went well?")).toBeTruthy();
});

it("asks before using the plan's credits when GrowMy's run out", async () => {
  vi.mocked(askRifza)
    .mockRejectedValueOnce(new ApiError(402, "rifza_credits", "out"))
    .mockResolvedValueOnce({ ...answered, fundedBy: "workspace" });
  await show();
  await type("Who are my competitors?");
  await act(async () => button("Ask").click());
  await settle();
  expect(host.textContent).toContain("Use your plan's credits");
  const first = vi.mocked(askRifza).mock.calls[0][1];
  expect(first.useWorkspaceCredits).toBe(false);
  await act(async () => button("Use plan credits").click());
  await settle();
  const second = vi.mocked(askRifza).mock.calls[1][1];
  expect(second).toMatchObject({
    question: "Who are my competitors?",
    useWorkspaceCredits: true,
  });
  expect(second.idempotencyKey).not.toBe(first.idempotencyKey);
});

it("keeps quick replies when typed questions are not set up", async () => {
  vi.mocked(getTurns).mockResolvedValue({
    turns: [],
    chatId: "cht_1",
    available: false,
  });
  await show();
  expect(host.querySelector("textarea")).toBeNull();
  expect(host.textContent).toContain("not set up on this server yet");
  expect(host.textContent).toContain("What should I do first?");
});

it("does not promise quick replies when there is no brief", async () => {
  await show(null);
  expect(host.textContent).not.toContain("Quick replies");
  expect(host.textContent).not.toContain("What should I do first?");
  await show();
  expect(host.textContent).toContain("Quick replies above are free.");
});

it("puts a question from the page in the box without sending it", async () => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  await act(async () => {
    root.render(
      <QueryClientProvider client={client}>
        <RifzaChat
          projectId="p1"
          brief={brief}
          prefill={{ text: "Tell me more about: pricing", at: 1 }}
        />
      </QueryClientProvider>,
    );
  });
  await settle();
  expect(host.querySelector("textarea")?.value).toBe(
    "Tell me more about: pricing",
  );
  // The box is focused, so the owner sees the question under a long chat.
  expect(document.activeElement).toBe(host.querySelector("textarea"));
  expect(askRifza).not.toHaveBeenCalled();
});

it("keeps the chat in its own scroll area with the box below it", async () => {
  vi.mocked(getTurns).mockResolvedValue({
    turns: Array.from({ length: 12 }, (_, i) => ({ ...answered, id: `t${i}` })),
    chatId: "cht_1",
    available: true,
  });
  const scrollTop = vi.spyOn(HTMLElement.prototype, "scrollHeight", "get");
  scrollTop.mockReturnValue(4321);
  await show();
  const scroller = host.querySelector<HTMLElement>(
    '[data-testid="growmy-chat-scroll"]',
  );
  expect(scroller?.querySelectorAll("li").length).toBeGreaterThanOrEqual(12);
  expect(scroller?.contains(host.querySelector("textarea"))).toBe(false);
  // Positioned, so screen-reader labels inside cannot escape the scroll
  // area and stretch the page (seen live 17 Dec 2026: ~740px of blank).
  expect(scroller?.classList.contains("relative")).toBe(true);
  // Bounded on phones too: seen live 17 Dec 2026, a 7,668px chat at 375px.
  expect(
    host.querySelector("section")?.classList.contains("max-h-[80dvh]"),
  ).toBe(true);
  // The newest answer is in view: the chat scrolled itself to the end.
  expect(scroller?.scrollTop).toBe(4321);
  scrollTop.mockRestore();
});

// Owner, 17 Dec 2026: "purani chats delete na ho".
it("starts a new chat without deleting the old one, and opens an earlier chat", async () => {
  vi.mocked(getTurns).mockImplementation((_p, chatId = "") =>
    Promise.resolve(
      chatId === "cht_old"
        ? {
            turns: [{ ...answered, question: "Old question" }],
            chatId,
            available: true,
          }
        : { turns: [answered], chatId: chatId || "cht_1", available: true },
    ),
  );
  vi.mocked(listChats).mockResolvedValue({
    chats: [
      {
        id: "cht_1",
        title: "How is my site?",
        turns: 1,
        createdAt: "2026-12-17T08:00:00Z",
      },
      {
        id: "cht_old",
        title: "Old question",
        turns: 1,
        createdAt: "2026-12-10T08:00:00Z",
      },
    ],
  });
  vi.mocked(newChat).mockResolvedValue({ chatId: "cht_2" });
  await show();
  expect(host.querySelector('[aria-label="Earlier chats"]')).not.toBeNull();
  await act(async () => button("New chat").click());
  await settle();
  expect(newChat).toHaveBeenCalledTimes(1);
  expect(vi.mocked(getTurns).mock.calls.some(([, id]) => id === "cht_2")).toBe(
    true,
  );
  await type("Next question");
  vi.mocked(askRifza).mockResolvedValue({ ...answered, id: "t9" });
  await act(async () => button("Ask").click());
  await settle();
  expect(vi.mocked(askRifza).mock.calls[0][1].chatId).toBe("cht_2");
});

// Seen live 17 Dec 2026: right after New chat the list of earlier chats
// disappeared until a question was asked.
it("keeps earlier chats one click away in a new, empty chat", async () => {
  vi.mocked(getTurns).mockResolvedValue({
    turns: [],
    chatId: "cht_new",
    available: true,
  });
  vi.mocked(listChats).mockResolvedValue({
    chats: [
      { id: "cht_new", title: "", turns: 0, createdAt: "2026-12-17T08:00:00Z" },
      {
        id: "cht_old",
        title: "Old question",
        turns: 3,
        createdAt: "2026-12-10T08:00:00Z",
      },
    ],
  });
  await show();
  const picker = host.querySelector('[aria-label="Earlier chats"]');
  expect(picker).not.toBeNull();
  // Seen live 19 Dec 2026: the picker showed "cht_KZTY…", the chat's id.
  expect(picker?.textContent).toContain("New chat");
  expect(picker?.textContent).not.toContain("cht_new");
});

// Owner, 17 Dec 2026: paid lookups only after the owner's yes.
it("asks before buying live data and buys only on Approve", async () => {
  const waiting: RifzaTurn = {
    ...answered,
    status: "waiting",
    answer: "",
    approval: {
      lookups: [
        {
          callId: "c1",
          tool: "google_results",
          label: "Google's live top 10 for “best mugs”",
          maxCredits: 3,
        },
      ],
      maxCredits: 3,
    },
  };
  vi.mocked(getTurns).mockResolvedValue({
    turns: [waiting],
    chatId: "cht_1",
    available: true,
  });
  vi.mocked(approveTurn).mockResolvedValue({ ...answered, id: waiting.id });
  await show();
  expect(host.textContent).toContain("Google's live top 10 for “best mugs”");
  expect(host.textContent).toContain("Nothing is bought until you approve.");
  expect(approveTurn).not.toHaveBeenCalled();
  await act(async () => button("Approve (up to 3 credits)").click());
  await settle();
  expect(approveTurn).toHaveBeenCalledTimes(1);
  expect(vi.mocked(approveTurn).mock.calls[0][1]).toEqual({
    turnId: waiting.id,
    approve: true,
  });
});

it("lets the owner answer without buying", async () => {
  vi.mocked(getTurns).mockResolvedValue({
    turns: [
      {
        ...answered,
        status: "waiting",
        answer: "",
        approval: {
          lookups: [
            {
              callId: "c1",
              tool: "competitors",
              label: "Competitors",
              maxCredits: 18,
            },
          ],
          maxCredits: 18,
        },
      },
    ],
    chatId: "cht_1",
    available: true,
  });
  vi.mocked(approveTurn).mockResolvedValue(answered);
  await show();
  await act(async () => button("Not now").click());
  await settle();
  expect(vi.mocked(approveTurn).mock.calls[0][1]).toEqual({
    turnId: answered.id,
    approve: false,
  });
});

it("asks before changing the website, with no credits to spend", async () => {
  vi.mocked(getTurns).mockResolvedValue({
    turns: [
      {
        ...answered,
        status: "waiting",
        answer: "",
        approval: {
          lookups: [
            {
              callId: "c1",
              tool: "change_title",
              label:
                "Change the Google title to “Pricing for agencies” on /pricing",
              maxCredits: 0,
            },
          ],
          maxCredits: 0,
        },
      },
    ],
    chatId: "cht_1",
    available: true,
  });
  await show();
  expect(host.textContent).toContain("GrowMy wants to change your website");
  expect(host.textContent).toContain("you publish in Fix it");
  expect(host.textContent).not.toContain("credits for the data");
  expect(button("Approve")).toBeTruthy();
});
