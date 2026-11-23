import type { Widget } from "./reportLayout";

/**
 * Generates a compact thumbnail layout representation of a page's widgets.
 * Returns up to 6 rows, each representing the layout of widgets.
 *
 * Layout rules:
 * - A "full" widget (width !== "half" or type === "heading") maps to "full"
 * - Two consecutive "half"-width widgets map to one "half-pair"
 * - A "half"-width widget not followed by another maps to "half"
 */
export function thumbnailRows(
  widgets: Widget[],
): ("full" | "half-pair" | "half")[] {
  const rows: ("full" | "half-pair" | "half")[] = [];

  let i = 0;
  while (i < widgets.length && rows.length < 6) {
    const widget = widgets[i];

    // Check if this is a full-width widget
    const isFull = widget.type === "heading" || widget.width !== "half";

    if (isFull) {
      rows.push("full");
      i++;
    } else {
      // This is a half-width widget; check if the next one is also half
      // A heading is always full width, even when its width says half.
      const next = widgets.at(i + 1);
      const nextIsHalf = next?.type !== "heading" && next?.width === "half";

      if (nextIsHalf) {
        rows.push("half-pair");
        i += 2; // Skip both widgets
      } else {
        rows.push("half");
        i++;
      }
    }
  }

  return rows;
}
