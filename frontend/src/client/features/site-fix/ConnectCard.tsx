import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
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
import {
  PLATFORM_NAMES,
  siteFixApi,
  siteFixKeys,
  type PlatformInfo,
  type SiteFixStatus,
} from "./siteFixApi";

const HOW_TO: Record<PlatformInfo["id"], string> = {
  webflow:
    "In Webflow: Site settings > Apps & integrations > API access > Generate API token. Give it read and write access to Pages and Sites.",
  wix: "Install Uplumo's app on your Wix site. Wix asks you to pick the site and to allow access to its SEO settings.",
  shopify:
    "Enter your store's address, then approve Uplumo's app in Shopify. It asks to read and edit products and pages, to change their SEO titles and descriptions.",
};

/** Connects the project's website: an app install where the platform has
 *  one, otherwise a token the customer creates. */
export function ConnectCard({
  projectId,
  status,
}: {
  projectId: string;
  status: SiteFixStatus;
}) {
  const [picked, setPicked] = useState<PlatformInfo | null>(
    status.platforms.find((p) => p.canConnect && !p.soon) ??
      status.platforms[0] ??
      null,
  );
  if (!picked) {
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
          {!picked.canConnect
            ? `Connecting ${PLATFORM_NAMES[picked.id]} sites is coming soon. Uplumo's app is waiting for ${PLATFORM_NAMES[picked.id]}'s review.`
            : picked.soon
              ? `${HOW_TO[picked.id]} Customers see ${PLATFORM_NAMES[picked.id]} as coming soon until its review passes; as staff you can install it to test.`
              : HOW_TO[picked.id]}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="flex flex-wrap gap-2">
          {status.platforms.map((p) => (
            <Button
              key={p.id}
              variant={p.id === picked.id ? "default" : "outline"}
              size="sm"
              onClick={() => setPicked(p)}
            >
              {PLATFORM_NAMES[p.id]}
              {p.soon ? " · soon" : ""}
            </Button>
          ))}
        </div>
        {!picked.canConnect ? null : picked.install ? (
          <InstallForm
            key={picked.id}
            projectId={projectId}
            platform={picked}
          />
        ) : (
          <TokenForm key={picked.id} projectId={projectId} platform={picked} />
        )}
      </CardContent>
    </Card>
  );
}

function InstallForm({
  projectId,
  platform,
}: {
  projectId: string;
  platform: PlatformInfo;
}) {
  const [shop, setShop] = useState("");
  const start = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: () => siteFixApi.startInstall(projectId, platform.id, shop),
    onSuccess: (res) => window.location.assign(res.url),
  });
  const name = PLATFORM_NAMES[platform.id];
  return (
    <>
      {platform.needsShop ? (
        <div className="space-y-1.5">
          <label htmlFor="site-fix-shop" className="text-sm font-medium">
            Store address
          </label>
          <Input
            id="site-fix-shop"
            placeholder="your-store.myshopify.com"
            autoComplete="off"
            value={shop}
            onChange={(event) => setShop(event.target.value)}
          />
        </div>
      ) : null}
      {start.error ? (
        <p role="alert" className="text-sm text-destructive">
          {getStandardErrorMessage(start.error)}
        </p>
      ) : null}
      <Button
        disabled={
          start.isPending ||
          start.isSuccess ||
          (platform.needsShop && !shop.trim())
        }
        onClick={() => start.mutate()}
      >
        {start.isPending || start.isSuccess
          ? `Opening ${name}…`
          : `Install on ${name}`}
      </Button>
    </>
  );
}

function TokenForm({
  projectId,
  platform,
}: {
  projectId: string;
  platform: PlatformInfo;
}) {
  const client = useQueryClient();
  const [token, setToken] = useState("");
  const [siteId, setSiteId] = useState("");
  const sites = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: () => siteFixApi.sites(projectId, platform.id, token),
    onSuccess: (res) => setSiteId(res.sites[0]?.id ?? ""),
  });
  const connect = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: () =>
      siteFixApi.connect(projectId, { platform: platform.id, token, siteId }),
    onSuccess: () => {
      toast.success("Website connected");
      void client.invalidateQueries({
        queryKey: siteFixKeys.status(projectId),
      });
    },
  });
  const error = sites.error ?? connect.error;
  return (
    <>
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
              <label key={site.id} className="flex items-center gap-2 text-sm">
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
          disabled={!token.trim() || sites.isPending}
          onClick={() => sites.mutate()}
        >
          {sites.isPending ? "Checking…" : "Check token"}
        </Button>
      )}
    </>
  );
}
