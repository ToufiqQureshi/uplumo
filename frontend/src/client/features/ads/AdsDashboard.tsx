import {
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { useState } from "react";
import { Plus } from "lucide-react";
import { z } from "zod";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import { AddonPanel } from "./AddonPanel";
import {
  AdsError,
  adsRequest,
  dashboard,
  mainOrigin,
  onAdsHost,
  type Addon,
  type Campaign,
} from "./adsApi";
import { AdsFailure } from "./AdsFailure";
import { CampaignPanel, StatusChip } from "./CampaignPanel";
import { CampaignWizard } from "./CampaignWizard";
import { ConnectFlow } from "./ConnectFlow";

const card = "rounded-xl border bg-card p-5 shadow-sm";

function TopBar({
  projectName,
  addon,
  returnTo,
}: {
  projectName?: string;
  addon?: Addon;
  returnTo: string;
}) {
  const tier = addon?.unlimited
    ? "Included"
    : (addon?.name ?? "Add-on").replace(/ \(.*\)$/, "");
  return (
    <header className="border-b bg-card">
      <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-x-4 gap-y-2 px-4 py-3 md:px-5">
        <div className="flex min-w-0 items-center gap-3">
          <img src="/logo.svg" alt="" className="size-7" />
          <span className="font-semibold">Uplumo Ads</span>
          {projectName ? (
            <span className="truncate text-sm text-muted-foreground">
              · {projectName}
            </span>
          ) : null}
          {addon ? (
            <Badge variant={addon.active ? "soft" : "outline"}>
              {addon.active ? tier : "No add-on"}
            </Badge>
          ) : null}
        </div>
        <a
          className="text-sm text-muted-foreground hover:text-foreground"
          href={returnTo}
        >
          ← Back to Uplumo
        </a>
      </div>
    </header>
  );
}

function Notices({
  pending,
  error,
  configured,
  signIn,
  retry,
}: {
  pending: boolean;
  error: Error | null;
  configured?: boolean;
  signIn: string;
  retry: () => void;
}) {
  const unauthenticated = error instanceof AdsError && error.status === 401;
  return (
    <>
      {pending ? (
        <div role="status" className="space-y-3" aria-label="Loading">
          <div className="h-24 animate-pulse rounded-xl bg-muted" />
          <div className="h-48 animate-pulse rounded-xl bg-muted" />
        </div>
      ) : null}
      {unauthenticated ? (
        <section className={card}>
          <p>Sign in to open this project's Ads dashboard.</p>
          <a className="mt-2 inline-block underline" href={signIn}>
            Sign in to Uplumo
          </a>
        </section>
      ) : error ? (
        <div className="space-y-2">
          <AdsFailure error={error} />
          <Button type="button" variant="outline" onClick={retry}>
            Try again
          </Button>
        </div>
      ) : null}
      {configured === false ? (
        <section className={card}>
          Google Ads isn’t available in this deployment.
        </section>
      ) : null}
      {new URLSearchParams(window.location.search).has("error") ? (
        <p role="alert" className="text-sm">
          Google didn’t complete the sign-in. Press Sign in with Google to try
          again.
        </p>
      ) : null}
    </>
  );
}

function CampaignList({
  campaigns,
  selectedId,
  onSelect,
  canCreate,
  more,
}: {
  campaigns: Campaign[];
  selectedId?: string;
  onSelect: (id: string) => void;
  canCreate: boolean;
  more?: { loading: boolean; load: () => void };
}) {
  return (
    <section className={card}>
      <h2 className="text-lg font-semibold">Campaigns</h2>
      {campaigns.length === 0 ? (
        <p className="mt-3 text-sm text-muted-foreground">
          {canCreate
            ? "No campaigns yet. Press New campaign to start."
            : "No campaigns yet."}
        </p>
      ) : null}
      <ul className="mt-3 space-y-2">
        {campaigns.map((item) => (
          <li key={item.id}>
            <button
              type="button"
              className="w-full space-y-1 rounded-lg border px-3 py-2 text-left text-sm aria-pressed:border-primary aria-pressed:bg-primary/5"
              aria-pressed={item.id === selectedId}
              onClick={() => onSelect(item.id)}
            >
              <span className="block font-medium">{item.draft.name}</span>
              <StatusChip state={item.state} />
            </button>
          </li>
        ))}
      </ul>
      {more ? (
        <Button
          className="mt-3"
          type="button"
          variant="outline"
          disabled={more.loading}
          onClick={more.load}
        >
          Load older campaigns
        </Button>
      ) : null}
    </section>
  );
}

export function AdsDashboard({ projectId }: { projectId: string }) {
  const key = ["ads", projectId];
  const qc = useQueryClient();
  // The one request that runs on load: it reads Uplumo's own records and asks
  // Google nothing.
  const data = useInfiniteQuery({
    queryKey: key,
    initialPageParam: "",
    queryFn: ({ pageParam }) =>
      adsRequest(
        projectId,
        pageParam ? "?after=" + encodeURIComponent(pageParam) : "",
        dashboard,
      ),
    getNextPageParam: (page) => page.next,
    retry: false,
    refetchOnWindowFocus: false,
  });
  const view = data.data?.pages[0];
  const [creating, setCreating] = useState(false);
  const [selected, setSelected] = useState<string>();
  const account = view?.account;
  const addon = view?.addon;
  const campaigns = data.data?.pages.flatMap((page) => page.campaigns) ?? [];
  const campaign =
    campaigns.find((item) => item.id === selected) ?? campaigns[0];
  const refresh = () => qc.invalidateQueries({ queryKey: key });
  const oauth = useMutation({
    mutationFn: () =>
      adsRequest(projectId, "/oauth", z.object({ url: z.url() }), {}),
    retry: false,
    onSuccess: ({ url }) => window.location.assign(url),
  });
  const origin = onAdsHost() ? mainOrigin : "";
  const path = "/ads/" + encodeURIComponent(projectId);
  const signIn = origin + "/sign-in?redirect=" + encodeURIComponent(path);
  const manage = view?.canManage ?? false;
  const reconnect = () => oauth.mutate();
  const canCreate = Boolean(account && manage && addon?.active);

  return (
    <main className="min-h-dvh bg-background text-foreground">
      <TopBar
        projectName={view?.projectName}
        addon={addon}
        returnTo={origin + "/p/" + encodeURIComponent(projectId)}
      />
      <div className="mx-auto max-w-6xl space-y-6 px-4 py-6 md:px-5 md:py-8">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <h1 className="text-2xl font-semibold tracking-tight md:text-3xl">
              Google Ads
            </h1>
            <p className="mt-2 text-sm text-muted-foreground">
              Run Search campaigns and track the sales they bring in.
            </p>
          </div>
          {canCreate ? (
            <Button onClick={() => setCreating(!creating)} type="button">
              <Plus aria-hidden className="size-4" /> New campaign
            </Button>
          ) : null}
        </div>

        <Notices
          pending={data.isPending}
          error={data.error}
          configured={view?.configured}
          signIn={signIn}
          retry={() => void data.refetch()}
        />
        <AdsFailure error={oauth.error} />

        {view?.configured && addon ? (
          <AddonPanel addon={addon} accountCurrency={account?.currencyCode} />
        ) : null}

        {view?.configured && addon?.active && !account ? (
          manage ? (
            <ConnectFlow
              projectId={projectId}
              grant={view.grants[0]}
              onSignIn={reconnect}
              signingIn={oauth.isPending}
              signInError={null}
              onConnected={() => void refresh()}
            />
          ) : (
            <section className={card}>
              Ask a workspace owner or admin to connect Google Ads.
            </section>
          )
        ) : null}

        {account ? (
          <div className="flex flex-wrap items-center gap-x-2 gap-y-1 rounded-lg border bg-card px-4 py-3 text-sm">
            <span className="font-medium">
              {account.descriptiveName || "Google Ads account"}
            </span>
            <span className="text-muted-foreground">
              {account.id} · {account.currencyCode} · {account.timeZone}
            </span>
            {account.testAccount ? (
              <Badge variant="info">Test account</Badge>
            ) : null}
            {view?.canConnect && addon?.active ? (
              <button
                type="button"
                className="ml-auto text-xs underline underline-offset-4"
                onClick={reconnect}
                disabled={oauth.isPending}
              >
                Sign in to Google again
              </button>
            ) : null}
          </div>
        ) : null}

        {account && canCreate && creating ? (
          <section className={card}>
            <CampaignWizard
              projectId={projectId}
              account={account}
              addon={addon}
              onReconnect={reconnect}
              onCancel={() => setCreating(false)}
              onSaved={() => {
                setCreating(false);
                void refresh();
              }}
            />
          </section>
        ) : null}

        {account ? (
          <div className="grid gap-5 lg:grid-cols-[minmax(210px,1fr)_3fr]">
            <CampaignList
              campaigns={campaigns}
              selectedId={campaign?.id}
              onSelect={setSelected}
              canCreate={canCreate}
              more={
                data.hasNextPage
                  ? {
                      loading: data.isFetchingNextPage,
                      load: () => void data.fetchNextPage(),
                    }
                  : undefined
              }
            />
            {campaign ? (
              <CampaignPanel
                key={campaign.id}
                projectId={projectId}
                campaign={campaign}
                account={account}
                addon={addon}
                manage={manage}
                refresh={refresh}
                onReconnect={reconnect}
              />
            ) : null}
          </div>
        ) : null}
      </div>
    </main>
  );
}
