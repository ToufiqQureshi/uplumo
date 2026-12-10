import { createFileRoute } from "@tanstack/react-router";
import { RifzaPage } from "@/client/features/analyst/RifzaPage";

export const Route = createFileRoute("/_app/p/$projectId/growmy")({
  component: GrowMyRoute,
});

function GrowMyRoute() {
  return <RifzaPage projectId={Route.useParams().projectId} />;
}
