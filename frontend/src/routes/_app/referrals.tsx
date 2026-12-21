import { createFileRoute } from "@tanstack/react-router";
import { ReferralsPage } from "@/client/features/referrals/ReferralsPage";

export const Route = createFileRoute("/_app/referrals")({
  component: ReferralsPage,
});
