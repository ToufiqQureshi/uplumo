import { z } from "zod";
import { apiRequest } from "@/client/lib/uplumoApi";

const turnSchema = z.object({
  id: z.string(),
  question: z.string(),
  answer: z.string(),
  tools: z.array(z.string()),
  credits: z.number(),
  fundedBy: z.enum(["rifza", "workspace"]),
  status: z.enum(["running", "done", "failed"]),
  error: z.string(),
  createdAt: z.string(),
});
export type RifzaTurn = z.infer<typeof turnSchema>;

const turnsSchema = z.object({
  turns: z.array(turnSchema),
  // False until the server has a model for GrowMy's chat.
  available: z.boolean(),
});

function path(projectId: string, action: string) {
  return `/api/v1/projects/${encodeURIComponent(projectId)}/analyst/chat/${action}`;
}

export const rifzaTurnsKey = (projectId: string) =>
  ["analyst", projectId, "chat"] as const;

/** The website's conversation with GrowMy. Reads rows only. */
export function getTurns(projectId: string) {
  return apiRequest(path(projectId, "turns"), turnsSchema, "POST", {});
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
  },
) {
  return apiRequest(path(projectId, "ask"), turnSchema, "POST", input);
}

/** Deletes the website's conversation. Spends nothing. */
export function clearTurns(projectId: string) {
  return apiRequest(
    path(projectId, "clear"),
    z.object({ ok: z.boolean() }),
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
  remember: "memory (saved what you told it)",
};

export function toolNames(tools: string[]): string {
  return tools.map((t) => TOOL_NAMES[t] ?? t).join(", ");
}
