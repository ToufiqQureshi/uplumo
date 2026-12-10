import { createFileRoute, redirect } from "@tanstack/react-router";

// The analyst was called Rifza before GrowMy. Old links and emails keep working.
export const Route = createFileRoute("/_app/p/$projectId/rifza")({
  beforeLoad: ({ params }) => {
    throw redirect({
      to: "/p/$projectId/growmy",
      params: { projectId: params.projectId },
      replace: true,
    });
  },
});
