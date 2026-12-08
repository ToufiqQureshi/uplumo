import type { RankTrackingMapPack } from "@/types/schemas/rank-tracking";

const numberFormatter = new Intl.NumberFormat("en-US");

function ratingText(
  rating: number | null | undefined,
  reviews: number | null | undefined,
): string {
  const parts: string[] = [];
  if (rating != null) parts.push(`${rating}★`);
  if (reviews != null) parts.push(`(${numberFormatter.format(reviews)})`);
  return parts.join(" ");
}

/**
 * mapPackLabel is the text of the Maps cell: "#2 · 4.1★ (3,100)" when the
 * tracked domain is in the pack, "Not in Maps" when the pack exists without it,
 * and null when the SERP had no pack.
 */
export function mapPackLabel(
  pack: RankTrackingMapPack | null | undefined,
): string | null {
  if (!pack) return null;
  if (pack.position == null) return "Not in Maps";
  return [`#${pack.position}`, ratingText(pack.rating, pack.reviews)]
    .filter(Boolean)
    .join(" · ");
}

/** mapPackTitle lists the pack entries for the hover text. */
export function mapPackTitle(
  pack: RankTrackingMapPack | null | undefined,
): string | undefined {
  if (!pack || pack.entries.length === 0) return undefined;
  return pack.entries
    .map((e) =>
      [`${e.rank}. ${e.title}`, ratingText(e.rating, e.reviews), e.domain]
        .filter(Boolean)
        .join(" · "),
    )
    .join("\n");
}
