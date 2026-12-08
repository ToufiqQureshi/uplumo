import { createFileRoute } from "@tanstack/react-router";
import { RifzaPage } from "@/client/features/analyst/RifzaPage";

export const Route = createFileRoute("/_app/p/$projectId/rifza")({
  component: RifzaRoute,
});

function RifzaRoute() {
  return <RifzaPage projectId={Route.useParams().projectId} />;
}
