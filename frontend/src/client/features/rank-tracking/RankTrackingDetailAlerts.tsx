import { AlertTriangle } from "lucide-react";
import { Alert, AlertDescription } from "@/client/components/ui/alert";
import type { RankTrackingConfig } from "@/types/schemas/rank-tracking";
import { FreePlanAlert } from "./FreePlanAlert";

type LatestRun = {
  status: string;
  maybeStale: boolean;
  errorMessage: string | null;
} | null;

/** The notices above a tracked domain: skipped, stale or failed checks. */
export function RankTrackingDetailAlerts({
  config,
  latestRun,
  isFreePlan,
}: {
  config: RankTrackingConfig;
  latestRun: LatestRun | undefined;
  isFreePlan: boolean;
}) {
  return (
    <>
      {config.lastSkipReason === "insufficient_credits" && (
        <Alert variant="warning">
          <AlertTriangle />
          <AlertDescription className="text-foreground">
            Last scheduled check was skipped due to insufficient credits. Top up
            your balance to resume automatic tracking.
          </AlertDescription>
        </Alert>
      )}

      {latestRun?.maybeStale && (
        <Alert variant="warning">
          <AlertTriangle />
          <AlertDescription className="text-foreground">
            This run may be unresponsive and will be cleaned up automatically.
          </AlertDescription>
        </Alert>
      )}

      {latestRun?.status === "failed" && (
        <Alert variant="destructive">
          <AlertTriangle />
          <AlertDescription className="text-foreground">
            <p>
              <span className="font-medium">Last check failed.</span>{" "}
              {latestRun.errorMessage}
            </p>
          </AlertDescription>
        </Alert>
      )}

      <FreePlanAlert visible={isFreePlan} />
    </>
  );
}
