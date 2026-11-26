import { createFileRoute, redirect } from "@tanstack/react-router";

// Merged into another AI visibility tab. Old links and bookmarks keep working.
export const Route = createFileRoute(
  "/_app/p/$projectId/ai-visibility/opportunities",
)({
  beforeLoad: ({ params }) => {
    throw redirect({
      to: "/p/$projectId/ai-visibility",
      params: { projectId: params.projectId },
      replace: true,
    });
  },
});
