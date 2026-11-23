import { cn } from "cn";

/** The drawings a widget can take, as tiny line art. */
const ART: Record<string, string> = {
  Numbers: "M4 26v-8M14 26V8M24 26v-12M34 26V4M44 26V14",
  Line: "M2 24 L10 16 L18 20 L28 8 L38 12 L46 4",
  Bars: "M2 6h40M2 14h28M2 22h16",
  Table: "M2 4h44M2 12h44M2 20h44M2 28h44M16 4v24",
  Text: "M2 6h44M2 13h40M2 20h44M2 27h24",
  Section: "M2 10h30M2 20h44",
  Donut: "M24 4a12 12 0 1 1-0.1 0M24 10a6 6 0 1 0 0.1 0",
};

/** A small picture of what a widget or view draws. */
export function ShapeArt({
  shape,
  className,
}: {
  shape: string;
  className?: string;
}) {
  return (
    <svg
      viewBox="0 0 48 30"
      fill="none"
      stroke="currentColor"
      strokeWidth="2.2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      className={cn("h-7 w-11", className)}
    >
      <path d={ART[shape] ?? ART.Table} />
    </svg>
  );
}
