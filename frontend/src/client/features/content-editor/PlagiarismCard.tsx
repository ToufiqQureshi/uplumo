import { useRef } from "react";
import { useMutation } from "@tanstack/react-query";
import { z } from "zod";
import { Button } from "@/client/components/ui/button";
import { useBillingUsage } from "@/client/features/billing/usageApi";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import { apiRequest } from "@/client/lib/uplumoApi";

const resultSchema = z.object({
  checked: z.number(),
  found: z.number(),
  original: z.number(),
  sources: z.array(
    z.object({
      url: z.string(),
      domain: z.string(),
      title: z.string(),
      sentences: z.number(),
    }),
  ),
  credits: z.number(),
  reused: z.boolean(),
});

/** Runs one check. Spends the flat price once; the same text is free for a week. */
function checkPlagiarism(
  projectId: string,
  input: { text: string; idempotencyKey: string },
) {
  return apiRequest(
    `/api/v1/projects/${encodeURIComponent(projectId)}/content/plagiarism`,
    resultSchema,
    "POST",
    input,
  );
}

/** The draft's visible text, without markup. */
export function plainText(html: string) {
  const doc = new DOMParser().parseFromString(html, "text/html");
  for (const node of doc.querySelectorAll("script, style, template")) {
    node.remove();
  }
  return (doc.body.textContent ?? "").replace(/\s+/g, " ").trim();
}

/**
 * Checks whether the draft's sentences already appear on other websites.
 * The price comes from the billing catalog and is shown on the button; it
 * runs only on a click, never on load.
 */
export function PlagiarismCard({
  projectId,
  content,
}: {
  projectId: string;
  content: string;
}) {
  const usage = useBillingUsage();
  const price = usage.data?.costs.find(
    (c) => c.feature === "ai_writing" && c.action === "plagiarism_check",
  )?.credits;
  const key = useRef<string | null>(null);
  const check = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: (text: string) => {
      key.current = crypto.randomUUID();
      return checkPlagiarism(projectId, { text, idempotencyKey: key.current });
    },
    onSettled: () => {
      key.current = null;
    },
  });
  const words = plainText(content).split(" ").filter(Boolean).length;
  const result = check.data;
  return (
    <section
      aria-label="Plagiarism check"
      className="space-y-3 rounded-lg border p-3 text-sm"
    >
      <div>
        <p className="font-medium">Plagiarism check</p>
        <p className="text-xs text-muted-foreground">
          Searches six sentences of this draft on Google as exact phrases and
          lists other sites that carry them. Your own website does not count.
        </p>
      </div>
      <Button
        size="sm"
        variant="outline"
        disabled={check.isPending || price === undefined || words < 60}
        onClick={() => {
          // A double click fires twice before the button disables: the
          // second is dropped here, so one click is one check.
          if (key.current !== null) return;
          key.current = "pending";
          check.mutate(plainText(content));
        }}
      >
        {check.isPending
          ? "Checking…"
          : price === undefined
            ? "Check plagiarism"
            : `Check plagiarism (${price} credits)`}
      </Button>
      {words < 60 ? (
        <p className="text-xs text-muted-foreground">
          Write at least 60 words first.
        </p>
      ) : null}
      {check.isError ? (
        <p role="alert" className="text-destructive">
          {getStandardErrorMessage(check.error)}
        </p>
      ) : null}
      {result ? (
        <div role="status" className="space-y-2">
          <p>
            <span className="font-medium">{result.original}% original</span>{" "}
            <span className="text-muted-foreground">
              · {result.found} of {result.checked} sentences found elsewhere
              {result.reused
                ? " · saved check, no credits"
                : ` · ${result.credits} credits`}
            </span>
          </p>
          {result.sources.length > 0 ? (
            <ul className="space-y-1">
              {result.sources.map((s) => (
                <li key={s.url} className="truncate">
                  <a
                    href={s.url}
                    target="_blank"
                    rel="noreferrer"
                    className="text-primary underline underline-offset-2"
                    title={s.url}
                  >
                    {s.title || s.domain}
                  </a>{" "}
                  <span className="text-xs text-muted-foreground">
                    {s.domain} · {s.sentences} sentence
                    {s.sentences === 1 ? "" : "s"}
                  </span>
                </li>
              ))}
            </ul>
          ) : (
            <p className="text-muted-foreground">
              None of the checked sentences were found on other sites.
            </p>
          )}
        </div>
      ) : null}
    </section>
  );
}
