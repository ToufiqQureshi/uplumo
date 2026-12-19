import { createFileRoute } from "@tanstack/react-router";
import { SupportPage } from "@/client/features/staff-console/SupportPage";

export const Route = createFileRoute("/staff/support")({
  component: SupportPage,
});
