import { createFileRoute } from "@tanstack/react-router";
import { CareersPage } from "@/client/features/staff-console/CareersPage";

export const Route = createFileRoute("/staff/careers")({
  component: CareersPage,
});
