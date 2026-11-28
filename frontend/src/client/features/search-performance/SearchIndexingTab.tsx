import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { QueryError } from "@/client/components/QueryState";
import { SectionHeader } from "@/client/components/PageHeader";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import { Checkbox } from "@/client/components/ui/checkbox";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/client/components/ui/table";
import { indexNowSetupQueryOptions } from "@/client/features/indexnow/indexNowApi";
import { IndexingPageActions } from "@/client/features/search-performance/IndexingPageActions";
import { SearchConsoleOnlyCard } from "@/client/features/search-performance/SearchConsoleOnlyCard";
import { SearchPerformanceLoadingState } from "@/client/features/search-performance/SearchPerformanceLoadingState";
import {
  MAX_CHECK_PAGES,
  groupByCoverage,
  indexingSummary,
} from "@/client/features/search-performance/searchIndexing";
import {
  inspectSearchPages,
  type IndexingReport,
} from "@/client/features/search-performance/searchPerformanceApi";
import { indexingQueryOptions } from "@/client/features/search-performance/searchPerformanceQueries";
import { getStandardErrorMessage } from "@/client/lib/error-messages";

const PAGE_STEP = 50;

/** Which sitemap pages Google never showed, and Google's own reason for the
 *  ones the user chooses to check. Reading is free and cached; "Check with
 *  Google" runs only on click. */
