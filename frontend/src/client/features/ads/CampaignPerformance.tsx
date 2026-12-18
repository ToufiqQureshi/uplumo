import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Button } from "@/client/components/ui/button";
import {
  AdsError,
  adsAction,
  adsRequest,
  amountMicros,
  money,
  summary,
  type Account,
  type Campaign,
} from "./adsApi";
import { AdsFailure } from "./AdsFailure";

type Report = typeof summary._output;

/** The numbers worth showing for this report; a card with nothing behind it is left out. */
function metricsOf(
  report: Report,
  price: (micros: number) => string,
): { name: string; value: string }[] {
  const cards: { name: string; value: string }[] = [];
  if (report.impressions > 0 || report.spendMicros > 0) {
    cards.push({ name: "Google ad spend", value: price(report.spendMicros) });
    cards.push({
      name: "Impressions",
      value: report.impressions.toLocaleString("en-US"),
    });
  }
  if (report.clicks > 0) {
    cards.push({
      name: "Clicks",
      value: report.clicks.toLocaleString("en-US"),
    });
    cards.push({
      name: "Average cost per click",
      value: price(Math.round(report.spendMicros / report.clicks)),
    });
  }
  if (report.conversions > 0)
    cards.push({
      name: "Conversions for your goal",
      value: String(Math.round(report.conversions * 100) / 100),
    });
  if (report.sales > 0) {
    cards.push({ name: "Matched sales", value: String(report.sales) });
    cards.push({
      name: "Revenue after refunds",
      value: price(report.netRevenueMicros),
    });
  }
  if (report.qualified > 0)
    cards.push({
      name: "Qualified leads awaiting outcome",
      value: String(report.qualified),
    });
  if (report.lost > 0)
    cards.push({ name: "Closed lost", value: String(report.lost) });
  if (report.roas !== null)
    cards.push({ name: "ROAS", value: report.roas.toFixed(2) + "×" });
  if (report.profitMicros !== null)
    cards.push({ name: "Profit after ads", value: price(report.profitMicros) });
  return cards;
}

