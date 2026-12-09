import { createFileRoute } from "@tanstack/react-router";
import { SiteFixPage } from "@/client/features/site-fix/SiteFixPage";

export const Route = createFileRoute("/_app/p/$projectId/fix-it")({
  component: FixItRoute,
});

function FixItRoute() {
  return <SiteFixPage projectId={Route.useParams().projectId} />;
}
