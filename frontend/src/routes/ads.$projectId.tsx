import { createFileRoute } from "@tanstack/react-router";
import { AdsDashboard } from "@/client/features/ads/AdsDashboard";

export const Route = createFileRoute("/ads/$projectId")({
  component: AdsPage,
});

function AdsPage() {
  const { projectId } = Route.useParams();
  return <AdsDashboard key={projectId} projectId={projectId} />;
}
