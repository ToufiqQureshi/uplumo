import {
  closestCenter,
  DndContext,
  KeyboardSensor,
  PointerSensor,
  useSensor,
  useSensors,
  type DragEndEvent,
} from "@dnd-kit/core";
import {
  SortableContext,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { Copy, GripVertical, Plus, Trash2 } from "lucide-react";
import { cn } from "cn";
import { Button } from "@/client/components/ui/button";
import { Input } from "@/client/components/ui/input";
import {
  MAX_PAGES,
  MAX_WIDGETS,
  move,
  newId,
  widgetCount,
  type Layout,
  type LayoutPage,
  type Widget,
} from "./reportLayout";
import { thumbnailRows } from "./pageThumbnail";
import { catalogEntry } from "./widgetCatalog";

function SortableRow({
  id,
  label,
  children,
}: {
  id: string;
  label: string;
  children: (handle: React.ReactNode) => React.ReactNode;
}) {
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id });
  const handle = (
    <button
      type="button"
      aria-label={`Drag ${label}`}
      className="grid size-7 shrink-0 cursor-grab place-items-center rounded-md text-muted-foreground hover:bg-muted active:cursor-grabbing"
      {...attributes}
      {...listeners}
    >
      <GripVertical className="size-4" />
    </button>
  );
  return (
    <li
      ref={setNodeRef}
      style={{ transform: CSS.Transform.toString(transform), transition }}
      className={cn("list-none", isDragging && "relative z-10 opacity-80")}
    >
      {children(handle)}
    </li>
  );
}

function useListSensors() {
  return useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    }),
  );
}

function reorder<T extends { id: string }>(list: T[], event: DragEndEvent) {
  const from = list.findIndex((x) => x.id === event.active.id);
  const to = list.findIndex((x) => x.id === event.over?.id);
  return move(list, from, to);
}

function widgetLabel(widget: Widget) {
  if (widget.type === "heading" || widget.type === "text") {
    return (
      widget.options.text?.split("\n")[0]?.slice(0, 60) ||
      catalogEntry(widget.type).label
    );
  }
  return widget.title || catalogEntry(widget.type).label;
}

/** Pages on the left; the open page's widgets under it. Both lists can be
 *  dragged with a mouse or moved with the keyboard (space, arrows, space). */
export function BuilderOutline({
  layout,
  pageId,
  widgetId,
  onChange,
  onSelectPage,
  onSelectWidget,
  onAddWidget,
}: {
  layout: Layout;
  pageId: string;
  widgetId: string | null;
  onChange: (layout: Layout) => void;
  onSelectPage: (id: string) => void;
  onSelectWidget: (id: string | null) => void;
  onAddWidget: () => void;
}) {
  const sensors = useListSensors();
  const full = widgetCount(layout) >= MAX_WIDGETS;
  const setPages = (pages: LayoutPage[]) => onChange({ ...layout, pages });
  const setPage = (page: LayoutPage) =>
    setPages(layout.pages.map((p) => (p.id === page.id ? page : p)));
  const addPage = () => {
    const page = {
      id: newId("p"),
      title: `Page ${layout.pages.length + 1}`,
      widgets: [],
    };
    setPages([...layout.pages, page]);
    onSelectPage(page.id);
  };
  const removePage = (id: string) => {
    const pages = layout.pages.filter((p) => p.id !== id);
    setPages(pages);
    if (id === pageId && pages[0]) onSelectPage(pages[0].id);
  };

  return (
    <nav aria-label="Report pages" className="flex flex-col gap-1">
      <p className="px-2 pb-1 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
        Pages
      </p>
      <DndContext
        sensors={sensors}
        collisionDetection={closestCenter}
        onDragEnd={(event) => setPages(reorder(layout.pages, event))}
      >
        <SortableContext
          items={layout.pages.map((p) => p.id)}
          strategy={verticalListSortingStrategy}
        >
          <ul className="space-y-1">
            {layout.pages.map((page, index) => {
              const open = page.id === pageId;
              return (
                <SortableRow key={page.id} id={page.id} label={page.title}>
                  {(handle) => (
                    <div
                      className={cn(
                        "rounded-lg",
                        open && "bg-muted/60 ring-1 ring-border",
                      )}
                    >
                      <div className="flex items-center gap-1 pr-1">
                        {handle}
                        {open ? (
                          <Input
                            value={page.title}
                            maxLength={60}
                            aria-label="Page name"
                            className="h-8 flex-1 bg-background text-sm font-medium"
                            onChange={(event) =>
                              setPage({ ...page, title: event.target.value })
                            }
                          />
                        ) : (
                          <button
                            type="button"
                            onClick={() => {
                              onSelectPage(page.id);
                              onSelectWidget(null);
                            }}
                            className="flex h-8 min-w-0 flex-1 items-center gap-2 rounded-md px-1 text-left text-sm hover:bg-muted"
                          >
                            <div
                              className="w-9 shrink-0 rounded bg-muted p-0.5 aria-hidden:true"
                              style={{ width: "36px", height: "28px" }}
                              aria-hidden="true"
                            >
                              <div className="flex h-full flex-col gap-0.5">
                                {thumbnailRows(page.widgets).map((row, i) => (
                                  <div key={i} className="flex gap-0.5">
                                    {row === "full" && (
                                      <div className="h-0.5 w-full rounded-sm bg-foreground/25" />
                                    )}
                                    {row === "half-pair" && (
                                      <>
                                        <div className="h-0.5 w-1/2 rounded-sm bg-foreground/25" />
                                        <div className="h-0.5 w-1/2 rounded-sm bg-foreground/25" />
                                      </>
                                    )}
                                    {row === "half" && (
                                      <div className="h-0.5 w-1/2 rounded-sm bg-foreground/25" />
                                    )}
                                  </div>
                                ))}
                              </div>
                            </div>
                            <span className="grid size-5 shrink-0 place-items-center rounded bg-muted text-[11px] font-semibold text-muted-foreground">
                              {index + 1}
                            </span>
                            <span className="truncate">
                              {page.title || "Untitled page"}
                            </span>
                            <span className="ml-auto text-xs text-muted-foreground">
                              {page.widgets.length}
                            </span>
                          </button>
                        )}
                        {open && layout.pages.length > 1 ? (
                          <Button
                            type="button"
                            variant="ghost"
                            size="icon-sm"
                            aria-label={`Delete page ${page.title}`}
                            onClick={() => removePage(page.id)}
                          >
                            <Trash2 />
                          </Button>
                        ) : null}
                      </div>
                      {open ? (
                        <PageWidgets
                          page={page}
                          widgetId={widgetId}
                          full={full}
                          onChange={setPage}
                          onSelect={onSelectWidget}
                          onAdd={onAddWidget}
                          onDuplicate={(w) => {
                            const at = page.widgets.findIndex(
                              (x) => x.id === w.id,
                            );
                            const copy = {
                              ...w,
                              id: newId("w"),
                            };
                            setPage({
                              ...page,
                              widgets: [
                                ...page.widgets.slice(0, at + 1),
                                copy,
                                ...page.widgets.slice(at + 1),
                              ],
                            });
                            onSelectWidget(copy.id);
                          }}
                        />
                      ) : null}
                    </div>
                  )}
                </SortableRow>
              );
            })}
          </ul>
        </SortableContext>
      </DndContext>
      <Button
        type="button"
        variant="outline"
        className="mt-2 justify-start border-dashed"
        disabled={layout.pages.length >= MAX_PAGES}
        onClick={addPage}
      >
        <Plus data-icon="inline-start" />
        Add page
      </Button>
      <p className="px-2 pt-2 text-xs text-muted-foreground">
        {widgetCount(layout)}/{MAX_WIDGETS} widgets · {layout.pages.length}/
        {MAX_PAGES} pages
      </p>
    </nav>
  );
}