export function CampaignPerformance({
  projectId,
  campaign,
  account,
  manage,
}: {
  projectId: string;
  campaign: Campaign;
  account: Account;
  manage: boolean;
}) {
  const path = "/campaigns/" + campaign.id;
  const [stage, setStage] = useState("won");
  const key = ["ads-performance", projectId, campaign.id];
  const qc = useQueryClient();
  const cached = useQuery({
    queryKey: key,
    queryFn: async () => {
      try {
        return await adsRequest(projectId, path + "/summary", summary);
      } catch (error) {
        if (error instanceof AdsError && error.status === 404) return null;
        throw error;
      }
    },
    retry: false,
  });
  // The only request here that asks Google: it runs on the button, never on load.
  const performance = useMutation({
    mutationFn: () => adsRequest(projectId, path + "/sync", summary, {}),
    retry: false,
    onSuccess: (value) => qc.setQueryData(key, value),
  });
  const sale = useMutation({
    mutationFn: (form: FormData) => {
      const cost = form.get("cost");
      const selectedStage = form.get("stage");
      return adsAction(projectId, path + "/sales", {
        reference: form.get("reference"),
        stage: selectedStage,
        bookedOn: form.get("date"),
        revenueMicros:
          selectedStage === "won" ? amountMicros(form.get("revenue")) : 0,
        refundsMicros: amountMicros(form.get("refunds") || "0"),
        directCostMicros: cost ? amountMicros(cost) : null,
      });
    },
    retry: false,
    onSuccess: () => qc.invalidateQueries({ queryKey: key }),
  });
  const price = (amount: number) => money(amount, account.currencyCode);
  const report = cached.data;
  const cards = report ? metricsOf(report, price) : [];
  return (
    <section className="mt-6 space-y-3 border-t pt-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="font-semibold">Performance</h3>
        {manage ? (
          <Button
            type="button"
            variant="outline"
            disabled={performance.isPending}
            onClick={() => performance.mutate()}
          >
            {performance.isPending ? "Syncing…" : "Sync from Google Ads"}
          </Button>
        ) : null}
      </div>
      <AdsFailure error={cached.error ?? performance.error} />
      {report ? (
        <>
          {report.primaryStatus &&
          report.primaryStatus !== "UNKNOWN" &&
          report.primaryStatus !== "UNSPECIFIED" ? (
            <p className="text-sm text-muted-foreground">
              Status from Google:{" "}
              {report.primaryStatus.toLowerCase().replaceAll("_", " ")}
            </p>
          ) : null}
          {cards.length ? (
            <dl className="grid grid-cols-2 gap-3 rounded-lg border p-4 text-sm md:grid-cols-3">
              {cards.map((card) => (
                <div key={card.name}>
                  <dt className="text-muted-foreground">{card.name}</dt>
                  <dd className="text-base font-semibold">{card.value}</dd>
                </div>
              ))}
            </dl>
          ) : (
            <p className="text-sm text-muted-foreground">
              No impressions yet. Numbers appear here once Google starts showing
              the ad.
            </p>
          )}
          {report.pageLeads ? (
            <div className="rounded-lg border p-4 text-sm">
              <p className="text-muted-foreground">
                Leads on your landing page {report.pageLeads.path}, last{" "}
                {report.pageLeads.days} days
              </p>
              <p className="text-base font-semibold">
                {report.pageLeads.leads} from {report.pageLeads.visitors}{" "}
                visitors
              </p>
              <p className="text-xs text-muted-foreground">
                From Uplumo Analytics. Uplumo cannot tell which of these came
                from this ad, so this is every lead on that page, not only the
                ad's.
              </p>
            </div>
          ) : null}
          <p className="text-xs text-muted-foreground">
            Last synced {new Date(report.asOf).toLocaleString()}. Totals are for
            the whole campaign. Recent conversions can arrive later. Profit and
            ROAS appear once you record sales and their costs.
          </p>
        </>
      ) : null}
      {manage ? (
        <details className="rounded-lg border p-4">
          <summary className="cursor-pointer font-medium">
            Record a lead or matched sale
          </summary>
          <p className="mt-2 text-sm text-muted-foreground">
            Use the same reference to update the sale or record a refund.
            Amounts use {account.currencyCode}.
          </p>
          <form
            className="mt-3 space-y-3"
            onSubmit={(event) => {
              event.preventDefault();
              sale.mutate(new FormData(event.currentTarget));
            }}
          >
            <div className="grid gap-3 sm:grid-cols-2">
              <label className="block text-sm">
                Outcome
                <select
                  name="stage"
                  value={stage}
                  onChange={(event) => setStage(event.target.value)}
                  className="block w-full rounded-lg border bg-background px-3 py-2"
                >
                  <option value="qualified">Qualified lead</option>
                  <option value="won">Closed won</option>
                  <option value="lost">Closed lost</option>
                </select>
              </label>
              <SaleField
                name="reference"
                label="Lead or sale reference"
                required
              />
              <SaleField
                name="date"
                label="Outcome date"
                type="date"
                required
              />
              {stage === "won" ? (
                <>
                  <SaleField name="revenue" label="Sale revenue" required />
                  <SaleField name="refunds" label="Refunds" />
                  <SaleField name="cost" label="Direct cost of this sale" />
                </>
              ) : null}
            </div>
            <AdsFailure error={sale.error} />
            {sale.isSuccess ? <p role="status">Outcome saved.</p> : null}
            <Button type="submit" disabled={sale.isPending}>
              Save outcome
            </Button>
          </form>
        </details>
      ) : null}
    </section>
  );
}
function SaleField({
  name,
  label,
  type = "text",
  required,
}: {
  name: string;
  label: string;
  type?: string;
  required?: boolean;
}) {
  return (
    <label className="block text-sm">
      {label}
      <input
        className="block w-full rounded-lg border bg-background px-3 py-2"
        name={name}
        type={type}
        required={required}
        maxLength={150}
      />
    </label>
  );
}