export function SearchIndexingTab({
  projectId,
  onOpenSitemaps,
}: {
  projectId: string;
  onOpenSitemaps: () => void;
}) {
  const queryClient = useQueryClient();
  const options = indexingQueryOptions(projectId);
  const query = useQuery(options);
  // Setup is a free read; the IndexNow buttons show only when it is ready.
  const indexNow = useQuery(indexNowSetupQueryOptions(projectId));
  const indexNowReady = Boolean(indexNow.data?.included && indexNow.data.key);
  const [selected, setSelected] = useState<string[]>([]);
  const [shown, setShown] = useState(PAGE_STEP);

  const check = useMutation({
    meta: { errorToast: false },
    mutationFn: (urls: string[]) => inspectSearchPages(projectId, urls),
    onSuccess: (data) => {
      queryClient.setQueryData(options.queryKey, (current?: IndexingReport) => {
        if (!current) return current;
        const answers = new Map(
          data.results.flatMap((item) =>
            item.inspection ? [[item.url, item.inspection] as const] : [],
          ),
        );
        return {
          ...current,
          inspectionsRemaining: data.inspectionsRemaining,
          urls: current.urls.map((page) => {
            const inspection = answers.get(page.url);
            return inspection ? { ...page, inspection } : page;
          }),
        };
      });
      setSelected([]);
      const failed = data.results.filter((item) => item.error).length;
      if (failed > 0)
        toast.error(`Google could not check ${failed} of the pages.`);
    },
    onError: (error) =>
      toast.error(getStandardErrorMessage(error, "The check failed")),
  });

  if (query.isPending) return <SearchPerformanceLoadingState />;
  if (query.isError) {
    return (
      <QueryError
        error={query.error}
        fallback="Failed to read your sitemap"
        onRetry={() => void query.refetch()}
        isRetrying={query.isFetching}
      />
    );
  }
  const report = query.data;
  const summary = indexingSummary(report);

  if (report.sitemapsSubmitted === 0) {
    return (
      <div className="space-y-4">
        <p className="flex flex-wrap items-center gap-2 rounded-xl border px-4 py-6 text-sm text-muted-foreground">
          No sitemap is submitted to Google for this property.
          <Button size="sm" variant="outline" onClick={onOpenSitemaps}>
            Open the Sitemaps tab
          </Button>
        </p>
        <SearchConsoleOnlyCard siteUrl={report.siteUrl} projectId={projectId} />
      </div>
    );
  }

  const notSeenUnchecked = report.urls.filter(
    (page) => !page.seenInGoogle && !page.inspection,
  );
  const groups = groupByCoverage(report.urls);
  const unreadable = report.sitemaps.filter((item) => item.error);
  const toggle = (url: string, on: boolean) =>
    setSelected((current) =>
      on ? [...current, url] : current.filter((item) => item !== url),
    );
  const outOfChecks = report.inspectionsRemaining <= 0;

  return (
    <div className="space-y-4">
      {summary ? <p className="text-sm font-medium">{summary}</p> : null}
      <div className="space-y-1 text-xs text-muted-foreground">
        {report.sitemapsTruncated ? (
          <p>Only the first sitemap files were read.</p>
        ) : null}
        {report.analyticsTruncated ? (
          <p>
            Google returned its maximum of 25,000 pages, so a few pages marked
            "never appeared" may have appeared.
          </p>
        ) : null}
        {unreadable.map((item) => (
          <p key={item.path}>
            {item.path}: {item.error}
          </p>
        ))}
      </div>

      {notSeenUnchecked.length > 0 ? (
        <section className="space-y-2">
          <SectionHeader
            title="Not seen in Google"
            hint="Pages in your sitemap that got no impressions in the last 3 months. Check a few to see Google's reason."
            action={
              <div className="flex flex-col items-end gap-1">
                <Button
                  size="sm"
                  pending={check.isPending}
                  disabled={selected.length === 0 || outOfChecks}
                  onClick={() => check.mutate(selected)}
                >
                  Check with Google ({selected.length})
                </Button>
                <span className="text-xs text-muted-foreground">
                  Up to {MAX_CHECK_PAGES} at a time ·{" "}
                  {report.inspectionsRemaining.toLocaleString("en-US")} checks
                  left today
                </span>
              </div>
            }
          />
          <div className="overflow-hidden rounded-xl border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="w-10" />
                  <TableHead>Page</TableHead>
                  <TableHead className="text-right">Actions</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {notSeenUnchecked.slice(0, shown).map((page) => {
                  const isSelected = selected.includes(page.url);
                  return (
                    <TableRow key={page.url}>
                      <TableCell>
                        <Checkbox
                          aria-label={`Select ${page.url}`}
                          checked={isSelected}
                          disabled={
                            !isSelected && selected.length >= MAX_CHECK_PAGES
                          }
                          onCheckedChange={(on) => toggle(page.url, on)}
                        />
                      </TableCell>
                      <TableCell className="max-w-xl truncate" title={page.url}>
                        {page.url}
                      </TableCell>
                      <TableCell>
                        <IndexingPageActions
                          projectId={projectId}
                          page={page}
                          indexNowReady={indexNowReady}
                        />
                      </TableCell>
                    </TableRow>
                  );
                })}
              </TableBody>
            </Table>
          </div>
          {notSeenUnchecked.length > shown ? (
            <Button
              size="sm"
              variant="ghost"
              onClick={() => setShown((count) => count + PAGE_STEP)}
            >
              Show more ({notSeenUnchecked.length - shown} left)
            </Button>
          ) : null}
        </section>
      ) : null}

      {groups.map((group) => (
        <section key={group.state} className="space-y-2">
          <SectionHeader
            title={`${group.state} (${group.pages.length})`}
            hint={group.advice}
          />
          <div className="overflow-hidden rounded-xl border">
            <Table>
              <TableBody>
                {group.pages.map((page) => (
                  <TableRow key={page.url}>
                    <TableCell className="max-w-xl truncate" title={page.url}>
                      {page.url}
                      {page.inspection?.lastCrawlTime ? (
                        <Badge variant="outline" size="sm" className="ml-2">
                          Crawled{" "}
                          {new Date(
                            page.inspection.lastCrawlTime,
                          ).toLocaleDateString("en-US")}
                        </Badge>
                      ) : null}
                    </TableCell>
                    <TableCell>
                      <IndexingPageActions
                        projectId={projectId}
                        page={page}
                        indexNowReady={indexNowReady}
                      />
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        </section>
      ))}

      <SearchConsoleOnlyCard siteUrl={report.siteUrl} projectId={projectId} />
    </div>
  );
}
