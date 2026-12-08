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
import { Input } from "@/client/components/ui/input";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import { FixHistory, PageEditor } from "./SiteFixParts";
import {
  issueText,
  PLATFORM_NAMES,
  siteFixApi,
  siteFixKeys,
  type Platform,
  type SiteFixStatus,
} from "./siteFixApi";

/** Fix page titles and descriptions on the customer's own website. Nothing
 *  here spends credits; every call reaches their platform account. */
export function SiteFixPage({ projectId }: { projectId: string }) {
  const status = useQuery({
    queryKey: siteFixKeys.status(projectId),
    queryFn: () => siteFixApi.status(projectId),
    retry: false,
  });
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
        <Connected projectId={projectId} status={data} />
      ) : null}
    </div>
  );
}

function ConnectCard({
  projectId,
  status,
}: {
  projectId: string;
  status: SiteFixStatus;
}) {
  const client = useQueryClient();
  const [platform, setPlatform] = useState<Platform | null>(
    status.platforms[0] ?? null,
  );
  const [token, setToken] = useState("");
  const [siteId, setSiteId] = useState("");
  const sites = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: () => siteFixApi.sites(projectId, platform!, token),
    onSuccess: (res) => setSiteId(res.sites[0]?.id ?? ""),
  });
  const connect = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: () =>
      siteFixApi.connect(projectId, { platform: platform!, token, siteId }),
    onSuccess: () => {
      toast.success("Website connected");
      void client.invalidateQueries({
        queryKey: siteFixKeys.status(projectId),
      });
    },
  });
  const error = sites.error ?? connect.error;
  if (status.platforms.length === 0) {
    return (
      <p role="status" className="text-sm text-muted-foreground">
        Fixing pages is not set up on this server yet.
      </p>
    );
  }
  return (
    <Card>
      <CardHeader>
        <CardTitle>Connect your website</CardTitle>
        <CardDescription>
          {platform === "webflow"
            ? "In Webflow: Site settings > Apps & integrations > API access > Generate API token. Give it read and write access to Pages and Sites."
            : "Choose the platform your website runs on."}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="flex flex-wrap gap-2">
          {status.platforms.map((p) => (
            <Button
              key={p}
              variant={p === platform ? "default" : "outline"}
              size="sm"
              onClick={() => {
                setPlatform(p);
                sites.reset();
              }}
            >
              {PLATFORM_NAMES[p]}
            </Button>
          ))}
        </div>
        <div className="space-y-1.5">
          <label htmlFor="site-fix-token" className="text-sm font-medium">
            API token
          </label>
          <Input
            id="site-fix-token"
            type="password"
            autoComplete="off"
            value={token}
            onChange={(event) => {
              setToken(event.target.value);
              sites.reset();
            }}
          />
        </div>
        {sites.data ? (
          sites.data.sites.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              This token cannot reach any website.
            </p>
          ) : (
            <fieldset className="space-y-2">
              <legend className="text-sm font-medium">Website</legend>
              {sites.data.sites.map((site) => (
                <label
                  key={site.id}
                  className="flex items-center gap-2 text-sm"
                >
                  <input
                    type="radio"
                    name="site-fix-site"
                    checked={siteId === site.id}
                    onChange={() => setSiteId(site.id)}
                  />
                  {site.name}
                  <span className="text-muted-foreground">{site.url}</span>
                </label>
              ))}
            </fieldset>
          )
        ) : null}
        {error ? (
          <p role="alert" className="text-sm text-destructive">
            {getStandardErrorMessage(error)}
          </p>
        ) : null}
        {sites.data ? (
          <Button
            disabled={!siteId || connect.isPending}
            onClick={() => connect.mutate()}
          >
            Connect
          </Button>
        ) : (
          <Button
            disabled={!platform || !token.trim() || sites.isPending}
            onClick={() => sites.mutate()}
          >
            {sites.isPending ? "Checking…" : "Check token"}
          </Button>
        )}
      </CardContent>
    </Card>
  );
}

function Connected({
  projectId,
  status,
}: {
  projectId: string;
  status: SiteFixStatus;
}) {
  const client = useQueryClient();
  const connection = status.connection!;
  const name = PLATFORM_NAMES[connection.platform];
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
          <CardDescription>{connection.siteUrl}</CardDescription>
        </CardHeader>
        <CardContent className="flex flex-wrap items-center gap-3">
          {connection.canPublish ? (
            <>
              <Button
                disabled={publish.isPending}
                onClick={() => {
                  if (
                    window.confirm(
                      `This publishes everything waiting in ${name}, including design changes made there. Publish now?`,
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
          ) : null}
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
                  <span className="font-medium">{page.path}</span>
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
                  />
                ) : null}
              </li>
            ))}
          </ul>
        </CardContent>
      </Card>
      <FixHistory projectId={projectId} />
    </>
  );
}
