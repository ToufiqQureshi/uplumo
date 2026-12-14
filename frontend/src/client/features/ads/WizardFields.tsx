import { lines, type WizardValues } from "./wizardRules";

export const control =
  "block w-full rounded-lg border bg-background px-3 py-2 text-sm focus-visible:outline-ring";
export const hint = "text-xs text-muted-foreground";

export type SetValue = (
  key: Exclude<keyof WizardValues, "declaration">,
  value: string,
) => void;

export function TextField({
  label,
  value,
  onChange,
  type = "text",
  help,
  onBlur,
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  type?: string;
  help?: string;
  onBlur?: () => void;
}) {
  return (
    <label className="block space-y-1 text-sm">
      <span>{label}</span>
      <input
        className={control}
        type={type}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        onBlur={onBlur}
      />
      {help ? <span className={hint}>{help}</span> : null}
    </label>
  );
}

/** One count per line, red when a line is longer than Google accepts. */
function LineCounts({ text, max }: { text: string; max: number }) {
  const rows = lines(text);
  if (rows.length === 0) return null;
  return (
    <ul className="flex flex-wrap gap-1.5" aria-label="Characters per line">
      {rows.map((line, index) => (
        <li
          key={index}
          className={
            "rounded-full border px-2 py-0.5 text-xs " +
            (line.length > max
              ? "border-destructive/40 bg-destructive/10 text-destructive"
              : "text-muted-foreground")
          }
        >
          {line.length}/{max}
        </li>
      ))}
    </ul>
  );
}

export function LineArea({
  label,
  help,
  value,
  onChange,
  rows,
  max,
}: {
  label: string;
  help: string;
  value: string;
  onChange: (value: string) => void;
  rows: number;
  max?: number;
}) {
  return (
    <div className="space-y-2">
      <label className="block space-y-1 text-sm">
        <span>{label}</span>
        <textarea
          rows={rows}
          className={control}
          value={value}
          onChange={(event) => onChange(event.target.value)}
        />
      </label>
      <p className={hint}>{help}</p>
      {max ? <LineCounts text={value} max={max} /> : null}
    </div>
  );
}
