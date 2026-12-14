import { Badge } from "@/client/components/ui/badge";
import { type Currency } from "@/client/features/billing/plan/planApi";
import { mainOrigin, money, onAdsHost, type Addon } from "./adsApi";
import { AdsTierCards, daysLeft, tierRules } from "./AdsTiers";
import { billingUrl } from "./AdsFailure";

const card = "rounded-xl border bg-card p-5 shadow-sm";

function Meter({
  label,
  value,
  max,
  detail,
}: {
  label: string;
  value: number;
  max: number;
  detail: string;
}) {
  const share = max > 0 ? Math.min(100, (value / max) * 100) : 0;
  return (
    <div className="space-y-1">
      <div className="flex items-baseline justify-between gap-2 text-sm">
        <span className="text-muted-foreground">{label}</span>
        <span className="font-medium">{detail}</span>
      </div>
      <div
        role="progressbar"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={max}
        aria-valuenow={Math.min(value, max)}
        className="h-2 w-full overflow-hidden rounded-full bg-muted"
      >
        <div
          className={
            "h-full " + (share >= 90 ? "bg-destructive" : "bg-primary")
          }
          style={{ width: `${share}%` }}
        />
      </div>
    </div>
  );
}

/**
 * The Uplumo Ads add-on: with it, the tier, days left and the three limits;
 * without it, the tiers and where to buy one. Buying happens on Billing,
 * where the payment windows open.
 */
export function AddonPanel({
  addon,
  accountCurrency,
}: {
  addon: Addon;
  accountCurrency?: string;
}) {
  const currency: Currency = addon.currency;
  if (!addon.active) {
    return (
      <section className={card} aria-labelledby="ads-tiers">
        <h2 id="ads-tiers" className="text-lg font-semibold">
          Get Uplumo Ads
        </h2>
        <p className="mb-4 mt-1 text-sm text-muted-foreground">
          Connect your Google Ads account, then create, launch and pause Search
          campaigns here. You pay Google directly for the ads; Uplumo only
          charges for the add-on. Reports and pausing keep working without it.
        </p>
        {addon.canBuy ? (
          <AdsTierCards
            tiers={addon.tiers}
            currency={currency}
            action={(tier) => (
              <a
                className="inline-flex h-9 w-full items-center justify-center rounded-lg bg-primary px-3 text-sm font-medium text-primary-foreground hover:bg-primary/90"
                href={billingUrl()}
                aria-label={`Buy ${tier.name}`}
              >
                Buy on Billing
              </a>
            )}
          />
        ) : (
          <p className="text-sm">
            Uplumo Ads is an add-on for paid plans.{" "}
            <a
              className="underline underline-offset-4"
              href={(onAdsHost() ? mainOrigin : "") + "/billing/plan"}
            >
              See plans
            </a>
          </p>
        )}
        {addon.tiers[0] ? (
          <p className="mt-3 text-xs text-muted-foreground">
            {tierRules(addon.tiers[0].adsDays)}
          </p>
        ) : null}
      </section>
    );
  }
  const left = addon.activeUntil ? daysLeft(addon.activeUntil) : 0;
  return (
    <section className={card} aria-labelledby="ads-addon">
      <div className="flex flex-wrap items-center gap-2">
        <h2 id="ads-addon" className="text-lg font-semibold">
          Uplumo Ads
        </h2>
        <Badge variant="soft">
          {addon.unlimited
            ? "Included"
            : (addon.name ?? "").replace(/ \(.*\)$/, "")}
        </Badge>
        {!addon.unlimited && addon.activeUntil ? (
          <span className="text-sm text-muted-foreground">
            {left === 1 ? "1 day left" : `${left} days left`}
          </span>
        ) : null}
      </div>
      <div className="mt-4 grid gap-4 md:grid-cols-3">
        {!addon.unlimited && addon.spend && accountCurrency ? (
          <Meter
            label="Ad budget launched this period"
            value={addon.spend.usedMicros}
            max={addon.spend.limitMicros}
            detail={`${money(addon.spend.usedMicros, accountCurrency)} of ${money(addon.spend.limitMicros, accountCurrency)}`}
          />
        ) : null}
        {!addon.unlimited && addon.accountsLimit > 0 ? (
          <Meter
            label="Ad accounts"
            value={addon.accountsUsed}
            max={addon.accountsLimit}
            detail={`${addon.accountsUsed} of ${addon.accountsLimit}`}
          />
        ) : null}
        <Meter
          label="Google requests left today"
          value={addon.opsLimitPerDay - addon.opsLeftToday}
          max={addon.opsLimitPerDay}
          detail={`${addon.opsLeftToday} of ${addon.opsLimitPerDay} (resets 00:00 UTC)`}
        />
      </div>
      {!addon.unlimited ? (
        <p className="mt-3 text-xs text-muted-foreground">
          <a className="underline underline-offset-4" href={billingUrl()}>
            Renew or change tier
          </a>
          . The same tier adds {addon.tiers[0]?.adsDays ?? 30} days and budget;
          a different tier starts at payment at its full price.
        </p>
      ) : null}
    </section>
  );
}
