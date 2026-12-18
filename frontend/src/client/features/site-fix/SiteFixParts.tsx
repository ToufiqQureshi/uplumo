import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { Button } from "@/client/components/ui/button";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/client/components/ui/card";
import { Input } from "@/client/components/ui/input";
import { Textarea } from "@/client/components/ui/textarea";
import { getStandardErrorMessage } from "@/client/lib/error-messages";
import {
  changedFields,
  charCount,
  siteFixApi,
  siteFixKeys,
  type FixPage,
  type Ranges,
} from "./siteFixApi";

function Counter({
  text,
  min,
  max,
}: {
  text: string;
  min: number;
  max: number;
}) {
  const n = charCount(text);
  const ok = n >= min && n <= max;
  return (
    <span
      className={
        ok ? "text-xs text-muted-foreground" : "text-xs text-amber-600"
      }
    >
      {n} characters (Google shows {min} to {max} well)
    </span>
  );
}

export function PageEditor({
  projectId,
  page,
  ranges,
  platformName,
  confirmSave,
}: {
  projectId: string;
  page: FixPage;
  ranges: Ranges;
  platformName: string;
  confirmSave: () => boolean;
}) {
  const client = useQueryClient();
  const [title, setTitle] = useState(page.seoTitle || page.title);
  const [description, setDescription] = useState(page.description);
  const changes = changedFields(page, title, description);
  const apply = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: () =>
      siteFixApi.apply(projectId, { pageId: page.id, ...changes }),
    onSuccess: (res) => {
      toast.success(
        res.fixes.length > 0 ? `Saved to ${platformName}` : "Nothing changed",
      );
      void client.invalidateQueries({ queryKey: siteFixKeys.pages(projectId) });
      void client.invalidateQueries({
        queryKey: siteFixKeys.history(projectId),
      });
    },
  });
  if (!page.editable) {
    return (
      <p className="mt-2 text-sm text-muted-foreground">
        This page takes its title from a CMS template. Change it in{" "}
        {platformName}.
      </p>
    );
  }
  return (
    <div className="mt-3 space-y-3">
      <div className="space-y-1">
        <label htmlFor={`title-${page.id}`} className="text-sm font-medium">
          Title
        </label>
        <Input
          id={`title-${page.id}`}
          value={title}
          maxLength={ranges.titleLimit}
          onChange={(event) => setTitle(event.target.value)}
        />
        <Counter text={title} min={ranges.titleMin} max={ranges.titleMax} />
      </div>
      <div className="space-y-1">
        <label
          htmlFor={`description-${page.id}`}
          className="text-sm font-medium"
        >
          Description
        </label>
        <Textarea
          id={`description-${page.id}`}
          value={description}
          maxLength={ranges.descriptionLimit}
          onChange={(event) => setDescription(event.target.value)}
        />
        <Counter
          text={description}
          min={ranges.descriptionMin}
          max={ranges.descriptionMax}
        />
      </div>
      {apply.isError ? (
        <p role="alert" className="text-sm text-destructive">
          {getStandardErrorMessage(apply.error)}
        </p>
      ) : null}
      <Button
        disabled={!changes || apply.isPending}
        onClick={() => {
          if (confirmSave()) apply.mutate();
        }}
      >
        Save to {platformName}
      </Button>
    </div>
  );
}

export function FixHistory({
  projectId,
  confirmUndo,
}: {
  projectId: string;
  confirmUndo: () => boolean;
}) {
  const client = useQueryClient();
  const history = useQuery({
    queryKey: siteFixKeys.history(projectId),
    queryFn: () => siteFixApi.history(projectId),
    retry: false,
  });
  const undo = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: (fixId: string) => siteFixApi.undo(projectId, fixId),
    onSuccess: () => {
      toast.success("Change undone");
      void client.invalidateQueries({
        queryKey: siteFixKeys.history(projectId),
      });
      void client.invalidateQueries({ queryKey: siteFixKeys.pages(projectId) });
    },
  });
  const fixes = history.data?.fixes ?? [];
  if (fixes.length === 0) return null;
  return (
    <Card>
      <CardHeader>
        <CardTitle>Changes</CardTitle>
      </CardHeader>
      <CardContent>
        {undo.isError ? (
          <p role="alert" className="mb-2 text-sm text-destructive">
            {getStandardErrorMessage(undo.error)}
          </p>
        ) : null}
        <ul className="divide-y text-sm">
          {fixes.map((fix) => (
            <li key={fix.id} className="flex flex-wrap items-start gap-3 py-2">
              <div className="min-w-0 flex-1">
                <div className="font-medium">
                  {fix.pagePath} · {fix.field}
                </div>
                <div className="text-muted-foreground line-through">
                  {fix.oldValue || "(empty)"}
                </div>
                <div>{fix.newValue}</div>
              </div>
              {fix.status === "applied" ? (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={undo.isPending}
                  onClick={() => {
                    if (confirmUndo()) undo.mutate(fix.id);
                  }}
                >
                  Undo
                </Button>
              ) : (
                <span className="text-muted-foreground">Undone</span>
              )}
            </li>
          ))}
        </ul>
      </CardContent>
    </Card>
  );
}
