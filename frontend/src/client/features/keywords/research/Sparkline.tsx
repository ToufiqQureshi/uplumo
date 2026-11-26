/** A tiny bar chart of monthly search volumes. */
export function Sparkline({
  values,
  label,
}: {
  values: number[];
  label: string;
}) {
  const max = Math.max(1, ...values);
  if (values.length === 0)
    return <span className="text-muted-foreground">—</span>;
  return (
    <div className="flex h-6 items-end gap-px" role="img" aria-label={label}>
      {values.map((v, i) => (
        <div
          key={i}
          className="w-1 rounded-[1px] bg-muted-foreground/60"
          style={{ height: `${Math.max(8, (v / max) * 100)}%` }}
        />
      ))}
    </div>
  );
}
