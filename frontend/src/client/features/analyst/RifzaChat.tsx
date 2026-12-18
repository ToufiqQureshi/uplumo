import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Bot, Plus, Send } from "lucide-react";
import { Button } from "@/client/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/client/components/ui/select";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import { ApiError } from "@/client/lib/uplumoApi";
import type { BriefItem } from "./analystApi";
import { GrowMyAnswer } from "./GrowMyAnswer";
import {
  askRifza,
  getTurns,
  listChats,
  newChat,
  rifzaChatsKey,
  rifzaTurnsKey,
  toolNames,
  type RifzaTurn,
} from "./rifzaChatApi";

const MAX_QUESTION = 2000;

/** Quick replies answered from this week's brief, on the screen: free. */
const BRIEF_REPLIES: {
  label: string;
  pick: (b: QuickItems) => BriefItem[];
  empty: string;
}[] = [
  {
    label: "What should I do first?",
    pick: (b) => b.actions,
    empty: "Nothing urgent this week.",
  },
  {
    label: "What went well?",
    pick: (b) => b.wins,
    empty: "No clear wins this week.",
  },
  {
    label: "What should I watch?",
    pick: (b) => b.watch,
    empty: "Nothing to watch this week.",
  },
];

type Local = { question: string; items: BriefItem[]; empty: string };

/** The week's items the quick replies answer from: the report or the brief. */
export type QuickItems = {
  actions: BriefItem[];
  wins: BriefItem[];
  watch: BriefItem[];
};

/**
 * GrowMy's chat. Quick replies come from this week's brief and cost nothing;
 * a typed question is answered by GrowMy from the website's data and spends
 * GrowMy credits. When those run out, GrowMy asks before using the plan's.
 */
