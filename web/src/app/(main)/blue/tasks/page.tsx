"use client";

import * as React from "react";

import Link from "next/link";
import { useRouter } from "next/navigation";

import { ArrowDown, ArrowUp, ArrowUpDown, Eye, Pencil, Play, Plus, RefreshCw, Search, Square, X } from "lucide-react";
import { toast } from "sonner";

import { TablePagination } from "@/components/table-pagination";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Textarea } from "@/components/ui/textarea";
import { useActiveLocale } from "@/i18n/locale-store";
import { type BlueCase, blueApi } from "@/lib/blue-api";
import { type BlueTask, type BlueTaskPriority, type BlueTaskStatus, blueTaskApi } from "@/lib/blue-task-api";
import { blueTaskPriorityLabel, blueTaskStatusLabel, useBlueTaskCopy } from "@/lib/blue-task-copy";

import { BlueError, BlueLoading, blueDate } from "../_components/blue-ui";

const BATCH_SIZE = 50;
const STATUSES: BlueTaskStatus[] = ["open", "in_progress", "completed", "blocked"];
const PRIORITIES: BlueTaskPriority[] = ["low", "medium", "high", "critical"];

type SortField = "id" | "title" | "status" | "priority" | "updated";
type SortDirection = "asc" | "desc";

function SortHead({
  field,
  label,
  activeField,
  direction,
  onSort,
  className,
}: {
  field: SortField;
  label: string;
  activeField: SortField;
  direction: SortDirection;
  onSort: (field: SortField) => void;
  className?: string;
}) {
  const active = field === activeField;
  let ariaSort: React.AriaAttributes["aria-sort"] = "none";
  let icon = <ArrowUpDown className="size-3.5 opacity-40 group-hover/sort:opacity-100" aria-hidden="true" />;
  if (active) {
    ariaSort = direction === "asc" ? "ascending" : "descending";
    icon =
      direction === "asc" ? (
        <ArrowUp className="size-3.5" aria-hidden="true" />
      ) : (
        <ArrowDown className="size-3.5" aria-hidden="true" />
      );
  }
  return (
    <TableHead className={className} aria-sort={ariaSort}>
      <button
        type="button"
        className="group/sort inline-flex w-full items-center gap-1 outline-none focus-visible:underline"
        onClick={() => onSort(field)}
      >
        {label}
        {icon}
      </button>
    </TableHead>
  );
}

