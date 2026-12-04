import { useRef } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { Check, EyeOff, FilePlus2, Undo2 } from "lucide-react";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import { EditPageButton } from "@/client/features/content-editor/EditPageButton";
import {
  formatClicks,
  formatCount,
  formatPercent,
  formatPosition,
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

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-24">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="text-sm font-medium tabular-nums">{value}</dd>
    </div>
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
  const { metrics, enrichment } = item;
  const settled = item.status !== "new";
  const features = [
    enrichment?.features.peopleAlsoAsk ? "People Also Ask" : null,
    enrichment?.features.featuredSnippet ? "Featured snippet" : null,
    enrichment?.features.aiOverview ? "AI Overview" : null,
  ].filter((value): value is string => value !== null);
  const above = (enrichment?.topResults ?? [])
    .filter((result) => result.domain)
    .slice(0, 3);
  const showTarget =
    metrics.targetPosition !== undefined &&
    metrics.targetPosition !== metrics.position &&
    item.kind !== "decay";
  return (
    <article
      className={
        settled
          ? "space-y-3 rounded-xl border bg-card p-4 opacity-70"
          : "space-y-3 rounded-xl border bg-card p-4"
      }
      aria-label={item.query || pageLabel(item.page)}
    >
      <header className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0 space-y-0.5">
          <h3 className="text-base font-semibold break-words">
            {item.query || pageLabel(item.page)}
          </h3>
          {item.page ? (
            <p className="text-xs break-all text-muted-foreground">
              {item.page}
            </p>
          ) : null}
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          <Badge variant="secondary" title={KIND_HINTS[item.kind]}>
            {KIND_LABELS[item.kind]}
          </Badge>
          {settled ? (
            <Badge variant="outline">
              {item.status === "done" ? "Done" : "Ignored"}
            </Badge>
          ) : null}
        </div>
      </header>

      <dl className="flex flex-wrap gap-x-6 gap-y-2">
        <Stat
          label="Extra clicks a month"
          value={`about ${formatClicks(item.impactClicks)}`}
        />
        {item.kind !== "decay" ? (
          <Stat
            label="Position"
            value={
              showTarget
                ? `${formatPosition(metrics.position)} → ${formatPosition(metrics.targetPosition ?? 0)}`
                : formatPosition(metrics.position)
            }
          />
        ) : null}
        <Stat
          label={`Impressions (${metrics.windowDays} days)`}
          value={formatCount(metrics.impressions)}
        />
        <Stat label="Clicks" value={formatCount(metrics.clicks)} />
        {item.kind === "ctr_gap" && metrics.expectedCtr ? (
          <Stat
            label="Click rate"
            value={`${formatPercent(metrics.ctr)} vs ${formatPercent(metrics.expectedCtr)}`}
          />
        ) : null}
        {enrichment?.volume != null ? (
          <Stat
            label="Searches a month"
            value={formatCount(enrichment.volume)}
          />
        ) : null}
        {enrichment?.difficulty != null ? (
          <Stat label="Difficulty" value={`${enrichment.difficulty} / 100`} />
        ) : null}
        {enrichment?.intent ? (
          <Stat label="Intent" value={enrichment.intent} />
        ) : null}
      </dl>
      {metrics.fallbackCurve ? (
        <p className="text-xs text-muted-foreground">
          Estimated with typical click rates: your site has too few searches at
          this position to measure its own.
        </p>
      ) : null}

      {above.length > 0 ? (
        <p className="text-sm">
          <span className="text-muted-foreground">Ranking above you: </span>
          {above.map((result) => result.domain).join(", ")}
        </p>
      ) : null}
      {features.length > 0 ? (
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="text-sm text-muted-foreground">Google shows:</span>
          {features.map((feature) => (
            <Badge key={feature} variant="outline">
              {feature}
            </Badge>
          ))}
        </div>
      ) : null}

      <ol className="list-decimal space-y-1.5 pl-5 text-sm">
        {item.steps.map((step) => (
          <li key={step}>{step}</li>
        ))}
      </ol>

      <div className="flex flex-wrap items-start gap-2">
        {!settled ? (
          item.action === "edit_page" && item.page ? (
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
