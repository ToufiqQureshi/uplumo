import { createFileRoute, redirect } from "@tanstack/react-router";

// Merged into another AI visibility tab. Old links and bookmarks keep working.
export const Route = createFileRoute("/_app/p/$projectId/ai-visibility/ideas")({
  beforeLoad: ({ params }) => {
    throw redirect({
      to: "/p/$projectId/ai-visibility/setup",
      params: { projectId: params.projectId },
      replace: true,
    });
  },
});
