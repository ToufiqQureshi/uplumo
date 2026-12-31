import { useRef } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { Check, ExternalLink, EyeOff, FilePlus2, Undo2 } from "lucide-react";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import { EditPageButton } from "@/client/features/content-editor/EditPageButton";
import { OpportunityFacts } from "@/client/features/search-performance/OpportunityFacts";
import {
  KIND_HINTS,
  KIND_LABELS,
} from "@/client/features/search-performance/opportunities";
import {
  opportunitiesQueryKey,
  openOpportunityDraft,
  setOpportunityStatus,
  type OpportunitiesOverview,
  type Opportunity,
} from "@/client/features/search-performance/opportunitiesApi";
import { getStandardErrorMessage } from "@/client/lib/error-messages";

/** Opens the card's draft, which the server makes the first time only: a
 *  second click, or a second tab, reopens the same one. It saves a draft and
 *  nothing else: no brief or AI action runs, so it costs nothing. */
function WriteNewArticleButton({
  projectId,
  item,
}: {
  projectId: string;
  item: Opportunity;
}) {
  const navigate = useNavigate();
  // Two clicks in one tick are one request (the server also returns one draft).
  const opening = useRef(false);
  const create = useMutation({
    mutationFn: () => openOpportunityDraft(projectId, item.id),
    onSettled: () => {
      opening.current = false;
    },
    onSuccess: ({ draftId }) =>
      navigate({
        to: "/p/$projectId/content-editor",
        params: { projectId },
        search: { draft: draftId, keyword: item.query },
      }),
  });
  return (
    <span className="inline-flex flex-col items-start gap-1">
      <Button
        size="sm"
        disabled={create.isPending}
        onClick={() => {
          if (opening.current) return;
          opening.current = true;
          create.mutate();
        }}
      >
        <FilePlus2 data-icon="inline-start" aria-hidden />
        {create.isPending ? "Opening…" : "Write new article"}
      </Button>
      {create.isError ? (
        <span role="alert" className="text-xs text-destructive">
          {getStandardErrorMessage(create.error)}
        </span>
      ) : null}
    </span>
  );
}

/** Opens an address in a new tab, to look at it. It reads nothing and buys
 *  nothing. */
function OpenPageButton({ url }: { url: string }) {
  return (
    <Button
      size="sm"
      nativeButton={false}
      render={<a href={url} target="_blank" rel="noopener noreferrer" />}
    >
      <ExternalLink data-icon="inline-start" aria-hidden />
      Open page
    </Button>
  );
}

function pageLabel(url: string): string {
  try {
    const parsed = new URL(url);
    return parsed.pathname === "/" ? parsed.host : parsed.pathname;
  } catch {
    return url;
  }
}

/** One thing to do: the search, the page, what it is worth, who ranks above,
 *  one to three steps and the buttons. Only what the data holds is shown. */
export function OpportunityCard({
  projectId,
  item,
}: {
  projectId: string;
  item: Opportunity;
}) {
  const queryClient = useQueryClient();
  const settle = useMutation({
    meta: { errorToast: false },
    mutationFn: (status: "new" | "done" | "ignored") =>
      setOpportunityStatus(projectId, { id: item.id, status }),
    onSuccess: (updated) =>
      queryClient.setQueryData(
        opportunitiesQueryKey(projectId),
        (current?: OpportunitiesOverview) =>
          current
            ? {
                ...current,
                opportunities: current.opportunities.map((row) =>
                  row.id === updated.id ? updated : row,
                ),
              }
            : current,
      ),
  });
  const settled = item.status !== "new";
  const reviewAddresses = item.kind === "foreign_hosts";
  const title = reviewAddresses
    ? "Check these website addresses"
    : item.query || pageLabel(item.page);
  return (
    <article
      className={
        settled
          ? "space-y-3 rounded-xl border bg-card p-4 opacity-70"
          : "space-y-3 rounded-xl border bg-card p-4"
      }
      aria-label={title}
    >
      <header className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0 space-y-0.5">
          <h3 className="text-base font-semibold break-words">{title}</h3>
          {reviewAddresses ? (
            <p className="text-sm text-muted-foreground">
              Google sent clicks to these addresses under your website name.
            </p>
          ) : item.page ? (
            <p className="text-xs break-all text-muted-foreground">
              {item.page}
            </p>
          ) : null}
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          {reviewAddresses ? null : (
            <Badge variant="secondary" title={KIND_HINTS[item.kind]}>
              {KIND_LABELS[item.kind]}
            </Badge>
          )}
          {settled ? (
            <Badge variant="outline">
              {item.status === "done" ? "Done" : "Ignored"}
            </Badge>
          ) : null}
        </div>
      </header>

      <OpportunityFacts item={item} />

      {reviewAddresses ? (
        <p className="text-sm">
          {item.action === "review_addresses"
            ? item.steps[0]
            : "Ask whoever manages your website to check these addresses."}
        </p>
      ) : (
        <ol className="list-decimal space-y-1.5 pl-5 text-sm">
          {item.steps.map((step) => (
            <li key={step}>{step}</li>
          ))}
        </ol>
      )}

      <div className="flex flex-wrap items-start gap-2">
        {!settled && !reviewAddresses ? (
          item.action === "open_page" && item.page ? (
            <OpenPageButton url={item.page} />
          ) : item.action === "edit_page" && item.page ? (
            <EditPageButton
              projectId={projectId}
              url={item.page}
              keyword={item.query || undefined}
              size="sm"
              variant="default"
              label="Edit page in Content Editor"
            />
          ) : (
            <WriteNewArticleButton projectId={projectId} item={item} />
          )
        ) : null}
        {settled ? (
          <Button
            size="sm"
            variant="outline"
            disabled={settle.isPending}
            onClick={() => settle.mutate("new")}
          >
            <Undo2 data-icon="inline-start" aria-hidden />
            Put back
          </Button>
        ) : (
          <>
            <Button
              size="sm"
              variant="outline"
              disabled={settle.isPending}
              onClick={() => settle.mutate("done")}
            >
              <Check data-icon="inline-start" aria-hidden />
              Mark done
            </Button>
            <Button
              size="sm"
              variant="ghost"
              disabled={settle.isPending}
              onClick={() => settle.mutate("ignored")}
            >
              <EyeOff data-icon="inline-start" aria-hidden />
              Ignore
            </Button>
          </>
        )}
        {settle.isError ? (
          <span role="alert" className="text-xs text-destructive">
            {getStandardErrorMessage(settle.error)}
          </span>
        ) : null}
      </div>
    </article>
  );
}
