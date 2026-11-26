import { createFileRoute, redirect } from "@tanstack/react-router";

// Merged into another AI visibility tab. Old links and bookmarks keep working.
export const Route = createFileRoute(
  "/_app/p/$projectId/ai-visibility/sentiment",
)({
  beforeLoad: ({ params }) => {
    throw redirect({
      to: "/p/$projectId/ai-visibility/prompts",
      params: { projectId: params.projectId },
      hash: "sentiment",
      replace: true,
    });
  },
});
