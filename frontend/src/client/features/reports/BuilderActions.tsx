import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { ChevronDown, LayoutTemplate, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/client/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/client/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/client/components/ui/dropdown-menu";
import { Input } from "@/client/components/ui/input";
import { Switch } from "@/client/components/ui/switch";
import { reportQueryKey, reportsQueryKey } from "./shared";
import {
  deleteLayout,
  generateReport,
  layoutsQueryKey,
  listLayouts,
  saveLayout,
  type ContentEdits,
} from "./reportBuilderApi";
import { defaultLayout, readyLayout, type Layout } from "./reportLayout";
import { ReportScheduleButton } from "./ReportScheduleDialog";
import {
  reportInput,
  type ReportCompare,
  type ReportPeriod,
} from "./SiteReportPeriod";

/** Templates (load, save for every client, delete) and Save report: the
 *  only controls in the top bar next to the title. */
export function BuilderActions({
  projectId,
  title,
  layout,
  period,
  compare,
  disabled,
  onLoad,
  reportId,
  contentEdits,
}: {
  projectId: string;
  /** Set when editing a saved report: Save updates it in place. */
  reportId?: string;
  title: string;
  layout: Layout;
  period: ReportPeriod;
  compare: ReportCompare;
  disabled: boolean;
  contentEdits: ContentEdits;
  onLoad: (layout: Layout) => void;
}) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [naming, setNaming] = useState(false);
  const [templateName, setTemplateName] = useState("");
  const [saving, setSaving] = useState(false);
  const [share, setShare] = useState(false);

  const layouts = useQuery({
    queryKey: layoutsQueryKey(projectId),
    queryFn: () => listLayouts(projectId),
    retry: false,
  });
  const saveTemplate = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: () =>
      // A template is the design, not one month's notes.
      saveLayout(projectId, {
        name: templateName.trim(),
        layout: { ...readyLayout(layout), notes: undefined },
      }),
    onSuccess: (saved) => {
      void queryClient.invalidateQueries({
        queryKey: layoutsQueryKey(projectId),
      });
      toast.success(`Template “${saved.name}” saved for every client project`);
      setNaming(false);
    },
  });
  const removeTemplate = useMutation({
    retry: false,
    mutationFn: (id: string) => deleteLayout(projectId, id),
    onSuccess: () =>
      void queryClient.invalidateQueries({
        queryKey: layoutsQueryKey(projectId),
      }),
  });
  const generate = useMutation({
    retry: false,
    meta: { errorToast: false },
    mutationFn: () =>
      generateReport(projectId, {
        ...reportInput(period, compare),
        title: title.trim(),
        layout: readyLayout(layout),
        share,
        reportId,
        contentEdits,
      }),
    onSuccess: (result) => {
      void queryClient.invalidateQueries({
        queryKey: reportsQueryKey(projectId),
      });
      void queryClient.invalidateQueries({
        queryKey: reportQueryKey(projectId, result.reportId),
      });
      toast.success(
        result.shareToken
          ? "Report saved and client link created"
          : "Report saved",
      );
      void navigate({
        to: "/p/$projectId/reports/$reportId",
        params: { projectId, reportId: result.reportId },
      });
    },
  });

  return (
    <div className="flex flex-wrap items-center gap-2">
      <DropdownMenu>
        <DropdownMenuTrigger
          render={<Button variant="outline" size="sm" className="h-9" />}
        >
          <LayoutTemplate data-icon="inline-start" />
          Templates
          <ChevronDown data-icon="inline-end" className="opacity-60" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-72">
          <DropdownMenuGroup>
            <DropdownMenuLabel>Start from</DropdownMenuLabel>
            <DropdownMenuItem
              onClick={() => onLoad(defaultLayout(layout.theme.accent))}
            >
              Standard monthly report
            </DropdownMenuItem>
            {(layouts.data ?? []).map((saved) => (
              <DropdownMenuItem
                key={saved.id}
                onClick={() => onLoad(saved.layout)}
                className="justify-between gap-2"
              >
                <span className="truncate">{saved.name}</span>
                <button
                  type="button"
                  aria-label={`Delete template ${saved.name}`}
                  className="grid size-6 place-items-center rounded hover:bg-destructive/10 hover:text-destructive"
                  onClick={(event) => {
                    event.stopPropagation();
                    removeTemplate.mutate(saved.id);
                  }}
                >
                  <Trash2 className="size-3.5" />
                </button>
              </DropdownMenuItem>
            ))}
          </DropdownMenuGroup>
          <DropdownMenuSeparator />
          <DropdownMenuItem
            onClick={() => {
              setTemplateName("");
              saveTemplate.reset();
              setNaming(true);
            }}
          >
            Save this design as a template…
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      {/* Each month's email uses the design; notes belong to one report. */}
      <ReportScheduleButton
        projectId={projectId}
        layout={{ ...readyLayout(layout), notes: undefined }}
      />
      <Button
        size="sm"
        className="h-9"
        disabled={disabled}
        onClick={() => {
          generate.reset();
          setSaving(true);
        }}
      >
        {reportId ? "Update report" : "Save report"}
      </Button>

      {naming ? (
        <Dialog open onOpenChange={(open) => !open && setNaming(false)}>
          <DialogContent className="sm:max-w-md">
            <DialogHeader>
              <DialogTitle>Save as template</DialogTitle>
              <DialogDescription>
                Every project in this workspace can start a report from it.
                Pages, widgets and style are saved; the numbers come from each
                project.
              </DialogDescription>
            </DialogHeader>
            <Input
              value={templateName}
              maxLength={80}
              placeholder="Monthly client report"
              aria-label="Template name"
              onChange={(event) => setTemplateName(event.target.value)}
            />
            {saveTemplate.isError ? (
              <p role="alert" className="text-sm text-destructive">
                {saveTemplate.error.message}
              </p>
            ) : null}
            <DialogFooter>
              <Button variant="ghost" onClick={() => setNaming(false)}>
                Cancel
              </Button>
              <Button
                disabled={!templateName.trim() || saveTemplate.isPending}
                onClick={() => saveTemplate.mutate()}
              >
                Save template
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      ) : null}

      {saving ? (
        <Dialog
          open
          onOpenChange={(open) =>
            !open && !generate.isPending && setSaving(false)
          }
        >
          <DialogContent className="sm:max-w-md">
            <DialogHeader>
              <DialogTitle>
                {reportId ? "Update report" : "Save report"}
              </DialogTitle>
              <DialogDescription>
                {reportId
                  ? `“${title.trim()}” is updated with your edits. Its client link stays the same. It uses no credits.`
                  : `“${title.trim()}” is saved with your edits. It uses no credits.`}
              </DialogDescription>
            </DialogHeader>
            <label className="flex items-start justify-between gap-3 text-sm">
              <span>
                <span className="block font-medium">Create a client link</span>
                <span className="block text-xs text-muted-foreground">
                  Anyone with the link can view the report. You can turn it off
                  later.
                </span>
              </span>
              <Switch checked={share} onCheckedChange={setShare} />
            </label>
            {generate.isError ? (
              <p role="alert" className="text-sm text-destructive">
                {generate.error.message}
              </p>
            ) : null}
            <DialogFooter>
              <Button
                variant="ghost"
                disabled={generate.isPending}
                onClick={() => setSaving(false)}
              >
                Cancel
              </Button>
              <Button
                disabled={generate.isPending}
                onClick={() => generate.mutate()}
              >
                {generate.isPending
                  ? "Saving…"
                  : reportId
                    ? "Update report"
                    : "Save report"}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      ) : null}
    </div>
  );
}
