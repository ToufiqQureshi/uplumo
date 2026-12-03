import { createFileRoute } from "@tanstack/react-router";
import { PublicRoleReportPage } from "@/client/features/audit/share/PublicRoleReport";

// Public: opened from a share link, no sign-in. The server marks the page
// noindex and sends no referrer, because the token is part of the URL.
export const Route = createFileRoute("/r/audit/$token")({
  component: ReportRoute,
});

function ReportRoute() {
  const { token } = Route.useParams();
  // html and body never scroll (app.css), so a page outside the app shell
  // needs its own scroll container, as AuthPage does.
  return (
    <div className="h-[100dvh] overflow-y-auto bg-background">
      <PublicRoleReportPage token={token} />
    </div>
  );
}