function PageWidgets({
  page,
  widgetId,
  full,
  onChange,
  onSelect,
  onAdd,
  onDuplicate,
}: {
  page: LayoutPage;
  widgetId: string | null;
  full: boolean;
  onChange: (page: LayoutPage) => void;
  onSelect: (id: string | null) => void;
  onAdd: () => void;
  onDuplicate: (widget: Widget) => void;
}) {
  const sensors = useListSensors();
  return (
    <div className="space-y-1 px-1.5 pb-2 pt-1">
      <DndContext
        sensors={sensors}
        collisionDetection={closestCenter}
        onDragEnd={(event) =>
          onChange({ ...page, widgets: reorder(page.widgets, event) })
        }
      >
        <SortableContext
          items={page.widgets.map((w) => w.id)}
          strategy={verticalListSortingStrategy}
        >
          <ul className="space-y-1">
            {page.widgets.map((widget) => {
              const label = widgetLabel(widget);
              const selected = widget.id === widgetId;
              return (
                <SortableRow key={widget.id} id={widget.id} label={label}>
                  {(handle) => (
                    <div
                      className={cn(
                        "group flex items-center gap-1 rounded-md border bg-background pr-1",
                        selected
                          ? "border-foreground ring-1 ring-foreground"
                          : "border-border",
                      )}
                    >
                      {handle}
                      <button
                        type="button"
                        onClick={() => onSelect(widget.id)}
                        className="min-w-0 flex-1 py-1.5 text-left"
                      >
                        <span className="block truncate text-[13px] font-medium">
                          {label}
                        </span>
                        <span className="block truncate text-[11px] text-muted-foreground">
                          {catalogEntry(widget.type).source.label}
                          {widget.width === "half" ? " · half width" : ""}
                        </span>
                      </button>
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon-xs"
                        aria-label={`Duplicate ${label}`}
                        disabled={full}
                        onClick={() => onDuplicate(widget)}
                      >
                        <Copy />
                      </Button>
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon-xs"
                        aria-label={`Remove ${label}`}
                        onClick={() => {
                          onChange({
                            ...page,
                            widgets: page.widgets.filter(
                              (w) => w.id !== widget.id,
                            ),
                          });
                          if (selected) onSelect(null);
                        }}
                      >
                        <Trash2 />
                      </Button>
                    </div>
                  )}
                </SortableRow>
              );
            })}
          </ul>
        </SortableContext>
      </DndContext>
      <button
        type="button"
        disabled={full}
        onClick={onAdd}
        className="flex w-full flex-col items-center gap-1 rounded-lg border-2 border-dashed border-border py-4 text-sm text-muted-foreground transition-colors hover:border-foreground hover:text-foreground disabled:opacity-50"
      >
        <span className="grid size-9 place-items-center rounded-full bg-foreground text-background">
          <Plus className="size-5" />
        </span>
        <span className="font-medium text-foreground">Add widget</span>
        <span className="text-xs">
          Search Console · Analytics · AI · Rankings · Text
        </span>
      </button>
    </div>
  );
}
