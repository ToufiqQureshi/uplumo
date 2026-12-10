import { useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { Tabs, TabsList, TabsTrigger } from "@/client/components/ui/tabs";
import { buttonVariants } from "@/client/components/ui/button";
import type {
  RankTrackingConfig,
  RankTrackingRow,
} from "@/types/schemas/rank-tracking";
import { CompetitorsTab } from "./CompetitorsTab";
import {
  DomainResearchTab,
  type KeywordsAddedResult,
} from "./DomainResearchTab";
import {
  parseRankTrackingTab,
  RANK_TRACKING_TABS,
  type RankTrackingTab,
} from "./detailTabs";

const TAB_LABELS: Record<RankTrackingTab, string> = {
  rankings: "Rankings",
  keywords: "Keywords you rank for",
  pages: "Pages",
  competitors: "Competitors",
  backlinks: "Backlinks",
};

/**
 * The tabs of a tracked domain's page. Rankings (the page as it always was)
 * is passed in as `children`; the other tabs are rendered here. The paid
 * keyword and page tables stay unloaded until their button is clicked, and
 * stay loaded when the customer switches tabs and comes back.
 */
export function RankTrackingTabs({
  tab,
  onTabChange,
  config,
  projectId,
  rows,
  device,
  onKeywordsAdded,
  children,
}: {
  tab: RankTrackingTab;
  onTabChange: (tab: RankTrackingTab) => void;
  config: RankTrackingConfig;
  projectId: string;
  rows: RankTrackingRow[] | undefined;
  device: "desktop" | "mobile";
  onKeywordsAdded: (result: KeywordsAddedResult) => void;
  children: ReactNode;
}) {
  const [loaded, setLoaded] = useState({ keywords: false, pages: false });
  return (
    <>
      <Tabs
        value={tab}
        onValueChange={(value) => onTabChange(parseRankTrackingTab(value))}
      >
        <TabsList className="flex-wrap">
          {RANK_TRACKING_TABS.map((key) => (
            <TabsTrigger key={key} value={key}>
              {TAB_LABELS[key]}
            </TabsTrigger>
          ))}
        </TabsList>
      </Tabs>
      {tab === "rankings" ? (
        children
      ) : (
        <div className="min-w-0 overflow-hidden rounded-xl border border-border bg-card shadow-sm">
          {tab === "keywords" || tab === "pages" ? (
            <DomainResearchTab
              kind={tab}
              config={config}
              projectId={projectId}
              loaded={loaded[tab]}
              onLoad={() => setLoaded((l) => ({ ...l, [tab]: true }))}
              rows={rows}
              onKeywordsAdded={onKeywordsAdded}
            />
          ) : tab === "competitors" ? (
            <CompetitorsTab
              rows={rows ?? []}
              device={device}
              domain={config.domain}
            />
          ) : (
            <BacklinksLink projectId={projectId} domain={config.domain} />
          )}
        </div>
      )}
    </>
  );
}

function BacklinksLink({
  projectId,
  domain,
}: {
  projectId: string;
  domain: string;
}) {
  return (
    <div className="flex flex-col items-start gap-2 px-4 py-6">
      <p className="text-sm text-muted-foreground">
        See who links to {domain}. Backlinks are loaded on their own page, only
        when you ask for them.
      </p>
      <Link
        to="/p/$projectId/backlinks"
        params={{ projectId }}
        search={{ target: domain }}
        className={buttonVariants({ variant: "outline" })}
      >
        Open backlinks for {domain}
      </Link>
    </div>
  );
}
