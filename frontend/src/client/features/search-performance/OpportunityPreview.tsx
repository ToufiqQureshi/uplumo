import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { QueryError } from "@/client/components/QueryState";
import { Button } from "@/client/components/ui/button";
import { Input } from "@/client/components/ui/input";
import { EditPageButton } from "@/client/features/content-editor/EditPageButton";
import { formatDateRange } from "@/client/lib/dateWindows";
import { formatCount, formatPosition, KIND_LABELS } from "./opportunities";
import { opportunityPattern, type PatternMode } from "./opportunityPatterns";
import {
  opportunityPreviewOptions,
  type OpportunityFilters,
  type OpportunityPreviewItem,
} from "./opportunitiesApi";

type Field = keyof OpportunityFilters;
type Draft = Partial<Record<Field, { mode: PatternMode; text: string }>>;
const FIELDS: {
  key: Field;
  label: string;
  pages: boolean;
  placeholder: string;
}[] = [
  {
    key: "includePages",
    label: "Pages to include",
    pages: true,
    placeholder: "/services/, /products/",
  },
  {
    key: "excludePages",
    label: "Pages to exclude",
    pages: true,
    placeholder: "/login, /checkout",
  },
  {
    key: "includeQueries",
    label: "Searches to include",
    pages: false,
    placeholder: "A topic, product, or service",
  },
  {
    key: "excludeQueries",
    label: "Searches to exclude",
    pages: false,
    placeholder: "Your brand name or other terms",
  },
];

export function OpportunityPreview({ projectId }: { projectId: string }) {
  const [draft, setDraft] = useState<Draft>({});
  const [submitted, setSubmitted] = useState<OpportunityFilters | null>(null);
  const query = useQuery(opportunityPreviewOptions(projectId, submitted));
  const filters: OpportunityFilters = {};
  for (const field of FIELDS) {
    const value = draft[field.key];
    if (!value) continue;
    const pattern = opportunityPattern(value.mode, value.text);
    if (pattern) filters[field.key] = pattern;
  }
  const overLimit = FIELDS.find(
    ({ key }) => new TextEncoder().encode(filters[key] ?? "").length > 1024,
  );
  const changed =
    submitted !== null && JSON.stringify(filters) !== JSON.stringify(submitted);
  const result = query.data;

  return (
    <section
      className="space-y-4 rounded-xl border bg-card p-4"
      aria-label="Find pages to improve"
    >
      <div>
        <h2 className="text-base font-semibold">Find pages to improve</h2>
        <p className="text-sm text-muted-foreground">
          Use your last three months of Google Search data to find which pages
          and searches to work on. Leave the filters blank to check the whole
          site.
        </p>
      </div>
      <form
        className="space-y-3"
        onSubmit={(event) => {
          event.preventDefault();
          if (
            !overLimit &&
            !query.isFetching &&
            (submitted === null || changed)
          )
            setSubmitted(filters);
        }}
      >
        <div className="grid gap-3 md:grid-cols-2">
          {FIELDS.map(({ key, label, pages, placeholder }) => {
            const field = draft[key] ?? { mode: "contains", text: "" };
            const needsText = field.mode !== "detailed" && field.mode !== "pdf";
            return (
              <fieldset key={key} className="min-w-0 space-y-1">
                <legend className="text-sm font-medium">{label}</legend>
                <div className="flex flex-wrap gap-2">
                  <select
                    className="h-8 rounded-md border bg-background px-2 text-sm"
                    aria-label={`${label} matching rule`}
                    value={field.mode}
                    onChange={(event) => {
                      setDraft({
                        ...draft,
                        [key]: {
                          ...field,
                          mode: event.target.value as PatternMode,
                        },
                      });
                    }}
                  >
                    <option value="contains">Contains any</option>
                    <option value="exact">Exact match</option>
                    <option value="starts">Starts with</option>
                    <option value="ends">Ends with</option>
                    {pages ? (
                      <option value="pdf">PDF files</option>
                    ) : (
                      <option value="detailed">Searches with 4+ words</option>
                    )}
                    <option value="regex">Custom regex</option>
                  </select>
                  {needsText ? (
                    <Input
                      className="h-8 min-w-32 flex-1"
                      aria-label={label}
                      placeholder={
                        field.mode === "regex"
                          ? "Google RE2 pattern"
                          : placeholder
                      }
                      maxLength={1024}
                      value={field.text}
                      onChange={(event) => {
                        setDraft({
                          ...draft,
                          [key]: { ...field, text: event.target.value },
                        });
                      }}
                    />
                  ) : null}
                </div>
              </fieldset>
            );
          })}
        </div>
        <p className="text-xs text-muted-foreground">
          Use commas for multiple URLs, phrases, or words. Each result must pass
          all four filters you fill in.
        </p>
        {overLimit ? (
          <p role="alert" className="text-sm text-destructive">
            The pattern for {overLimit.label.toLowerCase()} is too long. Use
            fewer terms or a shorter pattern.
          </p>
        ) : null}
        <Button
          type="submit"
          size="sm"
          disabled={
            Boolean(overLimit) ||
            query.isFetching ||
            (submitted !== null && !changed)
          }
        >
          {query.isFetching
            ? "Finding pages…"
            : "Find opportunities · 0 credits"}
        </Button>
      </form>
      {changed && !query.isFetching ? (
        <p role="status" className="text-sm text-muted-foreground">
          Run the search to see results for your updated filters.
        </p>
      ) : null}
      {query.isError ? (
        <QueryError
          error={query.error}
          fallback="Could not find opportunities"
          isRetrying={query.isFetching}
          onRetry={() => void query.refetch()}
        />
      ) : null}
      {result && !changed ? (
        <div className="space-y-3" aria-live="polite">
          <p className="text-sm text-muted-foreground">
            Google Search data for {formatDateRange(result)}.{" "}
            {result.truncated
              ? "Google returned only part of the matching data. Narrow the filters to focus the results."
              : null}
          </p>
          {result.items.length ? (
            result.items.map((item) => (
              <PageRecommendation
                key={JSON.stringify([item.kind, item.page, item.query])}
                projectId={projectId}
                item={item}
              />
            ))
          ) : (
            <p className="text-sm">
              No clear opportunities came up for this selection. Try a broader
              search or include more pages.
            </p>
          )}
        </div>
      ) : null}
    </section>
  );
}

