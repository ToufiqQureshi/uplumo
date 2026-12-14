import { Button } from "@/client/components/ui/button";
import { AdsError, mainOrigin, onAdsHost } from "./adsApi";

export const billingUrl = () =>
  (onAdsHost() ? mainOrigin : "") + "/billing#ads-addon";

/**
 * Says why an Ads request failed, in the words that tell the customer what to
 * do: buy the add-on, wait for tomorrow's quota, or sign in to Google again.
 */
export function AdsFailure({
  error,
  onReconnect,
}: {
  error: Error | null;
  onReconnect?: () => void;
}) {
  if (!error) return null;
  const code = error instanceof AdsError ? error.code : "";
  return (
    <div
      role="alert"
      className="space-y-2 rounded-lg border border-destructive/30 bg-destructive/10 p-3 text-sm"
    >
      <p>{error.message}</p>
      {code === "ads_addon_required" ? (
        <a className="underline underline-offset-4" href={billingUrl()}>
          See Uplumo Ads tiers
        </a>
      ) : null}
      {code === "ads_grant_unavailable" && onReconnect ? (
        <Button type="button" variant="outline" onClick={onReconnect}>
          Sign in to Google again
        </Button>
      ) : null}
    </div>
  );
}
