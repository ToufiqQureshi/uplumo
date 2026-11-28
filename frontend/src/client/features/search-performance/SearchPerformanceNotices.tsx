import { Link } from "@tanstack/react-router";
import { Button } from "@/client/components/ui/button";
import { noDataForSearchTypeMessage } from "@/client/features/search-performance/searchTypeRules";
import { ApiError } from "@/client/lib/uplumoApi";
import type { GscSearchType } from "@/types/schemas/search-performance";

/** Google answered 403 on a working connection: this account lost access to
 *  the property. Reconnecting would not help; another property would. */
export function isPropertyAccessError(error: unknown): boolean {
  return error instanceof ApiError && error.code === "gsc_property_access";
}

export function ChangePropertyButton({ projectId }: { projectId: string }) {
  return (
    <Button
      variant="outline"
      size="sm"
      nativeButton={false}
      render={
        <Link to="/p/$projectId/settings/integrations" params={{ projectId }} />
      }
    >
      Change property
    </Button>
  );
}

/** Shown instead of empty totals, chart and tabs when Google has nothing of
 *  the chosen search type for the period. */
export function NoDataForTypeCard({
  searchType,
  onBackToWeb,
}: {
  searchType: GscSearchType;
  onBackToWeb: () => void;
}) {
  return (
    <section className="flex flex-col items-start gap-3 rounded-xl border bg-card p-4 text-sm">
      <p>{noDataForSearchTypeMessage(searchType)}</p>
      <Button variant="outline" size="sm" onClick={onBackToWeb}>
        Back to Web
      </Button>
    </section>
  );
}
