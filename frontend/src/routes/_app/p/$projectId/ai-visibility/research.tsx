import { createFileRoute, useNavigate } from "@tanstack/react-router";
import {
  userRequestedRun,
  useUserRequestedRun,
} from "@/client/features/ai-search/userRequestedRun";
import { ResearchSwitch } from "@/client/features/ai-search/AiVisibilityTabs";
import { BrandLookupPage } from "@/client/features/ai-search/BrandLookupPage";
import { brandLookupSearchSchema } from "@/types/schemas/ai-search";

export const Route = createFileRoute(
  "/_app/p/$projectId/ai-visibility/research",
)({
  validateSearch: brandLookupSearchSchema,
  // The project switcher keeps this page; filter drafts must not follow.
  remountDeps: ({ params }) => params.projectId,
  component: BrandLookupRoute,
});

function BrandLookupRoute() {
  const { projectId } = Route.useParams();
  const navigate = useNavigate({ from: Route.fullPath });
  const requested = useUserRequestedRun();
  // `c` is already an opaque competitor string array via the schema transform.
  const { q = "", c = [], scope, loc } = Route.useSearch();

  return (
    <div className="flex flex-col gap-5">
      <ResearchSwitch projectId={projectId} />
      <BrandLookupPage
        projectId={projectId}
        requested={requested}
        initialQuery={q}
        initialCompetitors={c}
        initialScope={scope}
        initialLocationCode={loc}
        onSearchChange={(
          nextQuery,
          nextCompetitors,
          nextScope,
          nextLocation,
        ) => {
          void navigate({
            search: (prev) => ({
              ...prev,
              q: nextQuery.trim() || undefined,
              // One serialization site: comma-join the competitor list.
              c:
                nextCompetitors.length > 0
                  ? nextCompetitors.join(",")
                  : undefined,
              // The page passes a scope only when it differs from the default
              // derived from `q`.
              scope: nextScope,
              loc: nextLocation,
            }),
            replace: true,
            state: userRequestedRun,
          });
        }}
      />
    </div>
  );
}