function PageRecommendation({
  projectId,
  item,
}: {
  projectId: string;
  item: OpportunityPreviewItem;
}) {
  const clicks = item.pageClicks;
  return (
    <article className="space-y-2 rounded-lg border p-3 text-sm">
      <div>
        <h3 className="font-semibold">
          {item.kind === "dropped_page"
            ? "No recent appearances in this report"
            : KIND_LABELS[item.kind]}
        </h3>
        {item.page ? (
          <p className="break-all text-muted-foreground">{item.page}</p>
        ) : null}
      </div>
      {item.query ? (
        <p>
          <strong>Search to work on</strong> “{item.query}”
        </p>
      ) : null}
      {item.evidence.length > 0 ? (
        <ul className="space-y-1">
          {item.evidence.map((row) => (
            <li key={row.query}>
              <span>{row.query}</span>{" "}
              <span className="text-muted-foreground">
                · {formatCount(row.impressions)} times shown ·{" "}
                {formatCount(row.clicks)} clicks · average place{" "}
                {formatPosition(row.position)}
              </span>
            </li>
          ))}
        </ul>
      ) : null}
      {clicks?.length ? (
        <p className="text-muted-foreground">
          Page clicks, oldest to newest: {clicks.map(formatCount).join(" → ")}
        </p>
      ) : null}
      {item.otherPages?.length ? (
        <p className="break-all text-muted-foreground">
          Other pages shown for this search: {item.otherPages.join(", ")}
        </p>
      ) : null}
      <p>
        <strong>What to do</strong> {item.nextStep}
      </p>
      {item.page ? (
        <div className="flex flex-wrap items-start gap-2">
          {item.kind !== "dropped_page" ? (
            <EditPageButton
              projectId={projectId}
              url={item.page}
              keyword={item.query || undefined}
              label="Work on this page"
            />
          ) : null}
          <Button
            size="sm"
            variant="ghost"
            nativeButton={false}
            render={
              <Link
                to="/p/$projectId/search-performance"
                params={{ projectId }}
                search={{
                  tab: "pages",
                  pageText: item.page,
                  pageMatch: "equals",
                  ...(item.query
                    ? { queryText: item.query, queryMatch: "equals" as const }
                    : {}),
                }}
              />
            }
          >
            Check latest Google numbers
          </Button>
        </div>
      ) : null}
    </article>
  );
}
