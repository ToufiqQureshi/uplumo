import { useMutation } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { PenLine } from "lucide-react";
import { Button } from "@/client/components/ui/button";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import { importPageDraft } from "./contentEditorApi";

/**
 * One click from any page list to that page's content in the editor. The
 * first click copies the page into a draft; later clicks reopen the draft.
 */
export function EditPageButton({
  projectId,
  url,
  keyword,
  resolveKeyword,
  size = "sm",
  variant = "outline",
  label = "Edit in Content Editor",
  onBeforeOpen,
}: {
  projectId: string;
  url: string;
  /** The target keyword the editor's research starts from. */
  keyword?: string;
  /** Finds the keyword when the click needs it (a free read). A failure just
   *  opens the page without one. Used only when `keyword` is not given. */
  resolveKeyword?: () => Promise<string | undefined>;
  size?: "sm" | "default";
  variant?: "outline" | "ghost" | "default";
  label?: string;
  /** Runs first; returning false cancels the click. */
  onBeforeOpen?: () => boolean;
}) {
  const navigate = useNavigate();
  const open = useMutation({
    mutationFn: async () => {
      // The page is copied and its top search looked up together, so the
      // lookup adds no waiting; a failed lookup never blocks the editor.
      const [draft, found] = await Promise.all([
        importPageDraft(projectId, url),
        keyword || !resolveKeyword
          ? undefined
          : resolveKeyword().catch(() => undefined),
      ]);
      return { draft, keyword: keyword || found };
    },
    onSuccess: ({ draft, keyword: target }) =>
      navigate({
        to: "/p/$projectId/content-editor",
        params: { projectId },
        search: {
          draft: draft.id,
          ...(target ? { keyword: target } : {}),
        },
      }),
  });
  return (
    <span className="inline-flex flex-col items-start gap-1">
      <Button
        size={size}
        variant={variant}
        disabled={open.isPending}
        aria-label={`${label}: ${url}`}
        onClick={() => {
          if (onBeforeOpen && !onBeforeOpen()) return;
          open.mutate();
        }}
      >
        <PenLine data-icon="inline-start" aria-hidden />
        {open.isPending ? "Opening…" : label}
      </Button>
      {open.isError ? (
        <span role="alert" className="text-xs text-destructive">
          {getStandardErrorMessage(open.error)}
        </span>
      ) : null}
    </span>
  );
}
