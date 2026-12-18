import { money, type Account, type Addon } from "./adsApi";
import { scheduleDays } from "./wizardRules";

type Reviewed = {
  name: string;
  landingPage: string;
  budgetMicros: number;
  maxCpcMicros: number;
  start: string;
  end: string;
};

/**
 * The numbers the customer approves: what Google may spend, in which account
 * and currency, for how long, and how much of the tier's limit it uses. It is
 * shown before saving and again before launching.
 */
export function ReviewSummary({
  campaign,
  account,
  addon,
}: {
  campaign: Reviewed;
  account: Account;
  addon?: Addon;
}) {
  const days = scheduleDays(
    campaign.start.slice(0, 16).replace(" ", "T"),
    campaign.end.slice(0, 16).replace(" ", "T"),
  );
  const spend = addon?.spend;
  const share =
    spend && spend.limitMicros > 0
      ? Math.round(
          ((spend.usedMicros + campaign.budgetMicros) / spend.limitMicros) *
            100,
        )
      : null;
  const rows: [string, string][] = [
    [
      "Google Ads account",
      `${account.descriptiveName ?? "Account"} · ${account.id}`,
    ],
    ["Total budget", money(campaign.budgetMicros, account.currencyCode)],
    [
      "Most you pay for a click",
      money(campaign.maxCpcMicros, account.currencyCode),
    ],
    [
      `Schedule (${account.timeZone})`,
      `${campaign.start.slice(0, 16)} to ${campaign.end.slice(0, 16)}${days ? ` · ${Math.round(days)} days` : ""}`,
    ],
  ];
  if (share !== null && addon?.name)
    rows.push([
      `Your ${addon.name.replace(/ \(.*\)$/, "")} limit`,
      `Up to ${share}% used once this launches`,
    ]);
  return (
    <div className="space-y-2">
      <dl className="grid gap-3 rounded-lg bg-muted px-4 py-3 text-sm sm:grid-cols-2">
        {rows.map(([name, value]) => (
          <div key={name}>
            <dt className="text-muted-foreground">{name}</dt>
            <dd className="font-semibold">{value}</dd>
          </div>
        ))}
      </dl>
      <p className="text-xs text-muted-foreground">
        Google bills your Google Ads account directly for the clicks, in{" "}
        {account.currencyCode}. Uplumo never charges for ad spend.
      </p>
    </div>
  );
}