export function RifzaChat({
  projectId,
  brief,
  prefill = null,
}: {
  projectId: string;
  brief: QuickItems | null;
  /** A question the page puts in the box, e.g. from a finding's Ask. */
  prefill?: { text: string; at: number } | null;
}) {
  const client = useQueryClient();
  const [draft, setDraft] = useState(prefill?.text ?? "");
  const [shownPrefill, setShownPrefill] = useState(prefill);
  if (prefill !== shownPrefill) {
    // A new Ask from the page fills the box; the owner still sends it.
    setShownPrefill(prefill);
    if (prefill) setDraft(prefill.text);
  }
  const [local, setLocal] = useState<Local[]>([]);
  // The question waiting for a yes to the plan's credits, with its key.
  const [needsYes, setNeedsYes] = useState<{
    question: string;
    key: string;
  } | null>(null);
  // The chat on screen; empty means the latest.
  const [chatId, setChatId] = useState("");
  const turns = useQuery({
    queryKey: rifzaTurnsKey(projectId, chatId),
    queryFn: () => getTurns(projectId, chatId),
    retry: false,
  });
  // Earlier chats are kept; listing them reads rows only.
  const chats = useQuery({
    queryKey: rifzaChatsKey(projectId),
    queryFn: () => listChats(projectId),
    retry: false,
  });
  const ask = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: (input: {
      question: string;
      key: string;
      useWorkspaceCredits: boolean;
    }) =>
      askRifza(projectId, {
        question: input.question,
        idempotencyKey: input.key,
        useWorkspaceCredits: input.useWorkspaceCredits,
        chatId: turns.data?.chatId ?? chatId,
      }),
    onSuccess: () => {
      setNeedsYes(null);
      setDraft("");
      return client.invalidateQueries({ queryKey: ["analyst", projectId] });
    },
    onError: (error, input) => {
      if (error instanceof ApiError && error.code === "rifza_credits") {
        // A new key: the refused attempt bought nothing.
        setNeedsYes({ question: input.question, key: crypto.randomUUID() });
      }
      void client.invalidateQueries({ queryKey: rifzaTurnsKey(projectId) });
    },
  });
  const clear = useMutation({
    retry: false,
    mutationFn: () => newChat(projectId),
    onSuccess: (next) => {
      setLocal([]);
      setChatId(next.chatId);
      return client.invalidateQueries({ queryKey: rifzaChatsKey(projectId) });
    },
  });
  const chatItems = (chats.data?.chats ?? [])
    .filter((c) => c.turns > 0)
    .map((c) => ({
      value: c.id,
      label: `${c.title || "Chat"} · ${new Date(c.createdAt).toLocaleDateString("en-US", { day: "numeric", month: "short" })}`,
    }));
  const question = draft.trim();
  const send = () => {
    if (!question || ask.isPending) return;
    ask.mutate({
      question,
      key: crypto.randomUUID(),
      useWorkspaceCredits: false,
    });
  };
  const list = turns.data?.turns ?? [];
  const available = turns.data?.available ?? false;
  const box = useRef<HTMLTextAreaElement>(null);
  const scroller = useRef<HTMLDivElement>(null);
  // The box is pinned under the chat: bring it into view on small screens
  // so the owner sees the question waiting there.
  useEffect(() => {
    if (!prefill || !available) return;
    box.current?.scrollIntoView?.({ behavior: "smooth", block: "nearest" });
    box.current?.focus({ preventScroll: true });
  }, [prefill, available]);
  // Show the newest message: scroll the chat itself, never the page.
  const shown = list.length + local.length + (ask.isPending ? 1 : 0);
  const lastStatus = list.at(-1)?.status;
  useEffect(() => {
    const el = scroller.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [shown, lastStatus]);

  return (
    <section
      aria-label="Chat with GrowMy"
      className="flex flex-col gap-4 rounded-xl border border-border p-4 md:p-5 max-h-[80dvh] lg:max-h-[calc(100dvh-2rem)]"
    >
      <header className="flex shrink-0 items-center gap-3">
        <span className="flex size-9 items-center justify-center rounded-full bg-primary text-primary-foreground">
          <Bot className="size-5" aria-hidden />
        </span>
        <div className="min-w-0 flex-1">
          <h2 className="font-semibold">Ask GrowMy</h2>
          <p className="text-xs text-muted-foreground">
            Answers from your Search Console, Analytics, rankings, opportunities
            and site audit, and live data when needed.
          </p>
        </div>
        {list.length > 0 || local.length > 0 ? (
          <Button
            variant="ghost"
            size="sm"
            disabled={clear.isPending || ask.isPending}
            onClick={() => clear.mutate()}
          >
            <Plus className="size-4" aria-hidden /> New chat
          </Button>
        ) : null}
      </header>
      {/* Shown once there is another chat to go back to, including right
          after New chat, when the one on screen has no question yet. */}
      {chatItems.some((c) => c.value !== (turns.data?.chatId ?? chatId)) ? (
        <Select
          items={chatItems}
          value={turns.data?.chatId ?? chatId}
          onValueChange={(value) => {
            if (value !== null) {
              setLocal([]);
              setChatId(value);
            }
          }}
        >
          <SelectTrigger className="w-full shrink-0" aria-label="Earlier chats">
            <SelectValue placeholder="Earlier chats" />
          </SelectTrigger>
          <SelectContent>
            {chatItems.map((item) => (
              <SelectItem key={item.value} value={item.value}>
                {item.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      ) : null}

      <div
        ref={scroller}
        data-testid="growmy-chat-scroll"
        className="relative -mx-1 min-h-48 flex-1 overflow-y-auto px-1"
      >
        <ol className="space-y-4" aria-live="polite">
          {list.map((t) => (
            <TurnView key={t.id} projectId={projectId} turn={t} />
          ))}
          {local.map((l, i) => (
            <li key={`local-${i}`} className="space-y-2">
              <Bubble from="you">{l.question}</Bubble>
              <Bubble from="rifza">
                {l.items.length === 0 ? (
                  l.empty
                ) : (
                  <ul className="list-disc space-y-1 pl-5">
                    {l.items.map((item) => (
                      <li key={item.title}>
                        <span className="font-medium">{item.title}</span>
                        {item.detail ? ` — ${item.detail}` : ""}
                      </li>
                    ))}
                  </ul>
                )}
              </Bubble>
            </li>
          ))}
          {ask.isPending && ask.variables ? (
            <li className="space-y-2">
              <Bubble from="you">{ask.variables.question}</Bubble>
              <Bubble from="rifza">
                <span className="text-muted-foreground">
                  Reading your data…
                </span>
              </Bubble>
            </li>
          ) : null}
        </ol>
      </div>

      <div className="shrink-0 space-y-3">
        {brief ? (
          <div className="flex flex-wrap gap-2">
            {BRIEF_REPLIES.map((r) => (
              <Button
                key={r.label}
                variant="outline"
                size="sm"
                onClick={() =>
                  setLocal((prev) => [
                    ...prev,
                    { question: r.label, items: r.pick(brief), empty: r.empty },
                  ])
                }
              >
                {r.label}
              </Button>
            ))}
          </div>
        ) : null}

        {needsYes ? (
          <div
            role="alert"
            className="space-y-2 rounded-lg border border-border p-3 text-sm"
          >
            <p>
              GrowMy has used this period's GrowMy credits. Use your plan's
              credits for this answer?
            </p>
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                disabled={ask.isPending}
                onClick={() =>
                  ask.mutate({ ...needsYes, useWorkspaceCredits: true })
                }
              >
                Use plan credits
              </Button>
              <Button
                size="sm"
                variant="outline"
                render={<Link to="/billing" hash="rifza" />}
              >
                Renew GrowMy
              </Button>
              <Button
                size="sm"
                variant="ghost"
                onClick={() => setNeedsYes(null)}
              >
                Not now
              </Button>
            </div>
          </div>
        ) : ask.isError ? (
          <p role="alert" className="text-sm text-destructive">
            {getStandardErrorMessage(ask.error)}
          </p>
        ) : null}

        {available ? (
          <form
            className="space-y-2"
            onSubmit={(event) => {
              event.preventDefault();
              send();
            }}
          >
            <label htmlFor="rifza-question" className="sr-only">
              Your question
            </label>
            <textarea
              ref={box}
              id="rifza-question"
              rows={2}
              maxLength={MAX_QUESTION}
              value={draft}
              placeholder="Ask about your rankings, traffic, pages or competitors"
              className="w-full resize-y rounded-md border border-input bg-background px-3 py-2 text-sm"
              onChange={(event) => setDraft(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === "Enter" && !event.shiftKey) {
                  event.preventDefault();
                  send();
                }
              }}
            />
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="text-xs text-muted-foreground">
                Each answer uses GrowMy credits for what it really costs,
                usually a few; live data lookups cost more.
                {brief ? " Quick replies above are free." : ""}
              </p>
              <Button type="submit" disabled={!question || ask.isPending}>
                <Send className="size-4" aria-hidden /> Ask
              </Button>
            </div>
          </form>
        ) : turns.isSuccess ? (
          <p className="text-sm text-muted-foreground">
            Typed questions are not set up on this server yet. Quick replies
            work.
          </p>
        ) : null}
      </div>
    </section>
  );
}

function TurnView({ projectId, turn }: { projectId: string; turn: RifzaTurn }) {
  return (
    <li className="space-y-2">
      <Bubble from="you">{turn.question}</Bubble>
      {turn.status === "done" ? (
        <Bubble from="rifza">
          <GrowMyAnswer projectId={projectId}>{turn.answer}</GrowMyAnswer>
          <p className="mt-2 text-xs text-muted-foreground">
            {turn.tools.length > 0 ? `Used ${toolNames(turn.tools)}. ` : ""}
            {turn.credits > 0
              ? `${turn.credits.toLocaleString("en-US")} ${
                  turn.fundedBy === "rifza" ? "GrowMy" : "plan"
                } credits.`
              : ""}
          </p>
        </Bubble>
      ) : turn.status === "failed" ? (
        <Bubble from="rifza">
          <span className="text-destructive">{turn.error}</span>
        </Bubble>
      ) : (
        <Bubble from="rifza">
          <span className="text-muted-foreground">Still answering…</span>
        </Bubble>
      )}
    </li>
  );
}

function Bubble({
  from,
  children,
}: {
  from: "you" | "rifza";
  children: React.ReactNode;
}) {
  return (
    <div className={from === "you" ? "flex justify-end" : "flex justify-start"}>
      <div
        className={
          from === "you"
            ? "max-w-[85%] rounded-2xl rounded-br-sm bg-primary px-4 py-2 text-sm whitespace-pre-wrap text-primary-foreground"
            : "max-w-[85%] rounded-2xl rounded-bl-sm bg-muted px-4 py-2 text-sm"
        }
      >
        <span className="sr-only">{from === "you" ? "You: " : "GrowMy: "}</span>
        {children}
      </div>
    </div>
  );
}
