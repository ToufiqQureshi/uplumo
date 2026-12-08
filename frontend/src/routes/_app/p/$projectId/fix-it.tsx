import { createFileRoute } from "@tanstack/react-router";
import { z } from "zod";
import { SiteFixPage } from "@/client/features/site-fix/SiteFixPage";

// A platform install comes back here with its outcome.
const searchSchema = z.object({
  connected: z.string().optional().catch(undefined),
  error: z.string().optional().catch(undefined),
});

export const Route = createFileRoute("/_app/p/$projectId/fix-it")({
  validateSearch: searchSchema,
  component: FixItRoute,
});

function FixItRoute() {
  const { connected, error } = Route.useSearch();
  return (
    <SiteFixPage
      projectId={Route.useParams().projectId}
      installResult={{ connected, error }}
    />
  );
}
