import { useQuery } from "@tanstack/react-query";
import { hasReferralCookie, referralClaimQueryOptions } from "./referralsApi";

/**
 * Claims a referral link once the visitor is signed in to a workspace. It
 * runs only while the link's cookie is there; the server clears the cookie,
 * so it runs once per link. Nothing paid happens here.
 */
export function useReferralClaim(ready: boolean) {
  useQuery({
    ...referralClaimQueryOptions(),
    enabled: ready && hasReferralCookie(),
  });
}