function TaskTitleEditor({ task, onRename }: { task: BlueTask; onRename: (task: BlueTask, title: string) => Promise<void> }) {
  const copy = useBlueTaskCopy();
  const [editing, setEditing] = React.useState(false);
  const [title, setTitle] = React.useState(task.title);
  const [saving, setSaving] = React.useState(false);
  const cancelRef = React.useRef(false);

  React.useEffect(() => {
    if (!editing) setTitle(task.title);
  }, [editing, task.title]);

  async function finish() {
    if (cancelRef.current) {
      cancelRef.current = false;
      setTitle(task.title);
      setEditing(false);
      return;
    }
    const next = title.trim();
    if (!next || next === task.title) {
      setTitle(task.title);
      setEditing(false);
      return;
    }
    setSaving(true);
    try {
      await onRename(task, next);
      setEditing(false);
    } catch {
      setTitle(task.title);
      setEditing(false);
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="flex min-w-0 items-center gap-1">
      {editing ? (
        <Input
          value={title}
          maxLength={240}
          autoFocus
          disabled={saving}
          aria-label={`${copy.taskTitle} #${task.id}`}
          className="h-7 min-w-28 max-w-48 px-2 font-medium"
          onFocus={(event) => event.currentTarget.select()}
          onChange={(event) => setTitle(event.target.value)}
          onBlur={() => void finish()}
          onKeyDown={(event) => {
            if (event.key === "Enter") {
              event.preventDefault();
              event.currentTarget.blur();
            } else if (event.key === "Escape") {
              event.preventDefault();
              cancelRef.current = true;
              event.currentTarget.blur();
            }
          }}
        />
      ) : (
        <>
          <Link href={`/blue/tasks/detail?id=${task.id}`} className="block min-w-0 truncate hover:underline" title={task.title}>
            {task.title}
          </Link>
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            className="shrink-0 opacity-100 transition-opacity [@media(hover:hover)]:opacity-0 [@media(hover:hover)]:group-focus-within:opacity-100 [@media(hover:hover)]:group-hover:opacity-100"
            aria-label={`${copy.taskTitle} #${task.id}`}
            title={copy.save}
            disabled={task.status === "in_progress" && Boolean(task.analysis_run_id)}
            onClick={() => setEditing(true)}
          >
            <Pencil />
          </Button>
        </>
      )}
    </div>
  );
}

export default function BlueTasksPage() {
  const router = useRouter();
  const copy = useBlueTaskCopy();
  const locale = useActiveLocale();
  const requestSequence = React.useRef(0);
  const [tasks, setTasks] = React.useState<BlueTask[]>([]);
  const [cases, setCases] = React.useState<BlueCase[]>([]);
  const [loading, setLoading] = React.useState(true);
  const [loadingMore, setLoadingMore] = React.useState(false);
  const [hasMore, setHasMore] = React.useState(false);
  const [error, setError] = React.useState("");
  const [search, setSearch] = React.useState("");
  const [query, setQuery] = React.useState("");
  const [statusFilter, setStatusFilter] = React.useState<BlueTaskStatus | "all">("all");
  const [caseFilter, setCaseFilter] = React.useState("");
  const [sortField, setSortField] = React.useState<SortField>("updated");
  const [sortDirection, setSortDirection] = React.useState<SortDirection>("desc");
  const [page, setPage] = React.useState(1);
  const [pageSize, setPageSize] = React.useState(20);
  const [createOpen, setCreateOpen] = React.useState(false);
  const [creating, setCreating] = React.useState(false);
  const [title, setTitle] = React.useState("");
  const [description, setDescription] = React.useState("");
  const [caseID, setCaseID] = React.useState("");
  const [priority, setPriority] = React.useState<BlueTaskPriority>("medium");
  const [selectedIds, setSelectedIds] = React.useState<Set<number>>(new Set());
  const [batchUpdating, setBatchUpdating] = React.useState(false);
  const [actingID, setActingID] = React.useState<number | null>(null);

  React.useEffect(() => {
    const timer = window.setTimeout(() => setQuery(search.trim()), 250);
    return () => window.clearTimeout(timer);
  }, [search]);

  const taskQuery = React.useCallback(
    (offset: number) => ({
      q: query,
      status: statusFilter === "all" ? undefined : statusFilter,
      case_id:
        caseFilter && Number.isSafeInteger(Number(caseFilter)) && Number(caseFilter) > 0
          ? Number(caseFilter)
          : undefined,
      sort: sortField,
      order: sortDirection,
      limit: BATCH_SIZE + 1,
      offset,
    }),
    [caseFilter, query, sortDirection, sortField, statusFilter],
  );

  const load = React.useCallback(async () => {
    const sequence = ++requestSequence.current;
    setLoading(true);
    setError("");
    try {
      const result = await blueTaskApi.list(taskQuery(0));
      if (sequence !== requestSequence.current) return;
      setTasks(result.slice(0, BATCH_SIZE));
      setHasMore(result.length > BATCH_SIZE);
    } catch (cause) {
      if (sequence !== requestSequence.current) return;
      setError(cause instanceof Error ? cause.message : copy.loadFailed);
    } finally {
      if (sequence === requestSequence.current) setLoading(false);
    }
  }, [copy.loadFailed, taskQuery]);

  React.useEffect(() => {
    setTasks([]);
    setPage(1);
    setSelectedIds(new Set());
    void load();
  }, [load]);

  React.useEffect(() => {
    void blueApi
      .cases({ limit: 100 })
      .then(setCases)
      .catch(() => setCases([]));
  }, []);

  async function loadMore() {
    if (loading || loadingMore || !hasMore) return;
    const sequence = requestSequence.current;
    setLoadingMore(true);
    try {
      const result = await blueTaskApi.list(taskQuery(tasks.length));
      if (sequence !== requestSequence.current) return;
      setTasks((current) => {
        const known = new Set(current.map((task) => task.id));
        return [...current, ...result.slice(0, BATCH_SIZE).filter((task) => !known.has(task.id))];
      });
      setHasMore(result.length > BATCH_SIZE);
    } catch (cause) {
      if (sequence === requestSequence.current) {
        toast.error(cause instanceof Error ? cause.message : copy.loadFailed);
      }
    } finally {
      setLoadingMore(false);
    }
  }

  async function createTask(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!title.trim()) return;
    setCreating(true);
    try {
      const task = await blueTaskApi.create({
        title: title.trim(),
        description: description.trim(),
        priority,
        ...(caseID ? { case_id: Number(caseID) } : {}),
      });
      setCreateOpen(false);
      setTitle("");
      setDescription("");
      setCaseID("");
      setPriority("medium");
      toast.success(copy.created);
      router.push(`/blue/tasks/detail?id=${task.id}`);
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : copy.saveFailed);
    } finally {
      setCreating(false);
    }
  }

  const caseNames = React.useMemo(() => new Map(cases.map((item) => [item.id, item.title])), [cases]);
  const shown = tasks.slice((page - 1) * pageSize, page * pageSize);
  const selectedTasks = tasks.filter((task) => selectedIds.has(task.id));
  const completable = selectedTasks.filter(
    (task) => task.status !== "completed" && !(task.status === "in_progress" && task.analysis_run_id),
  );
  const reopenable = selectedTasks.filter((task) => task.status === "completed");
  const headerChecked = shown.length > 0 && shown.every((task) => selectedIds.has(task.id));

  function toggleSelected(id: number, checked: boolean) {
    setSelectedIds((current) => {
      const next = new Set(current);
      if (checked) next.add(id);
      else next.delete(id);
      return next;
    });
  }

  function toggleSelectedPage(checked: boolean) {
    setSelectedIds((current) => {
      const next = new Set(current);
      for (const task of shown) {
        if (checked) next.add(task.id);
        else next.delete(task.id);
      }
      return next;
    });
  }

  async function updateSelected(status: "open" | "completed", targets: BlueTask[]) {
    if (batchUpdating || targets.length === 0) return;
    setBatchUpdating(true);
    const results = await Promise.allSettled(targets.map((task) => blueTaskApi.update(task.id, { status })));
    const failed = results.filter((result) => result.status === "rejected").length;
    const succeeded = results.length - failed;
    if (succeeded) toast.success(`${copy.saved} (${succeeded})`);
    if (failed) toast.error(`${copy.saveFailed} (${failed})`);
    setSelectedIds(new Set());
    await load();
    setBatchUpdating(false);
  }

  async function renameTask(task: BlueTask, title: string) {
    try {
      const updated = await blueTaskApi.update(task.id, { title });
      setTasks((current) => current.map((item) => (item.id === task.id ? updated : item)));
      toast.success(copy.saved);
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : copy.saveFailed);
      throw cause;
    }
  }

  async function controlTask(task: BlueTask) {
    if (actingID !== null) return;
    const active = task.status === "in_progress" && Boolean(task.analysis_run_id);
    if (!active && !task.case_id) return;
    setActingID(task.id);
    try {
      if (active) {
        await blueTaskApi.stop(task.id);
        toast.success(copy.stopped);
      } else {
        await blueTaskApi.run(task.id);
        toast.success(copy.runQueued);
      }
      await load();
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : active ? copy.stopFailed : copy.runFailed);
    } finally {
      setActingID(null);
    }
  }

  function sortBy(field: SortField) {
    if (field === sortField) {
      setSortDirection((current) => (current === "asc" ? "desc" : "asc"));
    } else {
      setSortField(field);
      setSortDirection(field === "updated" || field === "id" ? "desc" : "asc");
    }
    setPage(1);
  }

  return (
    <div className="space-y-4">
      <h1 className="sr-only">{copy.title}</h1>
      <Card>
        <CardContent className="flex flex-col gap-4 px-0 pt-6">
          <div className="flex flex-wrap items-center gap-2 px-4 lg:px-6">
            <div className="relative w-full sm:max-w-xs">
              <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
              <Input
                aria-label={copy.search}
                placeholder={copy.search}
                className="pr-8 pl-8"
                value={search}
                onChange={(event) => {
                  setSearch(event.target.value);
                  setPage(1);
                }}
              />
              {search && (
                <button
                  type="button"
                  className="absolute top-1/2 right-2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
                  aria-label={copy.clearSearch}
                  onClick={() => {
                    setSearch("");
                    setPage(1);
                  }}
                >
                  <X className="size-4" />
                </button>
              )}
            </div>
            <Select value={statusFilter} onValueChange={(value) => setStatusFilter(value as BlueTaskStatus | "all")}>
              <SelectTrigger className="w-36" aria-label={copy.status}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">{copy.allStatuses}</SelectItem>
                {STATUSES.map((value) => (
                  <SelectItem key={value} value={value}>
                    {blueTaskStatusLabel(value, copy)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Input
              type="number"
              min="1"
              step="1"
              list="blue-task-filter-cases"
              value={caseFilter}
              onChange={(event) => {
                const value = event.target.value;
                if (!value || (/^[1-9]\d*$/.test(value) && Number.isSafeInteger(Number(value)))) setCaseFilter(value);
              }}
              className="w-44"
              aria-label={copy.case}
              placeholder={copy.allCases}
            />
            <datalist id="blue-task-filter-cases">
              {cases.map((item) => (
                <option key={item.id} value={item.id} label={item.title} />
              ))}
            </datalist>
            <span className="text-muted-foreground text-xs tabular-nums">
              {tasks.length}
              {hasMore ? "+" : ""}
            </span>
            {selectedIds.size > 0 && (
              <>
                <span className="text-xs tabular-nums">{copy.selected} {selectedIds.size}</span>
                <Button size="sm" variant="ghost" onClick={() => setSelectedIds(new Set())}>{copy.clearSelection}</Button>
                {completable.length > 0 && (
                  <Button size="sm" variant="outline" disabled={batchUpdating} onClick={() => void updateSelected("completed", completable)}>
                    {copy.completed} ({completable.length})
                  </Button>
                )}
                {reopenable.length > 0 && (
                  <Button size="sm" variant="outline" disabled={batchUpdating} onClick={() => void updateSelected("open", reopenable)}>
                    {copy.open} ({reopenable.length})
                  </Button>
                )}
              </>
            )}
            <div className="ml-auto flex items-center gap-2">
              <Button variant="outline" size="sm" onClick={() => void load()} disabled={loading}>
                <RefreshCw className={loading ? "animate-spin" : ""} />
                {copy.refresh}
              </Button>
              <Sheet open={createOpen} onOpenChange={setCreateOpen}>
                <SheetTrigger asChild>
                  <Button size="sm">
                    <Plus />
                    {copy.createTask}
                  </Button>
                </SheetTrigger>
                <SheetContent className="h-full w-full gap-0 overflow-hidden p-0 data-[side=right]:sm:max-w-xl">
                  <form className="flex min-h-0 flex-1 flex-col" onSubmit={(event) => void createTask(event)}>
                    <SheetHeader className="border-b p-6">
                      <SheetTitle>{copy.createTask}</SheetTitle>
                      <SheetDescription>{copy.createDescription}</SheetDescription>
                    </SheetHeader>
                    <div className="min-h-0 flex-1 space-y-5 overflow-y-auto p-6">
                      <div className="space-y-1.5">
                        <Label htmlFor="blue-task-title">{copy.taskTitle}</Label>
                        <Input
                          id="blue-task-title"
                          value={title}
                          onChange={(event) => setTitle(event.target.value)}
                          maxLength={240}
                          required
                          autoFocus
                        />
                      </div>
                      <div className="space-y-1.5">
                        <Label htmlFor="blue-task-description">{copy.taskDescription}</Label>
                        <Textarea
                          id="blue-task-description"
                          value={description}
                          onChange={(event) => setDescription(event.target.value)}
                          rows={6}
                        />
                      </div>
                      <div className="grid gap-4 sm:grid-cols-2">
                        <div className="space-y-1.5">
                          <Label htmlFor="blue-task-case">{copy.case}</Label>
                          <Input
                            id="blue-task-case"
                            type="number"
                            min="1"
                            step="1"
                            list="blue-task-create-cases"
                            value={caseID}
                            onChange={(event) => {
                              const value = event.target.value;
                              if (!value || (/^[1-9]\d*$/.test(value) && Number.isSafeInteger(Number(value))))
                                setCaseID(value);
                            }}
                            placeholder={copy.noCase}
                          />
                          <datalist id="blue-task-create-cases">
                            {cases.map((item) => (
                              <option key={item.id} value={item.id} label={item.title} />
                            ))}
                          </datalist>
                        </div>
                        <div className="space-y-1.5">
                          <Label htmlFor="blue-task-priority">{copy.priority}</Label>
                          <Select value={priority} onValueChange={(value) => setPriority(value as BlueTaskPriority)}>
                            <SelectTrigger id="blue-task-priority" className="w-full">
                              <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                              {PRIORITIES.map((value) => (
                                <SelectItem key={value} value={value}>
                                  {blueTaskPriorityLabel(value, copy)}
                                </SelectItem>
                              ))}
                            </SelectContent>
                          </Select>
                        </div>
                      </div>
                    </div>
                    <SheetFooter className="mt-0 flex-row justify-end border-t p-4">
                      <SheetClose asChild>
                        <Button type="button" variant="outline" disabled={creating}>
                          {copy.cancel}
                        </Button>
                      </SheetClose>
                      <Button type="submit" disabled={creating || !title.trim()}>
                        {creating ? copy.creating : copy.create}
                      </Button>
                    </SheetFooter>
                  </form>
                </SheetContent>
              </Sheet>
            </div>
          </div>

          {error && (
            <div className="px-4 lg:px-6">
              <BlueError message={error} retry={() => void load()} retryLabel={copy.refresh} />
            </div>
          )}
          {loading && tasks.length === 0 ? <BlueLoading label={copy.loading} /> : null}
          {!loading && tasks.length === 0 ? (
            <div className="mx-4 flex items-center justify-center rounded-lg border border-dashed py-20 text-muted-foreground text-sm lg:mx-6">
              {tasks.length === 0 && !query && statusFilter === "all" && !caseFilter ? copy.noTasks : copy.noMatch}
            </div>
          ) : null}
          {tasks.length > 0 && (
            <Table className="**:data-[slot='table-cell']:px-4 **:data-[slot='table-head']:px-4">
              <TableHeader className="[&_tr]:border-t">
                <TableRow>
                  <TableHead className="w-10">
                    <Checkbox checked={headerChecked} onCheckedChange={(checked) => toggleSelectedPage(checked === true)} aria-label={copy.selectPage} />
                  </TableHead>
                  <SortHead field="id" label="ID" activeField={sortField} direction={sortDirection} onSort={sortBy} />
                  <SortHead
                    field="title"
                    label={copy.taskTitle}
                    activeField={sortField}
                    direction={sortDirection}
                    onSort={sortBy}
                  />
                  <TableHead>{copy.taskDescription}</TableHead>
                  <TableHead>{copy.case}</TableHead>
                  <SortHead
                    field="status"
                    label={copy.status}
                    activeField={sortField}
                    direction={sortDirection}
                    onSort={sortBy}
                  />
                  <SortHead
                    field="priority"
                    label={copy.priority}
                    activeField={sortField}
                    direction={sortDirection}
                    onSort={sortBy}
                  />
                  <SortHead
                    field="updated"
                    label={copy.updated}
                    activeField={sortField}
                    direction={sortDirection}
                    onSort={sortBy}
                  />
                  <TableHead className="text-right">{copy.actions}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {shown.map((task) => (
                  <TableRow key={task.id} className="group border-border/60" data-state={selectedIds.has(task.id) ? "selected" : undefined}>
                    <TableCell>
                      <Checkbox checked={selectedIds.has(task.id)} onCheckedChange={(checked) => toggleSelected(task.id, checked === true)} aria-label={`${copy.selectTask} #${task.id}`} />
                    </TableCell>
                    <TableCell><code className="rounded bg-muted px-1.5 py-0.5 font-mono text-xs">{task.id}</code></TableCell>
                    <TableCell className="max-w-52 font-medium">
                      <TaskTitleEditor task={task} onRename={renameTask} />
                    </TableCell>
                    <TableCell
                      className="max-w-64 truncate text-muted-foreground"
                      title={task.description || task.result}
                    >
                      {task.description || task.result || "—"}
                    </TableCell>
                    <TableCell className="max-w-52 truncate">
                      {task.case_id ? `#${task.case_id} ${caseNames.get(task.case_id) ?? ""}` : copy.noCase}
                    </TableCell>
                    <TableCell>
                      <Badge variant={task.status === "blocked" ? "destructive" : "secondary"}>
                        {blueTaskStatusLabel(task.status, copy)}
                      </Badge>
                    </TableCell>
                    <TableCell>
                      <Badge variant="outline">{blueTaskPriorityLabel(task.priority, copy)}</Badge>
                    </TableCell>
                    <TableCell className="text-muted-foreground text-xs">{blueDate(task.updated_at, locale)}</TableCell>
                    <TableCell className="sticky right-0 z-10 bg-card text-right shadow-[-1px_0_0_0_hsl(var(--border))] group-hover:bg-muted/50">
                      <div className="flex items-center justify-end gap-0.5">
                        <Button asChild variant="ghost" size="icon" aria-label={`${copy.taskTitle} #${task.id}`} title={copy.taskTitle}>
                          <Link href={`/blue/tasks/detail?id=${task.id}`}><Eye /></Link>
                        </Button>
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon"
                          aria-label={task.status === "in_progress" && task.analysis_run_id ? copy.stop : copy.run}
                          title={task.status === "in_progress" && task.analysis_run_id ? copy.stop : task.case_id ? copy.run : copy.runNeedsCase}
                          disabled={actingID !== null || (!task.case_id && !(task.status === "in_progress" && task.analysis_run_id))}
                          onClick={() => void controlTask(task)}
                        >
                          {task.status === "in_progress" && task.analysis_run_id ? <Square /> : <Play />}
                        </Button>
                      </div>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
          <TablePagination
            page={page}
            pageSize={pageSize}
            total={tasks.length}
            onPageChange={setPage}
            onPageSizeChange={(value) => {
              setPageSize(value);
              setPage(1);
            }}
          />
          {hasMore && (
            <div className="flex justify-center border-t px-4 py-3">
              <Button variant="outline" onClick={() => void loadMore()} disabled={loading || loadingMore}>
                {loadingMore ? copy.loadingMore : copy.loadMore}
              </Button>
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
