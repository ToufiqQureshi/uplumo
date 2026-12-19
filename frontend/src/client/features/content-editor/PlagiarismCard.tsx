import { useRef } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { z } from "zod";
import { Button } from "@/client/components/ui/button";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import { apiRequest } from "@/client/lib/uplumoApi";

const priceSchema = z.object({
  minWords: z.number(),
  maxWords: z.number(),
  baseWords: z.number(),
  stepWords: z.number(),
  credits: z.array(z.number()),
});
type Price = z.infer<typeof priceSchema>;

const resultSchema = z.object({
  words: z.number(),
  largest: z.number(),
  sources: z.array(
    z.object({
      url: z.string(),
      domain: z.string(),
      title: z.string(),
      snippet: z.string(),
      words: z.number(),
    }),
  ),
  credits: z.number(),
  reused: z.boolean(),
});

const base = (projectId: string) =>
  `/api/v1/projects/${encodeURIComponent(projectId)}/content/plagiarism`;

/** The draft's visible text, without markup, blocks apart. */
export function plainText(html: string) {
  const doc = new DOMParser().parseFromString(html, "text/html");
  for (const node of doc.querySelectorAll("script, style, template")) {
    node.remove();
  }
  // Blocks end with a space, so "<p>One.</p><p>Two.</p>" reads as two
  // sentences, not "One.Two.".
  for (const node of doc.querySelectorAll(
    "p, h1, h2, h3, h4, h5, h6, li, blockquote, div, td, th, br",
  )) {
    node.after(" ");
  }
  return (doc.body.textContent ?? "").replace(/\s+/g, " ").trim();
}

/** Credits for a text of `words` words, from the server's price table. */
export function creditsFor(price: Price, words: number) {
  const step = Math.ceil(
    Math.max(0, words - price.baseWords) / price.stepWords,
  );
  return price.credits[step];
}

/**
 * Checks whether the draft's text already appears on other websites
 * (Copyscape). The price grows with the draft and is shown on the button;
 * the check runs only on a click. Hidden when the check is not offered.
 */
export function PlagiarismCard({
  projectId,
  content,
}: {
  projectId: string;
  content: string;
}) {
  const priceQuery = useQuery({
    queryKey: ["plagiarismPrice", projectId],
    queryFn: () => apiRequest(`${base(projectId)}/price`, priceSchema),
    staleTime: Infinity,
    retry: false,
  });
  const key = useRef<string | null>(null);
  const check = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: (input: { text: string; credits: number }) =>
      apiRequest(base(projectId), resultSchema, "POST", {
        ...input,
        idempotencyKey: crypto.randomUUID(),
      }),
    onSettled: () => {
      key.current = null;
    },
  });
  const price = priceQuery.data;
  if (!price) return null;
  const text = plainText(content);
  const words = text.split(" ").filter(Boolean).length;
  const credits = creditsFor(price, words);
  const tooShort = words < price.minWords;
  const tooLong = words > price.maxWords;
  const result = check.data;
  const found = result?.sources.length ?? 0;
  return (
    <section
      aria-label="Plagiarism check"
      className="space-y-3 rounded-lg border p-3 text-sm"
    >
      <div>
        <p className="font-medium">Plagiarism check</p>
        <p className="text-xs text-muted-foreground">
          Searches the web for pages that carry text from this draft. Your own
          website does not count.
        </p>
      </div>
      <Button
        size="sm"
        variant="outline"
        disabled={check.isPending || tooShort || tooLong}
        onClick={() => {
          // A double click fires twice before the button disables: the
          // second is dropped here, so one click is one check.
          if (key.current !== null) return;
          key.current = "pending";
          check.mutate({ text, credits });
        }}
      >
        {check.isPending
          ? "Checking…"
          : tooShort || tooLong
            ? "Check plagiarism"
            : `Check plagiarism (${credits} credits)`}
      </Button>
      {tooShort ? (
        <p className="text-xs text-muted-foreground">
          Write at least {price.minWords} words first.
        </p>
      ) : null}
      {tooLong ? (
        <p className="text-xs text-muted-foreground">
          Checks take up to {price.maxWords.toLocaleString()} words; this draft
          has {words.toLocaleString()}.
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
            <span className="font-medium">
              {found === 0
                ? "No copies found on other sites"
                : `Found on ${found} other site${found === 1 ? "" : "s"}`}
            </span>{" "}
            <span className="text-muted-foreground">
              {found > 0
                ? `· largest match ${result.largest} of ${result.words} words `
                : ""}
              {result.reused
                ? "· saved check, no credits"
                : `· ${result.credits} credits`}
            </span>
          </p>
          {found > 0 ? (
            <ul className="space-y-2">
              {result.sources.map((s) => (
                <li key={s.url} className="min-w-0">
                  <a
                    href={s.url}
                    target="_blank"
                    rel="noreferrer"
                    className="block truncate text-primary underline underline-offset-2"
                    title={s.url}
                  >
                    {s.title || s.domain}
                  </a>
                  <span className="text-xs text-muted-foreground">
                    {s.domain} · at least {s.words} words match
                  </span>
                  {s.snippet ? (
                    <p className="line-clamp-2 text-xs text-muted-foreground">
                      {s.snippet}
                    </p>
                  ) : null}
                </li>
              ))}
            </ul>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}
