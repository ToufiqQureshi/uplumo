import { useMemo } from "react";
import { Button } from "@/client/components/ui/button";
import { copiedFrom } from "./copy-check";
import { plainText } from "./PlagiarismCard";
import type { SearchBrief } from "./contentEditorApi";

/**
 * Free copied-text check: the draft against the full text of the top Google
 * pages the search brief already read. Shows which page carries which of
 * the draft's sentences. Not a whole-web check.
 */
export function CopiedTextCard({
  brief,
  content,
  onOpenBrief,
}: {
  brief: SearchBrief | null;
  content: string;
  onOpenBrief: () => void;
}) {
  const text = useMemo(() => plainText(content), [content]);
  const result = useMemo(
    () => (brief ? copiedFrom(text, brief.competitors) : null),
    [brief, text],
  );
  return (
    <section
      aria-label="Copied text check"
      className="space-y-2 rounded-lg border p-3 text-sm"
    >
      <p className="font-medium">Copied text check · free</p>
      {!brief || !result ? (
        <>
          <p className="text-xs text-muted-foreground">
            Compares this draft with the top Google pages for its topic. Build
            the search brief first.
          </p>
          <Button size="sm" variant="outline" onClick={onOpenBrief}>
            Open search brief
          </Button>
        </>
      ) : result.checked === 0 ? (
        <p className="text-xs text-muted-foreground">
          Write a few full sentences to compare.
        </p>
      ) : (
        <div role="status" className="space-y-2">
          <p>
            <span className="font-medium">
              {result.copied === 0
                ? `No copied text in the top ${brief.competitors.length} pages`
                : `${result.copied} of ${result.checked} sentences found on top pages`}
            </span>
          </p>
          <ul className="space-y-2">
            {result.pages.map((page) => (
              <li key={page.url} className="min-w-0">
                <a
                  href={page.url}
                  target="_blank"
                  rel="noreferrer"
                  className="block truncate text-primary underline underline-offset-2"
                  title={page.url}
                >
                  {page.title || page.domain}
                </a>
                <span className="text-xs text-muted-foreground">
                  {page.domain} · {page.sentences.length} sentence
                  {page.sentences.length === 1 ? "" : "s"}
                </span>
                <ul className="mt-1 space-y-1 border-l-2 border-destructive/40 pl-2 text-xs text-muted-foreground">
                  {page.sentences.slice(0, 3).map((sentence) => (
                    <li key={sentence} className="line-clamp-2">
                      {sentence}
                    </li>
                  ))}
                </ul>
              </li>
            ))}
          </ul>
          <p className="text-[11px] text-muted-foreground">
            Checked against the {brief.competitors.length} top Google pages in
            your search brief, not the whole web.
          </p>
        </div>
      )}
    </section>
  );
}
