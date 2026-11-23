import { useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { QueryError } from "@/client/components/QueryState";
import { Button } from "@/client/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/client/components/ui/select";
import { Skeleton } from "@/client/components/ui/skeleton";
import { Spinner } from "@/client/components/ui/spinner";
import {
  checkGa4Compatibility,
  getGa4Metadata,
  runGa4Report,
  type Ga4Dates,
  type Ga4ReportRequest,
} from "./ga4Api";
import {
  FieldPicker,
  FilterControls,
  type Selection,
} from "./Ga4ExploreControls";
import { GA4_PRESETS } from "./ga4Fields";
import { PAGE_SIZE, ReportResult } from "./Ga4ReportTable";

const MAX_DIMENSIONS = 4;
const MAX_METRICS = 10;

function presetSelection(id: string): Selection {
  const preset = GA4_PRESETS.find((item) => item.id === id) ?? GA4_PRESETS[0];
  return { dimensions: [...preset.dimensions], metrics: [...preset.metrics] };
}

/** Builds the report request; a date breakdown reads oldest day first. */
export function reportRequest(
  selection: Selection,
  sort: { orderBy?: string; ascending: boolean },
  offset: number,
): Omit<Ga4ReportRequest, keyof Ga4Dates> {
  const byDate = !sort.orderBy && selection.dimensions.includes("date");
  return {
    dimensions: selection.dimensions,
    metrics: selection.metrics,
    ...(selection.filter?.value.trim()
      ? {
          filter: { ...selection.filter, value: selection.filter.value.trim() },
        }
      : {}),
    ...(byDate
      ? { orderBy: "date", ascending: true }
      : sort.orderBy
        ? { orderBy: sort.orderBy, ascending: sort.ascending }
        : {}),
    limit: PAGE_SIZE,
    offset,
  };
}

/** "Explore your data": pick a ready-made report or any GA4 dimensions and
 *  metrics, then read the table and what stands out in it. */
export function Ga4Explore({
  projectId,
  dates,
}: {
  projectId: string;
  dates: Ga4Dates;
}) {
  const [preset, setPreset] = useState<string>(GA4_PRESETS[0].id);
  const [draft, setDraft] = useState<Selection>(() =>
    presetSelection(GA4_PRESETS[0].id),
  );
  const [applied, setApplied] = useState<Selection>(draft);
  const [sort, setSort] = useState<{ orderBy?: string; ascending: boolean }>({
    ascending: false,
  });
  const [offset, setOffset] = useState(0);

  const metadata = useQuery({
    queryKey: ["ga4Metadata", projectId],
    queryFn: () => getGa4Metadata(projectId),
    staleTime: Infinity,
    retry: false,
  });
  const compatibility = useQuery({
    queryKey: ["ga4Compatibility", projectId, draft.dimensions, draft.metrics],
    queryFn: () =>
      checkGa4Compatibility(projectId, {
        dimensions: draft.dimensions,
        metrics: draft.metrics,
      }),
    enabled: metadata.isSuccess,
    staleTime: Infinity,
    retry: false,
    placeholderData: keepPreviousData,
  });
  const request = { ...dates, ...reportRequest(applied, sort, offset) };
  const report = useQuery({
    queryKey: ["ga4Report", projectId, request],
    queryFn: () => runGa4Report(projectId, request),
    staleTime: 5 * 60_000,
    retry: false,
    placeholderData: keepPreviousData,
  });

  const apply = (next: Selection) => {
    setApplied(next);
    setSort({ ascending: false });
    setOffset(0);
  };
  const choosePreset = (id: string | null) => {
    if (!id || id === "custom") return;
    setPreset(id);
    const next = presetSelection(id);
    setDraft(next);
    apply(next);
  };
  const editDraft = (next: Selection) => {
    setPreset("custom");
    setDraft(next);
  };
  const dirty = JSON.stringify(draft) !== JSON.stringify(applied);
  const canShow = draft.dimensions.length > 0 && draft.metrics.length > 0;
  const fields = metadata.data;
  const incompatibleDims = new Set(compatibility.data?.incompatibleDimensions);
  const incompatibleMetrics = new Set(compatibility.data?.incompatibleMetrics);
  const presetItems = [
    ...GA4_PRESETS.map(({ id, label }) => ({ value: id, label })),
    { value: "custom", label: "Custom report" },
  ];

  return (
    <section className="space-y-3 rounded-xl border bg-card p-4">
      <div>
        <h2 className="text-base font-semibold">Explore your data</h2>
        <p className="text-sm text-muted-foreground">
          Pick a report, or choose any dimensions (what to group by) and metrics
          (what to count) your Google Analytics has.
        </p>
      </div>

      <div className="grid gap-3 lg:grid-cols-[14rem_1fr_1fr]">
        <label className="space-y-1 text-xs text-muted-foreground">
          What do you want to see?
          <Select
            items={presetItems}
            value={preset}
            onValueChange={choosePreset}
          >
            <SelectTrigger className="w-full" aria-label="Report">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {presetItems.map((item) => (
                <SelectItem
                  key={item.value}
                  value={item.value}
                  disabled={item.value === "custom"}
                >
                  {item.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </label>
        <FieldPicker
          label={`Dimensions (up to ${MAX_DIMENSIONS})`}
          placeholder="Add a dimension…"
          fields={fields?.dimensions}
          loading={metadata.isPending}
          selected={draft.dimensions}
          max={MAX_DIMENSIONS}
          incompatible={incompatibleDims}
          onChange={(dimensions) =>
            editDraft({
              ...draft,
              dimensions,
              filter:
                draft.filter && dimensions.includes(draft.filter.dimension)
                  ? draft.filter
                  : undefined,
            })
          }
        />
        <FieldPicker
          label={`Metrics (up to ${MAX_METRICS})`}
          placeholder="Add a metric…"
          fields={fields?.metrics}
          loading={metadata.isPending}
          selected={draft.metrics}
          max={MAX_METRICS}
          incompatible={incompatibleMetrics}
          onChange={(metrics) => editDraft({ ...draft, metrics })}
        />
      </div>

      <div className="flex flex-wrap items-end gap-2">
        <FilterControls
          selection={draft}
          fields={fields?.dimensions}
          onChange={editDraft}
        />
        <Button
          type="button"
          size="sm"
          disabled={!canShow || !dirty}
          onClick={() => apply(draft)}
        >
          Show report
        </Button>
        {metadata.isError ? (
          <p className="text-xs text-destructive">
            Could not load the list of Google Analytics fields.
          </p>
        ) : null}
        {report.isFetching ? (
          <Spinner className="size-4 text-muted-foreground" />
        ) : null}
      </div>

      {report.isError ? (
        <QueryError
          error={report.error}
          fallback="Google Analytics could not run this report"
          onRetry={() => void report.refetch()}
          isRetrying={report.isFetching}
        />
      ) : null}
      {report.isPending ? (
        <Skeleton className="h-64" />
      ) : report.data ? (
        <ReportResult
          report={report.data}
          fields={fields}
          filtered={Boolean(applied.filter?.value.trim())}
          sort={sort}
          onSort={(orderBy) => {
            setOffset(0);
            setSort((current) => ({
              orderBy,
              ascending:
                current.orderBy === orderBy ? !current.ascending : false,
            }));
          }}
          onPage={setOffset}
        />
      ) : null}
    </section>
  );
}
