import { X } from "lucide-react";
import { cn } from "cn";
import { Button } from "@/client/components/ui/button";
import { Input } from "@/client/components/ui/input";
import { Switch } from "@/client/components/ui/switch";
import type { ReportOptions } from "./reportBuilderApi";
import {
  FONTS,
  SWATCHES,
  type EditedGroup,
  type Theme,
  type Widget,
} from "./reportLayout";
import { EditableLines, WidgetComment } from "./ReportTextEditors";
import { GoalsEditor } from "./ReportGoalsNotes";
import { catalogEntry } from "./widgetCatalog";
import { WidgetSettings } from "./WidgetSettings";

const HEX = /^#[0-9a-fA-F]{6}$/;

function Section({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
  return (
    <section className="space-y-2">
      <h3 className="text-xs font-medium text-muted-foreground">{title}</h3>
      {children}
    </section>
  );
}

function ThemePanel({
  theme,
  onChange,
  onDone,
}: {
  theme: Theme;
  onChange: (theme: Theme) => void;
  onDone: () => void;
}) {
  return (
    <div className="space-y-6">
      <div className="flex items-start justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold">Report style</h2>
          <p className="text-xs text-muted-foreground">
            Applies to every page. Select a widget to edit it.
          </p>
        </div>
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label="Close report style"
          onClick={onDone}
        >
          <X />
        </Button>
      </div>
      <Section title="Brand colour">
        <div className="flex flex-wrap gap-2">
          {SWATCHES.map((color) => (
            <button
              key={color}
              type="button"
              aria-label={`Use ${color}`}
              aria-pressed={theme.accent.toLowerCase() === color}
              onClick={() => onChange({ ...theme, accent: color })}
              style={{ background: color }}
              className={cn(
                "size-8 rounded-full ring-offset-2 ring-offset-background transition-shadow",
                theme.accent.toLowerCase() === color
                  ? "ring-2 ring-foreground"
                  : "ring-1 ring-border",
              )}
            />
          ))}
        </div>
        <div className="flex items-center gap-2">
          <input
            type="color"
            aria-label="Pick any colour"
            value={HEX.test(theme.accent) ? theme.accent : "#5b3df5"}
            onChange={(event) =>
              onChange({ ...theme, accent: event.target.value })
            }
            className="size-9 cursor-pointer rounded-md border bg-background p-1"
          />
          <Input
            value={theme.accent}
            maxLength={7}
            aria-label="Brand colour hex"
            aria-invalid={!HEX.test(theme.accent)}
            className="h-9 font-mono text-sm"
            onChange={(event) =>
              onChange({ ...theme, accent: event.target.value.trim() })
            }
          />
        </div>
        <p className="text-xs text-muted-foreground">
          Headings, charts and the cover use it.
        </p>
      </Section>
      <Section title="Font">
        <div className="grid grid-cols-2 gap-2">
          {FONTS.map((font) => (
            <button
              key={font.value}
              type="button"
              aria-pressed={theme.font === font.value}
              onClick={() => onChange({ ...theme, font: font.value })}
              className={cn(
                "rounded-lg border px-3 py-2 text-left text-sm",
                theme.font === font.value
                  ? "border-foreground ring-1 ring-foreground"
                  : "hover:bg-muted",
                font.value === "serif" && "font-serif",
                font.value === "mono" && "font-mono",
              )}
            >
              {font.label}
            </button>
          ))}
        </div>
      </Section>
      <Section title="Layout style">
        <div className="grid grid-cols-3 gap-2">
          {(
            [
              {
                id: "presentation",
                label: "Presentation",
                background: `linear-gradient(90deg, ${theme.accent} 12%, #111e35 12%)`,
              },
              {
                id: "simple",
                label: "Light",
                background: `linear-gradient(160deg, ${theme.accent}33, transparent 70%)`,
              },
              { id: "color", label: "Full colour", background: theme.accent },
            ] as const
          ).map(({ id: cover, label, background }) => (
            <button
              key={cover}
              type="button"
              aria-pressed={theme.cover === cover}
              onClick={() => onChange({ ...theme, cover })}
              className={cn(
                "overflow-hidden rounded-lg border text-left text-xs",
                theme.cover === cover
                  ? "border-foreground ring-1 ring-foreground"
                  : "hover:bg-muted",
              )}
            >
              <span className="block h-10" style={{ background }} />
              <span className="block px-2 py-1.5">{label}</span>
            </button>
          ))}
        </div>
      </Section>
      <label className="flex items-start justify-between gap-3 text-sm">
        <span>
          <span className="block font-medium">
            Show earlier values and changes
          </span>
          <span className="block text-xs text-muted-foreground">
            Earlier values, columns and badges like ▲ 12%, from the "Compare
            with" choice. A percent needs enough data in the earlier window.
          </span>
        </span>
        <Switch
          checked={theme.showChanges}
          onCheckedChange={(showChanges) => onChange({ ...theme, showChanges })}
        />
      </label>
    </div>
  );
}

/** The right panel: the selected widget's settings, else the report style. */
export function BuilderInspector({
  theme,
  widget,
  reason,
  options,
  autoLines,
  styleOpen,
  onTheme,
  onWidget,
  onClose,
  onCloseStyle,
}: {
  theme: Theme;
  widget: Widget | null;
  reason: string | null;
  options: ReportOptions | undefined;
  /** The lines the report writes for a summary or wins widget. */
  autoLines: EditedGroup[] | undefined;
  styleOpen: boolean;
  onTheme: (theme: Theme) => void;
  onWidget: (widget: Widget) => void;
  onClose: () => void;
  onCloseStyle: () => void;
}) {
  if (!widget && styleOpen) {
    return (
      <ThemePanel theme={theme} onChange={onTheme} onDone={onCloseStyle} />
    );
  }
  if (!widget) return null;
  const entry = catalogEntry(widget.type);
  return (
    <div className="space-y-5">
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <p className="text-xs text-muted-foreground">{entry.source.label}</p>
          <h2 className="text-sm font-semibold">{entry.label}</h2>
          <p className="text-xs text-muted-foreground">{entry.description}</p>
        </div>
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label="Close widget settings"
          onClick={onClose}
        >
          <X />
        </Button>
      </div>
      {reason ? (
        <p className="rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-900 dark:bg-amber-950/40 dark:text-amber-200">
          {reason}
        </p>
      ) : null}
      <WidgetSettings widget={widget} options={options} onChange={onWidget} />
      {widget.type === "goals" ? (
        <GoalsEditor widget={widget} onChange={onWidget} />
      ) : null}
      {widget.type === "summary" || widget.type === "wins" ? (
        <EditableLines widget={widget} auto={autoLines} onChange={onWidget} />
      ) : null}
      {widget.type !== "heading" ? (
        <WidgetComment widget={widget} onChange={onWidget} />
      ) : null}
    </div>
  );
}
