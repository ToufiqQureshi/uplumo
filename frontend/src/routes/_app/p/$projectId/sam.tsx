import { createFileRoute, redirect } from "@tanstack/react-router";

// SAM was removed. Old links and bookmarks land on the dashboard.
export const Route = createFileRoute("/_app/p/$projectId/sam")({
  beforeLoad: ({ params }) => {
    throw redirect({
      to: "/p/$projectId",
      params: { projectId: params.projectId },
      replace: true,
    });
  },
});
