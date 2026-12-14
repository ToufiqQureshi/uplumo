import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { toast } from "sonner";
import { PageHeader } from "@/client/components/PageHeader";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/client/components/ui/card";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import { projectsQueryOptions } from "@/client/features/projects/projectQueries";
import { siteFixTarget } from "./writeTarget";
import { ConnectCard } from "./ConnectCard";
import { FixHistory, PageEditor } from "./SiteFixParts";
import {
  installErrorText,
  issueText,
  PLATFORM_NAMES,
  siteFixApi,
  siteFixKeys,
  type SiteFixStatus,
} from "./siteFixApi";

/** Fix page titles and descriptions on the customer's own website. Nothing
 *  here spends credits; every call reaches their platform account. */
export function SiteFixPage({
  projectId,
  installResult,
}: {
  projectId: string;
  installResult: { connected?: string; error?: string };
}) {
  const status = useQuery({
    queryKey: siteFixKeys.status(projectId),
    queryFn: () => siteFixApi.status(projectId),
    retry: false,
  });
  const projects = useQuery(projectsQueryOptions());
  const domain = projects.data?.find(
    (project) => project.id === projectId,
  )?.domain;
  const data = status.data;
  return (
    <div className="mx-auto w-full max-w-5xl space-y-6 p-4 md:p-6">
      <PageHeader
        title="Fix it"
        description="Fix your pages' Google titles and descriptions on your website, straight from Uplumo. No plugin, no credits. Every change can be undone."
      />
      {status.isError ? (
        <p role="alert" className="text-sm text-destructive">
          {getStandardErrorMessage(status.error)}
        </p>
      ) : null}
      {installResult.error ? (
        <p role="alert" className="text-sm text-destructive">
          {installErrorText(installResult.error)}
        </p>
      ) : null}
      {data?.connection &&
      installResult.connected === data.connection.platform ? (
        <p role="status" className="text-sm text-muted-foreground">
          {PLATFORM_NAMES[data.connection.platform]} is connected. Your pages
          are loading below.
        </p>
      ) : null}
      {data && !data.allowed ? (
        <p role="status" className="text-sm text-muted-foreground">
          Fixing pages needs a paid plan.{" "}
          <Link to="/billing/plan" className="underline underline-offset-4">
            See plans
          </Link>
        </p>
      ) : null}
      {data?.allowed && !data.connection ? (
        <ConnectCard projectId={projectId} status={data} />
      ) : null}
      {data?.allowed && data.connection ? (
        <Connected
          key={JSON.stringify([
            projectId,
            data.connection.platform,
            data.connection.siteId,
            data.connection.connectedAt,
          ])}
          projectId={projectId}
          projectDomain={domain}
          status={data}
        />
      ) : null}
    </div>
  );
}

function Connected({
  projectId,
  projectDomain,
  status,
}: {
  projectId: string;
  projectDomain: string | null | undefined;
  status: SiteFixStatus;
}) {
  const client = useQueryClient();
  const connection = status.connection!;
  const name = PLATFORM_NAMES[connection.platform];
  const target = siteFixTarget(
    projectDomain,
    connection.siteUrl,
    connection.siteName,
    connection.siteId,
  );
  const confirmWrite = (action: string) =>
    window.confirm(
      `${action} on ${target.label} (${name})?${
        target.matches
          ? ""
          : "\nThis is not confirmed to be the same address as the project. Continue only if this is your intended site."
      }`,
    );
  const pages = useQuery({
    queryKey: siteFixKeys.pages(projectId),
    queryFn: () => siteFixApi.pages(projectId),
    retry: false,
    staleTime: 5 * 60_000,
  });
  const disconnect = useMutation({
    retry: false,
    mutationFn: () => siteFixApi.disconnect(projectId),
    onSuccess: () =>
      void client.invalidateQueries({ queryKey: ["site-fix", projectId] }),
  });
  const publish = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: () => siteFixApi.publish(projectId),
    onSuccess: () => toast.success(`${name} is publishing your site`),
  });
  const [open, setOpen] = useState<string | null>(null);
  const list = pages.data?.pages ?? [];
  const withIssues = list.filter((p) => p.issues.length > 0).length;

  return (
    <>
      <Card>
        <CardHeader>
          <CardTitle>
            {connection.siteName}{" "}
            <span className="text-sm font-normal text-muted-foreground">
              on {name}
            </span>
          </CardTitle>
          <CardDescription>
            Project website: {projectDomain || "not available"}
            <br />
            Connected website: {target.label}
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-wrap items-center gap-3">
          {!target.matches ? (
            <p role="status" className="w-full rounded-md border p-3 text-sm">
              The project address and the connected website could not be
              matched. Changes go to the connected website, not necessarily the
              project above.
            </p>
          ) : null}
          {connection.canPublish ? (
            <>
              <Button
                disabled={publish.isPending}
                onClick={() => {
                  if (
                    confirmWrite(
                      "Publish all pending changes, including design changes",
                    )
                  )
                    publish.mutate();
                }}
              >
                Publish site
              </Button>
              <span className="text-xs text-muted-foreground">
                Saved fixes go live on {name} only after you publish.
              </span>
            </>
          ) : (
            <span className="text-xs text-muted-foreground">
              A confirmed save goes live on {target.label} immediately.
            </span>
          )}
          <Button
            variant="ghost"
            className="ml-auto text-destructive"
            disabled={disconnect.isPending}
            onClick={() => disconnect.mutate()}
          >
            Disconnect
          </Button>
          {publish.isError ? (
            <p role="alert" className="w-full text-sm text-destructive">
              {getStandardErrorMessage(publish.error)}
            </p>
          ) : null}
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>Pages</CardTitle>
          <CardDescription>
            {pages.isPending
              ? `Reading your pages from ${name}…`
              : `${withIssues} of ${list.length} pages have a title or description to fix.`}
          </CardDescription>
        </CardHeader>
        <CardContent>
          {pages.isError ? (
            <p role="alert" className="text-sm text-destructive">
              {getStandardErrorMessage(pages.error)}
            </p>
          ) : null}
          <ul className="divide-y">
            {list.map((page) => (
              <li key={page.id} className="py-3">
                <button
                  type="button"
                  className="flex w-full flex-wrap items-center gap-2 text-left"
                  onClick={() => setOpen(open === page.id ? null : page.id)}
                >
                  <span className="font-medium">{page.path || page.name}</span>
                  {page.issues.map((issue) => (
                    <Badge key={issue} variant="outline">
                      {issueText(issue)}
                    </Badge>
                  ))}
                  <span className="w-full truncate text-sm text-muted-foreground">
                    {page.title || "No title"}
                  </span>
                </button>
                {open === page.id ? (
                  <PageEditor
                    projectId={projectId}
                    page={page}
                    ranges={status.ranges}
                    platformName={name}
                    confirmSave={() =>
                      confirmWrite(
                        connection.canPublish
                          ? "Save this draft change"
                          : "Save and make this change live",
                      )
                    }
                  />
                ) : null}
              </li>
            ))}
          </ul>
        </CardContent>
      </Card>
      <FixHistory
        projectId={projectId}
        confirmUndo={() => confirmWrite("Undo this change")}
      />
    </>
  );
}
