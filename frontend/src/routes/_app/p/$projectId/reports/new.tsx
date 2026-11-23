import { createFileRoute } from "@tanstack/react-router";
import { ReportBuilder } from "@/client/features/reports/ReportBuilder";

export const Route = createFileRoute("/_app/p/$projectId/reports/new")({
  component: NewReportPage,
});

function NewReportPage() {
  const { projectId } = Route.useParams();
  return (
    <div className="h-[calc(100dvh-3.5rem)] min-h-0">
      <ReportBuilder projectId={projectId} />
    </div>
  );
}
