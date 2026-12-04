import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { QueryError } from "@/client/components/QueryState";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import { Spinner } from "@/client/components/ui/spinner";
import {
  formatCount,
  formatPosition,
  KIND_LABELS,
} from "@/client/features/search-performance/opportunities";
import { opportunityProofOptions } from "@/client/features/search-performance/opportunitiesApi";

/** Did it work? For things marked done at least four weeks ago, the search's
 *  position and clicks then and now, from the customer's own Search Console.
 *  Reading it is free and runs only when the customer asks. */
export function OpportunityProof({ projectId }: { projectId: string }) {
  const [open, setOpen] = useState(false);
  const query = useQuery(opportunityProofOptions(projectId, open));
  return (
    <section className="space-y-3 rounded-xl border bg-card p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="space-y-0.5">
          <h2 className="text-base font-semibold">Did it work?</h2>
          <p className="text-sm text-muted-foreground">
            What you marked done at least four weeks ago, against Search Console
            now. Free to check.
          </p>
        </div>
        {!open ? (
          <Button size="sm" variant="outline" onClick={() => setOpen(true)}>
            Show results
          </Button>
        ) : null}
      </div>
      {open && query.isPending ? (
        <Spinner className="size-4 text-muted-foreground" />
      ) : null}
      {query.isError ? (
        <QueryError
          error={query.error}
          fallback="Could not read Search Console"
          onRetry={() => void query.refetch()}
          isRetrying={query.isFetching}
        />
      ) : null}
      {query.data ? (
        <ul className="divide-y text-sm">
          {query.data.proofs.map((proof) => (
            <li
              key={proof.id}
              className="flex flex-col gap-1 py-2 sm:flex-row sm:items-center sm:justify-between"
            >
              <span className="min-w-0">
                <span className="font-medium break-words">{proof.query}</span>{" "}
                <span className="text-muted-foreground">
                  {KIND_LABELS[proof.kind]}
                </span>
              </span>
              {proof.after ? (
                <span className="flex flex-wrap items-center gap-2 tabular-nums">
                  Position {formatPosition(proof.before.position)} →{" "}
                  {formatPosition(proof.after.position)}, clicks{" "}
                  {formatCount(proof.before.clicks)} →{" "}
                  {formatCount(proof.after.clicks)}
                  {proof.improved ? <Badge>Better</Badge> : null}
                </span>
              ) : (
                <span className="text-muted-foreground">
                  Google no longer shows this search.
                </span>
              )}
            </li>
          ))}
        </ul>
      ) : null}
    </section>
  );
}
