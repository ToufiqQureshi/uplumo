import { useState } from "react";
import { PageHeader } from "@/client/components/PageHeader";
import { Button } from "@/client/components/ui/button";
import { Card, CardContent } from "@/client/components/ui/card";
import { Skeleton } from "@/client/components/ui/skeleton";
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@/client/components/ui/tabs";
import { useHostedPlanGate } from "@/client/features/billing/HostedPlanGate";
import { AIAnswersTab } from "./AIAnswersTab";
import { BusinessSetup } from "./BusinessSetup";
import { CheckTab } from "./CheckTab";
import { GridTab } from "./GridTab";
import { type Overview, useOverview } from "./localVisibilityApi";
import { BusinessHeader, OwnerOverview } from "./OwnerOverview";
import { ReviewsTab } from "./ReviewsTab";
import { WatchTab } from "./WatchTab";

const DESCRIPTION =
  "See where customers find you on Google Maps and what to fix first.";

export function LocalVisibilityPage({ projectId }: { projectId: string }) {
  const plan = useHostedPlanGate();
  const overview = useOverview(projectId);
  return (
    <div className="h-full overflow-auto px-4 py-4 pb-24 md:px-6 md:py-6 md:pb-8">
      <div className="mx-auto max-w-5xl space-y-6">
        <PageHeader title="Local Visibility" description={DESCRIPTION} />
        {plan === "free" ? (
          <Card>
            <CardContent className="py-6 text-sm">
              Local Visibility is on the Pro and Business plans.
            </CardContent>
          </Card>
        ) : overview.isPending ? (
          <Skeleton className="h-40 w-full" />
        ) : overview.error ? (
          <p role="alert" className="text-sm text-destructive">
            {overview.error.message}
          </p>
        ) : (
          <LocalBody projectId={projectId} overview={overview.data} />
        )}
      </div>
    </div>
  );
}

function LocalBody({
  projectId,
  overview,
}: {
  projectId: string;
  overview: Overview;
}) {
  const [editing, setEditing] = useState(false);
  const [tab, setTab] = useState("overview");
  const business = overview.business;
  if (!business || editing) {
    return (
      <div className="space-y-3">
        <BusinessSetup
          projectId={projectId}
          current={business}
          findCredits={overview.prices.find}
          onDone={() => {
            setEditing(false);
            setTab("overview");
          }}
        />
        {business ? (
          <Button variant="ghost" onClick={() => setEditing(false)}>
            Cancel
          </Button>
        ) : null}
      </div>
    );
  }
  return (
    <div className="space-y-4">
      <BusinessHeader
        business={business}
        reputation={overview.owner?.reputation}
        onEdit={() => setEditing(true)}
      />
      <Tabs value={tab} onValueChange={setTab}>
        <TabsList className="flex-wrap">
          <TabsTrigger value="overview">Overview</TabsTrigger>
          <TabsTrigger value="check">Profile comparison</TabsTrigger>
          <TabsTrigger value="grid">Map rank grid</TabsTrigger>
          <TabsTrigger value="reviews">Reviews</TabsTrigger>
          <TabsTrigger value="watch">Competitor watch</TabsTrigger>
          <TabsTrigger value="ai">AI answers</TabsTrigger>
        </TabsList>
        <TabsContent value="overview" className="pt-4">
          <OwnerOverview
            projectId={projectId}
            overview={overview}
            onSelect={setTab}
          />
        </TabsContent>
        <TabsContent value="check" className="pt-4">
          <CheckTab projectId={projectId} overview={overview} />
        </TabsContent>
        <TabsContent value="grid" className="pt-4">
          <GridTab projectId={projectId} overview={overview} />
        </TabsContent>
        <TabsContent value="reviews" className="pt-4">
          <ReviewsTab projectId={projectId} overview={overview} />
        </TabsContent>
        <TabsContent value="watch" className="pt-4">
          <WatchTab projectId={projectId} overview={overview} />
        </TabsContent>
        <TabsContent value="ai" className="pt-4">
          <AIAnswersTab projectId={projectId} business={business} />
        </TabsContent>
      </Tabs>
    </div>
  );
}
