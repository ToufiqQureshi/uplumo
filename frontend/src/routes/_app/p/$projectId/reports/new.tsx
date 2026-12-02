import { createFileRoute } from "@tanstack/react-router";
import { z } from "zod";
import { ReportBuilder } from "@/client/features/reports/ReportBuilder";

export const Route = createFileRoute("/_app/p/$projectId/reports/new")({
  // `edit` opens a saved site report in the builder.
  validateSearch: z.object({
    edit: z.string().min(1).optional().catch(undefined),
  }),
  component: NewReportPage,
});

function NewReportPage() {
  const { projectId } = Route.useParams();
  const { edit } = Route.useSearch();
  return (
    <div className="h-[calc(100dvh-3.5rem)] min-h-0">
      <ReportBuilder projectId={projectId} editReportId={edit} />
    </div>
  );
}
