import { createFileRoute } from "@tanstack/react-router";
import { PayoutsPage } from "@/client/features/staff-console/PayoutsPage";

export const Route = createFileRoute("/staff/payouts")({
  component: PayoutsPage,
});
