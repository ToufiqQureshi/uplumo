import { useMutation } from "@tanstack/react-query";
import { ExternalLink } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/client/components/ui/button";
import { EditPageButton } from "@/client/features/content-editor/EditPageButton";
import { submitIndexNowUrls } from "@/client/features/indexnow/indexNowApi";
import type { IndexingPage } from "@/client/features/search-performance/searchPerformanceApi";
import { getStandardErrorMessage } from "@/client/lib/error-messages";

/** Per-page actions: Google's own page for the result, the content editor,
 *  and (for pages Google does not list) an IndexNow ping. The IndexNow button
 *  only exists once IndexNow is set up for the project. */
export function IndexingPageActions({
  projectId,
  page,
  indexNowReady,
}: {
  projectId: string;
  page: IndexingPage;
  indexNowReady: boolean;
}) {
  const link = page.inspection?.inspectionResultLink;
  const listed = page.inspection
    ? page.inspection.verdict === "PASS"
    : page.seenInGoogle;
  const ping = useMutation({
    meta: { errorToast: false },
    mutationFn: () => submitIndexNowUrls(projectId, [page.url]),
    onSuccess: (result) => {
      const failed = result.hosts.find((host) => host.status === "failed");
      if (failed) toast.error(failed.message || "IndexNow could not take it.");
      else if (result.skippedCount > 0)
        toast.error("That address is not on this project's website.");
      else toast.success("Sent to IndexNow.");
    },
    onError: (error) =>
      toast.error(getStandardErrorMessage(error, "IndexNow failed")),
  });
  return (
    <div className="flex flex-wrap items-center justify-end gap-1">
      {link ? (
        <Button
          size="sm"
          variant="ghost"
          nativeButton={false}
          render={<a href={link} target="_blank" rel="noopener noreferrer" />}
        >
          Open in Google
          <ExternalLink data-icon="inline-end" />
        </Button>
      ) : null}
      <EditPageButton
        projectId={projectId}
        url={page.url}
        variant="ghost"
        label="Edit"
      />
      {indexNowReady && !listed ? (
        <Button
          size="sm"
          variant="ghost"
          disabled={ping.isPending}
          onClick={() => ping.mutate()}
        >
          IndexNow
        </Button>
      ) : null}
    </div>
  );
}
