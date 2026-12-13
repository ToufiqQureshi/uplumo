import { z } from "zod";
import { apiRequest } from "@/client/lib/uplumoApi";

const topicSchema = z.enum([
  "business",
  "audience",
  "competitors",
  "pages",
  "conversion",
  "other",
]);
export type Topic = z.infer<typeof topicSchema>;

const memorySchema = z.object({
  facts: z.array(
    z.object({
      id: z.string(),
      topic: topicSchema,
      fact: z.string(),
      // "context": read from the project's Context page, edited there.
      source: z.enum(["owner", "growmy", "context"]),
      createdAt: z.string(),
    }),
  ),
  questions: z.array(
    z.object({
      topic: topicSchema,
      question: z.string(),
      placeholder: z.string(),
    }),
  ),
  max: z.number(),
});
export type Memory = z.infer<typeof memorySchema>;
export type Fact = Memory["facts"][number];

/** Under ["analyst", projectId] so a chat answer that saved a fact refreshes it. */
export const memoryKey = (projectId: string) =>
  ["analyst", projectId, "memory"] as const;

function path(projectId: string, action: string) {
  return `/api/v1/projects/${encodeURIComponent(projectId)}/analyst/${action}`;
}

/** What GrowMy knows about the business. Free: rows only. */
export function getMemory(projectId: string) {
  return apiRequest(path(projectId, "memory"), memorySchema, "POST", {});
}

export function addFact(
  projectId: string,
  input: { topic: Topic; fact: string },
) {
  return apiRequest(path(projectId, "memory/add"), memorySchema, "POST", input);
}

export function updateFact(
  projectId: string,
  input: { id: string; fact: string },
) {
  return apiRequest(
    path(projectId, "memory/update"),
    memorySchema,
    "POST",
    input,
  );
}

export function deleteFact(projectId: string, id: string) {
  return apiRequest(path(projectId, "memory/delete"), memorySchema, "POST", {
    id,
  });
}

export const TOPIC_LABELS: Record<Topic, string> = {
  business: "Business",
  audience: "Customers",
  competitors: "Competitors",
  pages: "Key pages",
  conversion: "Leads and sales",
  other: "Other",
};

export const MAX_FACT = 300;
