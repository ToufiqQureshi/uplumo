import {
  Combobox,
  ComboboxChip,
  ComboboxChips,
  ComboboxChipsInput,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxItem,
  ComboboxList,
  ComboboxValue,
  useComboboxAnchor,
} from "@/client/components/ui/combobox";
import { Input } from "@/client/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/client/components/ui/select";
import {
  GA4_FILTER_MATCHES,
  type Ga4Field,
  type Ga4FilterMatch,
} from "./ga4Api";
import { fieldLabel } from "./ga4Fields";

export type Selection = {
  dimensions: string[];
  metrics: string[];
  filter?: { dimension: string; match: Ga4FilterMatch; value: string };
};

const MATCH_LABELS: Record<Ga4FilterMatch, string> = {
  contains: "contains",
  exact: "is exactly",
  begins_with: "starts with",
  ends_with: "ends with",
};

export function FieldPicker({
  label,
  placeholder,
  fields,
  loading,
  selected,
  max,
  incompatible,
  onChange,
}: {
  label: string;
  placeholder: string;
  fields: Ga4Field[] | undefined;
  loading: boolean;
  selected: string[];
  max: number;
  incompatible: Set<string>;
  onChange: (names: string[]) => void;
}) {
  const anchor = useComboboxAnchor();
  const items = fields ?? [];
  const value = selected.map(
    (name) =>
      items.find((field) => field.apiName === name) ?? {
        apiName: name,
        uiName: name,
        description: "",
        category: "",
        custom: false,
      },
  );
  return (
    <div className="space-y-1 text-xs text-muted-foreground">
      <span>{label}</span>
      <Combobox
        multiple
        items={items}
        value={value}
        onValueChange={(next, details) => {
          // Base UI clears every chip on Escape when the list is closed;
          // Escape should only close the list.
          if (details.reason === "escape-key") return;
          onChange(next.slice(0, max).map((field) => field.apiName));
        }}
        itemToStringLabel={(field) =>
          `${field.uiName} ${field.apiName} ${field.category}`
        }
        isItemEqualToValue={(a, b) => a.apiName === b.apiName}
      >
        <ComboboxChips ref={anchor} className="w-full">
          <ComboboxValue>
            {(chosen: Ga4Field[]) =>
              chosen.map((field) => (
                <ComboboxChip key={field.apiName}>{field.uiName}</ComboboxChip>
              ))
            }
          </ComboboxValue>
          <ComboboxChipsInput
            aria-label={label}
            placeholder={loading ? "Loading fields…" : placeholder}
          />
        </ComboboxChips>
        <ComboboxContent anchor={anchor}>
          <ComboboxEmpty className="px-3">No field matches.</ComboboxEmpty>
          <ComboboxList>
            {(field: Ga4Field) => {
              const chosen = selected.includes(field.apiName);
              return (
                <ComboboxItem
                  key={field.apiName}
                  value={field}
                  disabled={
                    !chosen &&
                    (incompatible.has(field.apiName) || selected.length >= max)
                  }
                  title={
                    incompatible.has(field.apiName)
                      ? "Google cannot combine this with your current choice"
                      : field.description
                  }
                >
                  <span className="min-w-0 flex-1 truncate">
                    {field.uiName}
                    {field.custom ? " (custom)" : ""}
                  </span>
                  <span className="shrink-0 text-xs text-muted-foreground">
                    {field.category}
                  </span>
                </ComboboxItem>
              );
            }}
          </ComboboxList>
        </ComboboxContent>
      </Combobox>
    </div>
  );
}

export function FilterControls({
  selection,
  fields,
  onChange,
}: {
  selection: Selection;
  fields: Ga4Field[] | undefined;
  onChange: (next: Selection) => void;
}) {
  const filter = selection.filter ?? {
    dimension: selection.dimensions[0] ?? "",
    match: "contains" as const,
    value: "",
  };
  const dimensionItems = selection.dimensions.map((name) => ({
    value: name,
    label: fieldLabel(fields, name),
  }));
  const matchItems = GA4_FILTER_MATCHES.map((value) => ({
    value,
    label: MATCH_LABELS[value],
  }));
  if (!dimensionItems.length) return null;
  return (
    <div className="flex flex-wrap items-end gap-2">
      <span className="pb-2 text-xs text-muted-foreground">
        Only rows where
      </span>
      <Select
        items={dimensionItems}
        value={filter.dimension}
        onValueChange={(dimension) =>
          dimension &&
          onChange({ ...selection, filter: { ...filter, dimension } })
        }
      >
        <SelectTrigger size="sm" className="w-40" aria-label="Filter field">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {dimensionItems.map((item) => (
            <SelectItem key={item.value} value={item.value}>
              {item.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <Select
        items={matchItems}
        value={filter.match}
        onValueChange={(match) => {
          const picked = GA4_FILTER_MATCHES.find((item) => item === match);
          if (picked)
            onChange({ ...selection, filter: { ...filter, match: picked } });
        }}
      >
        <SelectTrigger size="sm" className="w-32" aria-label="Filter match">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {matchItems.map((item) => (
            <SelectItem key={item.value} value={item.value}>
              {item.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <Input
        className="h-8 w-44"
        placeholder="any text"
        maxLength={500}
        value={filter.value}
        aria-label="Filter text"
        onChange={(event) =>
          onChange({
            ...selection,
            filter: { ...filter, value: event.target.value },
          })
        }
      />
    </div>
  );
}
