import { ArrowRight, MapPin, Star, Store } from "lucide-react";
import { Button } from "@/client/components/ui/button";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/client/components/ui/card";
import {
  type Business,
  type Overview,
  useRunPolling,
} from "./localVisibilityApi";

type Owner = NonNullable<Overview["owner"]>;
const dateFormat = new Intl.DateTimeFormat(undefined, { dateStyle: "medium" });
const numberFormat = new Intl.NumberFormat();

export function BusinessHeader({
  business,
  reputation,
  onEdit,
}: {
  business: Business;
  reputation: Owner["reputation"];
  onEdit: () => void;
}) {
  return (
    <section className="flex flex-wrap items-start gap-4 rounded-xl border bg-card p-5">
      <div className="grid size-14 shrink-0 place-items-center rounded-xl bg-primary/10 text-primary">
        <Store className="size-6" aria-hidden />
      </div>
      <div className="min-w-0 flex-1 space-y-1">
        <h2 className="text-xl font-semibold">{business.title}</h2>
        <p className="text-sm text-muted-foreground">
          {[business.category, business.address].filter(Boolean).join(" · ")}
        </p>
        {reputation ? (
          <p className="flex items-center gap-1.5 text-sm">
            <Star className="size-4 text-warning" aria-hidden />
            {reputation.rating === undefined ? null : (
              <strong>{reputation.rating.toFixed(1)}</strong>
            )}
            <span>
              {numberFormat.format(reputation.reviews)} Google reviews
            </span>
          </p>
        ) : null}
      </div>
      <Button variant="outline" onClick={onEdit}>
        Change business or search
      </Button>
    </section>
  );
}

function Change({
  now,
  before,
  at,
  noun,
}: {
  now: number;
  before?: number;
  at?: string;
  noun: string;
}) {
  if (before === undefined || at === undefined) return null;
  const delta = now - before;
  return (
    <p className="text-xs text-muted-foreground">
      {delta === 0
        ? "No change"
        : `${delta > 0 ? "+" : "−"}${numberFormat.format(Math.abs(delta))} ${noun}`}
      {" since "}
      {dateFormat.format(new Date(at))}
    </p>
  );
}

export function OwnerOverview({
  projectId,
  overview,
  onSelect,
}: {
  projectId: string;
  overview: Overview;
  onSelect: (tab: string) => void;
}) {
  const { reach, reputation, actions = [] } = overview.owner ?? {};
  const term = overview.business?.searchTerm;
  const hasGrid = Boolean(reach?.measured);
  useRunPolling(projectId, overview.runs.check);
  useRunPolling(projectId, overview.runs.grid);
  useRunPolling(projectId, overview.runs.reviews);
  const running = [
    overview.runs.check,
    overview.runs.grid,
    overview.runs.reviews,
  ].some((run) => run?.status === "running");
  return (
    <div className="space-y-4">
      {running ? (
        <p role="status" className="text-sm text-muted-foreground">
          A check is running. Saved results stay visible until it finishes.
        </p>
      ) : null}
      <div className="grid gap-4 sm:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <MapPin className="size-4 text-primary" aria-hidden /> Google Maps
              visibility
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-2">
            {reach ? (
              <Reach reach={reach} term={term} />
            ) : (
              <p className="text-sm text-muted-foreground">
                Run a profile check or grid scan to see where customers find
                you.
              </p>
            )}
            <Button
              size="sm"
              variant="ghost"
              onClick={() => onSelect(hasGrid ? "grid" : "check")}
            >
              {hasGrid ? "Open map rank grid" : "Open profile check"}{" "}
              <ArrowRight data-icon="inline-end" />
            </Button>
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <Star className="size-4 text-warning" aria-hidden /> Customer
              reviews
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-2">
            {reputation ? (
              <>
                <p className="text-2xl font-semibold">
                  {numberFormat.format(reputation.reviews)} reviews
                </p>
                {reputation.peerMedian === undefined ? null : (
                  <p className="text-sm text-muted-foreground">
                    {numberFormat.format(reputation.peerMedian)} median across{" "}
                    {reputation.peers} nearby competitors
                  </p>
                )}
                <Change
                  now={reputation.reviews}
                  before={reputation.previous}
                  at={reputation.previousAt}
                  noun="reviews"
                />
                <p className="text-xs text-muted-foreground">
                  Checked {dateFormat.format(new Date(reputation.at))}
                </p>
              </>
            ) : (
              <p className="text-sm text-muted-foreground">
                Review counts appear after a profile check returns them.
              </p>
            )}
            <Button
              size="sm"
              variant="ghost"
              onClick={() => onSelect("reviews")}
            >
              Open reviews <ArrowRight data-icon="inline-end" />
            </Button>
          </CardContent>
        </Card>
      </div>
      {actions.length ? (
        <Card>
          <CardHeader>
            <CardTitle>What to do first</CardTitle>
          </CardHeader>
          <CardContent>
            <ol className="divide-y">
              {actions.map((action) => (
                <li
                  key={action.title}
                  className="flex flex-wrap items-start justify-between gap-2 py-3 first:pt-0 last:pb-0"
                >
                  <div className="min-w-0 flex-1">
                    <h3 className="font-medium">{action.title}</h3>
                    <p className="text-sm text-muted-foreground">
                      {action.evidence}
                    </p>
                  </div>
                  <Button
                    size="sm"
                    variant="outline"
                    aria-label={`View evidence for ${action.title}`}
                    onClick={() => onSelect(action.tab)}
                  >
                    View evidence
                  </Button>
                </li>
              ))}
            </ol>
          </CardContent>
        </Card>
      ) : null}
    </div>
  );
}

function Reach({
  reach,
  term,
}: {
  reach: NonNullable<Owner["reach"]>;
  term?: string;
}) {
  let headline = `${reach.top3} of ${reach.measured} locations in the top 3`;
  if (reach.rank !== undefined) {
    headline =
      reach.rank > 0
        ? `#${reach.rank} at your address`
        : `Outside the top ${reach.depth} at your address`;
  }
  return (
    <>
      <p className="text-2xl leading-tight font-semibold">{headline}</p>
      <p className="text-sm text-muted-foreground">
        “{term}” · Checked {dateFormat.format(new Date(reach.at))}
        {reach.measured ? ` · ${reach.spacingKm} km apart` : ""}
      </p>
      {reach.measured < reach.total ? (
        <p className="text-xs text-muted-foreground">
          {reach.total - reach.measured} scan points unavailable
        </p>
      ) : null}
      <Change
        now={reach.top3}
        before={reach.previous}
        at={reach.previousAt}
        noun="top-3 locations"
      />
    </>
  );
}
