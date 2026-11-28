import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { QueryError } from "@/client/components/QueryState";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import { Input } from "@/client/components/ui/input";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/client/components/ui/table";
import { SearchPerformanceLoadingState } from "@/client/features/search-performance/SearchPerformanceLoadingState";
import { sitemapInputError } from "@/client/features/search-performance/searchIndexing";
import { submitSearchSitemap } from "@/client/features/search-performance/searchPerformanceApi";
import { sitemapsQueryOptions } from "@/client/features/search-performance/searchPerformanceQueries";
import {
  startGoogleLink,
  useGoogleLinkPending,
} from "@/client/features/integrations/startGoogleLink";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import { ApiError } from "@/client/lib/uplumoApi";

function formatDate(value: string): string {
  const date = new Date(value);
  return value && !Number.isNaN(date.getTime())
    ? date.toLocaleDateString("en-US", { dateStyle: "medium" })
    : "Not yet";
}

/** The sitemaps Google has for the property, with Submit and Resubmit.
 *  Uplumo can only send a sitemap; it never removes one. */
export function SearchSitemapsTab({ projectId }: { projectId: string }) {
  const queryClient = useQueryClient();
  const query = useQuery(sitemapsQueryOptions(projectId));
  const linking = useGoogleLinkPending();
  const [address, setAddress] = useState("");
  const [formError, setFormError] = useState<string | null>(null);

  const submit = useMutation({
    meta: { errorToast: false },
    mutationFn: (sitemapUrl: string) =>
      submitSearchSitemap(projectId, sitemapUrl),
    onSuccess: () => {
      toast.success("Sent to Google. It reads the file in its own time.");
      setAddress("");
      // The list and the Indexing tab's sitemap comparison are now stale.
      void queryClient.invalidateQueries({
        queryKey: ["searchSitemaps", projectId],
      });
      void queryClient.invalidateQueries({
        queryKey: ["searchIndexing", projectId],
      });
    },
  });

  if (query.isPending) return <SearchPerformanceLoadingState />;
  if (query.isError) {
    return (
      <QueryError
        error={query.error}
        fallback="Failed to load your sitemaps"
        onRetry={() => void query.refetch()}
        isRetrying={query.isFetching}
      />
    );
  }
  const report = query.data;
  const needsReconnect =
    submit.error instanceof ApiError &&
    submit.error.code === "gsc_write_scope_required";

  const onSubmit = (event: FormEvent) => {
    event.preventDefault();
    const problem = sitemapInputError(address, report.siteUrl);
    setFormError(problem);
    if (!problem) submit.mutate(address.trim());
  };

  return (
    <div className="space-y-4">
      <form onSubmit={onSubmit} className="space-y-2" noValidate>
        <div className="flex flex-col gap-2 sm:flex-row">
          <Input
            value={address}
            onChange={(event) => setAddress(event.target.value)}
            placeholder="https://example.com/sitemap.xml"
            aria-label="Sitemap address"
            aria-invalid={formError ? true : undefined}
            maxLength={2048}
            className="sm:max-w-xl"
          />
          <Button type="submit" pending={submit.isPending}>
            Submit sitemap
          </Button>
        </div>
        {formError ? (
          <p role="alert" className="text-sm text-destructive">
            {formError}
          </p>
        ) : null}
        {submit.isError && !needsReconnect ? (
          <p role="alert" className="text-sm text-destructive">
            {getStandardErrorMessage(submit.error)}
          </p>
        ) : null}
      </form>

      {needsReconnect ? (
        <div className="flex flex-wrap items-center gap-3 rounded-xl border px-4 py-3 text-sm">
          <span>Google needs your OK before Uplumo can submit sitemaps.</span>
          <Button
            size="sm"
            variant="outline"
            disabled={linking}
            onClick={() =>
              void startGoogleLink("gsc", window.location.href, true)
            }
          >
            Allow Uplumo to submit sitemaps
          </Button>
        </div>
      ) : null}

      {report.sitemaps.length === 0 ? (
        <p className="rounded-xl border px-4 py-6 text-sm text-muted-foreground">
          No sitemap is submitted to Google for this property yet.
        </p>
      ) : (
        <div className="overflow-x-auto rounded-xl border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Sitemap</TableHead>
                <TableHead>Last submitted</TableHead>
                <TableHead>Last read by Google</TableHead>
                <TableHead>Status</TableHead>
                <TableHead>Contents</TableHead>
                <TableHead />
              </TableRow>
            </TableHeader>
            <TableBody>
              {report.sitemaps.map((sitemap) => (
                <TableRow key={sitemap.path}>
                  <TableCell className="max-w-sm truncate" title={sitemap.path}>
                    {sitemap.path}
                    {sitemap.isIndex ? (
                      <Badge variant="outline" size="sm" className="ml-2">
                        Index
                      </Badge>
                    ) : null}
                  </TableCell>
                  <TableCell>{formatDate(sitemap.lastSubmitted)}</TableCell>
                  <TableCell>{formatDate(sitemap.lastDownloaded)}</TableCell>
                  <TableCell>
                    <div className="flex flex-wrap gap-1">
                      {sitemap.pending ? (
                        <Badge variant="outline" size="sm">
                          Pending
                        </Badge>
                      ) : null}
                      {sitemap.errors > 0 ? (
                        <Badge variant="destructive" size="sm">
                          {sitemap.errors} errors
                        </Badge>
                      ) : null}
                      {sitemap.warnings > 0 ? (
                        <Badge variant="warning" size="sm">
                          {sitemap.warnings} warnings
                        </Badge>
                      ) : null}
                      {!sitemap.pending &&
                      sitemap.errors === 0 &&
                      sitemap.warnings === 0 ? (
                        <span className="text-muted-foreground">OK</span>
                      ) : null}
                    </div>
                  </TableCell>
                  <TableCell>
                    {sitemap.contents.length === 0
                      ? "—"
                      : sitemap.contents
                          .map(
                            (item) =>
                              `${item.type}: ${item.submitted.toLocaleString("en-US")}`,
                          )
                          .join(", ")}
                  </TableCell>
                  <TableCell className="text-right">
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={submit.isPending}
                      onClick={() => submit.mutate(sitemap.path)}
                    >
                      Resubmit
                    </Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}
      {report.truncated ? (
        <p className="text-xs text-muted-foreground">
          Showing the first 200 sitemaps.
        </p>
      ) : null}
    </div>
  );
}
