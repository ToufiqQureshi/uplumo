import { z } from "zod";
import { apiRequest } from "@/client/lib/uplumoApi";

const turnSchema = z.object({
  id: z.string(),
  question: z.string(),
  answer: z.string(),
  tools: z.array(z.string()),
  credits: z.number(),
  fundedBy: z.enum(["rifza", "workspace"]),
  status: z.enum(["running", "waiting", "done", "failed"]),
  error: z.string(),
  createdAt: z.string(),
  // The paid lookups a waiting turn asks the owner to approve.
  approval: z
    .object({
      lookups: z.array(
        z.object({
          callId: z.string(),
          tool: z.string(),
          label: z.string(),
          maxCredits: z.number(),
        }),
      ),
      maxCredits: z.number(),
    })
    .nullish(),
});
export type RifzaTurn = z.infer<typeof turnSchema>;

const turnsSchema = z.object({
  turns: z.array(turnSchema),
  // The chat these turns belong to: the one asked for, or the latest.
  chatId: z.string(),
  // False until the server has a model for GrowMy's chat.
  available: z.boolean(),
});

function path(projectId: string, action: string) {
  return `/api/v1/projects/${encodeURIComponent(projectId)}/analyst/chat/${action}`;
}

export const rifzaTurnsKey = (projectId: string, chatId = "") =>
  ["analyst", projectId, "chat", chatId] as const;

export const rifzaChatsKey = (projectId: string) =>
  ["analyst", projectId, "chats"] as const;

/** One conversation's turns; the latest when chatId is empty. Reads rows. */
export function getTurns(projectId: string, chatId = "") {
  return apiRequest(path(projectId, "turns"), turnsSchema, "POST", {
    chatId,
  });
}

const chatsSchema = z.object({
  chats: z
    .array(
      z.object({
        id: z.string(),
        title: z.string(),
        turns: z.number(),
        createdAt: z.string(),
      }),
    )
    .nullable()
    .transform((v) => v ?? []),
});

/** The website's conversations, newest first. Reads rows only. */
export function listChats(projectId: string) {
  return apiRequest(path(projectId, "list"), chatsSchema, "POST", {});
}

/**
 * Asks GrowMy one question. Spends GrowMy credits (or, with
 * useWorkspaceCredits, the plan's after the customer said yes). The same
 * idempotency key returns the stored answer instead of paying again.
 */
export function askRifza(
  projectId: string,
  input: {
    question: string;
    idempotencyKey: string;
    useWorkspaceCredits: boolean;
    chatId: string;
  },
) {
  return apiRequest(path(projectId, "ask"), turnSchema, "POST", input);
}

/**
 * Answers a turn waiting for approval. Yes buys the lookups it named (at
 * most the credits shown) and lets GrowMy finish; no answers without them.
 */
export function approveTurn(
  projectId: string,
  input: { turnId: string; approve: boolean },
) {
  return apiRequest(path(projectId, "approve"), turnSchema, "POST", input);
}

/** Starts a new chat and keeps the earlier ones. Spends nothing. */
export function newChat(projectId: string) {
  return apiRequest(
    path(projectId, "clear"),
    z.object({ chatId: z.string() }),
    "POST",
    {},
  );
}

/** Plain names for the tools GrowMy used, for the line under an answer. */
const TOOL_NAMES: Record<string, string> = {
  search_console: "Search Console",
  analytics: "Google Analytics",
  rankings: "rank tracking",
  opportunities: "opportunities",
  site_audit: "site audit",
  keyword_metrics: "live keyword data",
  competitors: "live competitor data",
  google_results: "live Google results",
  propose_site_audit: "a site audit proposal",
  remember: "memory (saved what you told it)",
  ai_visibility: "AI visibility",
  local_visibility: "Local Visibility",
  backlinks: "saved backlinks",
  read_page: "your page",
  site_pages: "Fix it pages",
  change_title: "Fix it",
};

export function toolNames(tools: string[]): string {
  return tools.map((t) => TOOL_NAMES[t] ?? t).join(", ");
}
