import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { CircleDollarSign } from "lucide-react";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import { adsAction, type Account, type Addon, type Campaign } from "./adsApi";
import { AdPreview } from "./AdPreview";
import { AdsFailure, billingUrl } from "./AdsFailure";
import { CampaignPerformance } from "./CampaignPerformance";
import { CampaignWizard } from "./CampaignWizard";
import { ReviewSummary } from "./ReviewSummary";

const card = "rounded-xl border bg-card p-5 shadow-sm";

const stateChips: Record<
  Campaign["state"],
  {
    label: string;
    variant: "secondary" | "info" | "warning" | "success" | "destructive";
  }
> = {
  draft: { label: "Draft", variant: "secondary" },
  submitting: { label: "Sending to Google", variant: "info" },
  rejected: { label: "Needs changes", variant: "destructive" },
  paused: { label: "In review / paused", variant: "warning" },
  updating: { label: "Updating", variant: "info" },
  enabled: { label: "Live", variant: "success" },
  uncertain: { label: "Verify with Google", variant: "warning" },
};

export function StatusChip({ state }: { state: Campaign["state"] }) {
  const chip = stateChips[state];
  return <Badge variant={chip.variant}>{chip.label}</Badge>;
}

export function CampaignPanel({
  projectId,
  campaign,
  account,
  addon,
  manage,
  refresh,
  onReconnect,
}: {
  projectId: string;
  campaign: Campaign;
  account: Account;
  addon?: Addon;
  manage: boolean;
  refresh: () => Promise<void>;
  onReconnect: () => void;
}) {
  const [editing, setEditing] = useState(false);
  const action = useMutation({
    mutationFn: ({ path, body }: { path: string; body?: object }) =>
      adsAction(projectId, path, body),
    retry: false,
    onSettled: refresh,
  });
  const editable = ["draft", "rejected"].includes(campaign.state);
  const draft = campaign.draft;

  if (manage && editing && editable) {
    return (
      <section className={card}>
        <CampaignWizard
          key={campaign.id}
          projectId={projectId}
          account={account}
          addon={addon}
          campaign={campaign}
          onReconnect={onReconnect}
          onCancel={() => setEditing(false)}
          onSaved={() => {
            setEditing(false);
            void refresh();
          }}
        />
      </section>
    );
  }

  return (
    <section className={card}>
      <div className="flex flex-wrap items-start justify-between gap-2">
        <h2 className="text-xl font-semibold">{draft.name}</h2>
        <StatusChip state={campaign.state} />
      </div>
      <div className="my-4">
        <ReviewSummary campaign={draft} account={account} addon={addon} />
      </div>
      <details className="mb-4 rounded-lg border p-3">
        <summary className="cursor-pointer text-sm font-medium">
          Ad preview and keywords
        </summary>
        <div className="mt-3 space-y-3 text-sm">
          <AdPreview
            headlines={draft.headlines}
            descriptions={draft.descriptions}
            landingPage={draft.landingPage}
          />
          <p>Keywords: {draft.keywords.join(", ")}</p>
        </div>
      </details>
      <div className="flex flex-wrap items-start gap-2">
        {manage && editable ? (
          <Button
            variant="outline"
            type="button"
            onClick={() => setEditing(true)}
          >
            Edit draft
          </Button>
        ) : null}
        {manage ? (
          <CampaignActions
            key={campaign.id}
            campaign={campaign}
            account={account}
            addonActive={addon?.active ?? false}
            busy={action.isPending}
            act={(name) =>
              action.mutate({
                path: "/campaigns/" + campaign.id + "/" + name,
                body:
                  name === "launch"
                    ? {
                        customer: account.id,
                        currency: account.currencyCode,
                        budgetMicros: draft.budgetMicros,
                      }
                    : undefined,
              })
            }
          />
        ) : null}
        {campaign.providerId ? (
          <a
            className="self-center text-sm underline underline-offset-4"
            href={
              "https://ads.google.com/aw/campaigns?ocid=" +
              encodeURIComponent(account.id)
            }
            target="_blank"
            rel="noreferrer"
          >
            Open Google Ads
          </a>
        ) : null}
      </div>
      <div className="mt-3">
        <AdsFailure error={action.error} onReconnect={onReconnect} />
      </div>
      {campaign.providerId ? (
        <CampaignPerformance
          key={campaign.id}
          projectId={projectId}
          campaign={campaign}
          account={account}
          manage={manage}
        />
      ) : null}
    </section>
  );
}

function CampaignActions({
  campaign,
  account,
  addonActive,
  busy,
  act,
}: {
  campaign: Campaign;
  account: Account;
  addonActive: boolean;
  busy: boolean;
  act: (action: string) => void;
}) {
  const [approve, setApprove] = useState(false);
  // Pausing is always possible. Sending and launching need the add-on.
  if (campaign.state === "enabled")
    return (
      <Button
        type="button"
        variant="outline"
        disabled={busy}
        onClick={() => act("pause")}
      >
        Pause campaign
      </Button>
    );
  if (["uncertain", "updating", "submitting"].includes(campaign.state)) {
    return (
      <Button
        type="button"
        variant="outline"
        disabled={busy}
        onClick={() => act("reconcile")}
      >
        Verify with Google
      </Button>
    );
  }
  if (!addonActive) {
    return (
      <p className="text-sm text-muted-foreground">
        Sending and launching need the Uplumo Ads add-on.{" "}
        <a className="underline underline-offset-4" href={billingUrl()}>
          See tiers
        </a>
      </p>
    );
  }
  if (campaign.state === "draft" || campaign.state === "rejected") {
    return (
      <Button type="button" disabled={busy} onClick={() => act("submit")}>
        Send to Google (stays paused)
      </Button>
    );
  }
  if (campaign.state !== "paused") return null;
  const budget = new Intl.NumberFormat(undefined, {
    style: "currency",
    currency: account.currencyCode,
  }).format(campaign.draft.budgetMicros / 1_000_000);
  return (
    <div className="space-y-2">
      <label className="flex items-start gap-2 text-sm">
        <input
          type="checkbox"
          className="mt-1"
          checked={approve}
          onChange={(event) => setApprove(event.target.checked)}
        />
        <span>
          I approve up to {budget} in Google ad spend for this campaign, billed
          by Google to account {account.id}.
        </span>
      </label>
      <Button
        type="button"
        disabled={!approve || busy}
        onClick={() => {
          setApprove(false);
          act("launch");
        }}
      >
        <CircleDollarSign aria-hidden className="size-4" /> Launch campaign
      </Button>
    </div>
  );
}
