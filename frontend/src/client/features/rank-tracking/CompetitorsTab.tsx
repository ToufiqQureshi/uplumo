import { ChevronDown, ChevronRight } from "lucide-react";
import { useState } from "react";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import type { RankTrackingRow } from "@/types/schemas/rank-tracking";
import { type CompetitorSummary, summarizeCompetitors } from "./competitors";

/**
 * CompetitorsTab lists the sites that rank above the tracked domain on its
 * keywords, from the latest stored checks. Free: it makes no request.
 */
// The rows shown before "Show all": the sites that beat you most often.
const SHOWN = 10;

export function CompetitorsTab({
  rows,
  device,
  domain,
}: {
  rows: RankTrackingRow[];
  device: "desktop" | "mobile";
  domain: string;
}) {
  const [showAll, setShowAll] = useState(false);
  const { checked, competitors } = summarizeCompetitors(rows, device, domain);
  if (competitors.length === 0) {
    return (
      <p className="px-4 py-6 text-sm text-muted-foreground">
        No competitor data yet. Run a rank check and the sites that rank for
        your keywords will show up here.
      </p>
    );
  }
  return (
    <div className="space-y-3 px-4 pb-4">
      <p className="text-sm text-muted-foreground">
        Sites that rank above you on your tracked keywords, from your latest
        checks ({checked} {checked === 1 ? "keyword" : "keywords"} checked).
      </p>
      <div className="overflow-x-auto rounded-md border">
        <table className="w-full text-sm">
          <thead className="bg-muted/50 text-left text-xs text-muted-foreground">
            <tr>
              <th className="px-3 py-2 font-medium">Domain</th>
              <th className="px-3 py-2 font-medium">Above you on</th>
              <th className="px-3 py-2 font-medium">Shared keywords</th>
              <th className="px-3 py-2 font-medium">Best</th>
              <th className="px-3 py-2 font-medium">Avg</th>
              <th className="px-3 py-2 font-medium">AI cited</th>
            </tr>
          </thead>
          <tbody>
            {(showAll ? competitors : competitors.slice(0, SHOWN)).map((c) => (
              <CompetitorRow key={c.domain} competitor={c} />
            ))}
          </tbody>
        </table>
      </div>
      {competitors.length > SHOWN && (
        <Button size="sm" variant="link" onClick={() => setShowAll((v) => !v)}>
          {showAll ? "Show the top 10" : `Show all ${competitors.length}`}
        </Button>
      )}
    </div>
  );
}

function CompetitorRow({ competitor: c }: { competitor: CompetitorSummary }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <tr className="border-t">
        <td className="px-3 py-2">
          <Button
            variant="ghost"
            size="xs"
            aria-expanded={open}
            onClick={() => setOpen((v) => !v)}
          >
            {open ? <ChevronDown /> : <ChevronRight />}
            {c.domain}
          </Button>
        </td>
        <td className="px-3 py-2">
          <Badge variant={c.aboveYou > 0 ? "secondary" : "outline"}>
            {c.aboveYou}
          </Badge>
        </td>
        <td className="px-3 py-2">{c.keywords}</td>
        <td className="px-3 py-2">{c.bestRank}</td>
        <td className="px-3 py-2">{c.avgRank}</td>
        <td className="px-3 py-2">{c.aiCited}</td>
      </tr>
      {open && (
        <tr className="border-t bg-muted/30">
          <td colSpan={6} className="px-3 py-2">
            <ul className="space-y-1 text-xs">
              {c.details.map((d) => (
                <li key={d.keyword} className="flex gap-3">
                  <span className="min-w-0 flex-1 truncate">{d.keyword}</span>
                  <span>Them #{d.rank}</span>
                  <span className="text-muted-foreground">
                    You {d.yourRank === null ? "not ranking" : `#${d.yourRank}`}
                  </span>
                </li>
              ))}
            </ul>
          </td>
        </tr>
      )}
    </>
  );
}
