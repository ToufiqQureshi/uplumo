import { createFileRoute } from "@tanstack/react-router";
import { PublicRoleReportPage } from "@/client/features/audit/share/PublicRoleReport";

// Public: opened from a share link, no sign-in. The server marks the page
// noindex and sends no referrer, because the token is part of the URL.
export const Route = createFileRoute("/r/audit/$token")({
  component: ReportRoute,
});

function ReportRoute() {
  const { token } = Route.useParams();
  return <PublicRoleReportPage token={token} />;
}
