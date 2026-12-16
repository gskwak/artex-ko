"use client";

import * as React from "react";

import { BarChart3Icon, ChevronLeftIcon, ChevronRightIcon, Loader2Icon, SearchIcon, TerminalIcon } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useActiveLocale } from "@/i18n/locale-store";
import { type BlueTask, blueTaskApi } from "@/lib/blue-task-api";
import { cn } from "@/lib/utils";

const PAGE_SIZES = [25, 50, 100];

const copy = {
  en: {
    title: "Tool executions",
    search: "Search executions",
    caseID: "Case ID",
    stats: "Statistics",
    statsTitle: "Execution statistics",
    statsDesc: "Blue Team analysis runs only. Shell and network tools are not available.",
    time: "Time",
    task: "Task",
    case: "Case",
    run: "Analysis run",
    input: "Analysis request",
    status: "Status",
    empty: "No Blue Team analysis executions",
    detail: "Execution detail",
    output: "Analysis result",
    noOutput: "No result has been recorded.",
    perPage: "/ page",
  },
  ko: {
    title: "도구 실행",
    search: "실행 기록 검색",
    caseID: "사건 ID",
    stats: "통계",
    statsTitle: "실행 통계",
    statsDesc: "블루팀 방어 분석 실행만 집계합니다. 셸·네트워크 도구는 제공하지 않습니다.",
    time: "시간",
    task: "작업",
    case: "사건",
    run: "분석 실행",
    input: "분석 요청",
    status: "상태",
    empty: "블루팀 분석 실행 기록이 없습니다",
    detail: "실행 상세",
    output: "분석 결과",
    noOutput: "기록된 결과가 없습니다.",
    perPage: "개/쪽",
  },
  zh: {
    title: "工具执行",
    search: "搜索执行记录",
    caseID: "案件 ID",
    stats: "统计",
    statsTitle: "执行统计",
    statsDesc: "仅统计蓝队分析运行，不提供 Shell 或网络工具。",
    time: "时间",
    task: "任务",
    case: "案件",
    run: "分析运行",
    input: "分析请求",
    status: "状态",
    empty: "没有蓝队分析执行记录",
    detail: "执行详情",
    output: "分析结果",
    noOutput: "尚无结果。",
    perPage: "/ 页",
  },
  es: {
    title: "Ejecuciones de herramientas",
    search: "Buscar ejecuciones",
    caseID: "ID de caso",
    stats: "Estadísticas",
    statsTitle: "Estadísticas de ejecución",
    statsDesc: "Solo incluye análisis del equipo azul; no hay herramientas de shell o red.",
    time: "Hora",
    task: "Tarea",
    case: "Caso",
    run: "Ejecución",
    input: "Solicitud de análisis",
    status: "Estado",
    empty: "No hay ejecuciones de análisis",
    detail: "Detalle de ejecución",
    output: "Resultado del análisis",
    noOutput: "No hay resultado registrado.",
    perPage: "/ página",
  },
} as const;

function fmtTime(value: string, locale: string) {
  return new Date(value).toLocaleString(locale === "ko" ? "ko-KR" : "en-US", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
}

function preview(value: string, max = 80) {
  const first = value.split("\n")[0] || "—";
  return first.length > max ? `${first.slice(0, max)}…` : first;
}

export default function BlueCommandsPage() {
  const locale = useActiveLocale();
  const t = copy[locale] ?? copy.en;
  const [page, setPage] = React.useState(0);
  const [size, setSize] = React.useState(50);
  const [query, setQuery] = React.useState("");
  const [queryQ, setQueryQ] = React.useState("");
  const [caseFilter, setCaseFilter] = React.useState("");
  const [records, setRecords] = React.useState<BlueTask[]>([]);
  const [loading, setLoading] = React.useState(true);
  const [selected, setSelected] = React.useState<BlueTask | null>(null);
  const [statsOpen, setStatsOpen] = React.useState(false);

  React.useEffect(() => {
    const timer = window.setTimeout(() => setQueryQ(query.trim()), 300);
    return () => window.clearTimeout(timer);
  }, [query]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: every filter change intentionally resets pagination.
  React.useEffect(() => setPage(0), [queryQ, caseFilter, size]);

  React.useEffect(() => {
    let active = true;
    setLoading(true);
    blueTaskApi
      .list({
        q: queryQ || undefined,
        case_id: caseFilter ? Number(caseFilter) : undefined,
        sort: "updated",
        order: "desc",
        limit: 200,
      })
      .then((items) => {
        if (active) setRecords(items.filter((item) => item.analysis_run_id));
      })
      .catch(() => {
        if (active) setRecords([]);
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [queryQ, caseFilter]);

  const total = records.length;
  const pageRecords = records.slice(page * size, (page + 1) * size);
  const totalPages = Math.max(1, Math.ceil(total / size));
  const rangeStart = total === 0 ? 0 : page * size + 1;
  const rangeEnd = page * size + pageRecords.length;
  const statusCounts = React.useMemo(() => {
    const counts: Record<string, number> = {};
    for (const item of records) counts[item.status] = (counts[item.status] ?? 0) + 1;
    return Object.entries(counts);
  }, [records]);

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-4">
      <div className="flex items-center justify-between gap-4">
        <div className="flex items-center gap-2">
          <TerminalIcon className="h-5 w-5 text-muted-foreground" />
          <h1 className="text-xl font-semibold tracking-tight">{t.title}</h1>
          <Badge variant="secondary">{total}</Badge>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <div className="relative max-w-sm flex-1">
          <SearchIcon className="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            className="h-8 pl-8"
            placeholder={t.search}
            value={query}
            onChange={(event) => setQuery(event.target.value)}
          />
        </div>
        <Input
          className="h-8 w-28"
          placeholder={t.caseID}
          value={caseFilter}
          onChange={(event) => setCaseFilter(event.target.value.replace(/\D/g, ""))}
        />
        <Select value={String(size)} onValueChange={(value) => setSize(Number(value))}>
          <SelectTrigger size="sm" className="w-28">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {PAGE_SIZES.map((value) => (
              <SelectItem key={value} value={String(value)}>
                {value}
                {t.perPage}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Button variant="outline" size="sm" className="h-8" onClick={() => setStatsOpen(true)}>
          <BarChart3Icon className="size-4" />
          {t.stats}
        </Button>
        <div className="ml-auto flex items-center gap-2 text-xs text-muted-foreground">
          <span className="tabular-nums">
            {rangeStart}–{rangeEnd} / {total}
          </span>
          <Button
            variant="outline"
            size="icon"
            className="size-8"
            disabled={page <= 0}
            onClick={() => setPage((value) => Math.max(0, value - 1))}
          >
            <ChevronLeftIcon />
          </Button>
          <span className="tabular-nums">
            {page + 1} / {totalPages}
          </span>
          <Button
            variant="outline"
            size="icon"
            className="size-8"
            disabled={page + 1 >= totalPages}
            onClick={() => setPage((value) => Math.min(totalPages - 1, value + 1))}
          >
            <ChevronRightIcon />
          </Button>
        </div>
      </div>

      <div className="flex h-[calc(100vh-13rem)] min-h-0 flex-col">
        <Card className="flex min-h-0 flex-1 flex-col overflow-hidden py-0">
          <div className="min-h-0 flex-1 overflow-auto">
            <Table>
              <TableHeader className="sticky top-0 z-10 bg-card">
                <TableRow>
                  <TableHead className="w-[130px]">{t.time}</TableHead>
                  <TableHead className="w-[70px]">{t.task}</TableHead>
                  <TableHead className="w-[80px]">{t.case}</TableHead>
                  <TableHead className="w-[110px]">{t.run}</TableHead>
                  <TableHead>{t.input}</TableHead>
                  <TableHead className="w-[100px]">{t.status}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {loading && records.length === 0 ? (
                  <TableRow>
                    <TableCell colSpan={6} className="py-12 text-center">
                      <Loader2Icon className="mx-auto h-5 w-5 animate-spin text-muted-foreground" />
                    </TableCell>
                  </TableRow>
                ) : null}
                {!loading && pageRecords.length === 0 ? (
                  <TableRow>
                    <TableCell colSpan={6} className="py-12 text-center text-sm text-muted-foreground">
                      {t.empty}
                    </TableCell>
                  </TableRow>
                ) : null}
                {pageRecords.map((record) => (
                  <TableRow
                    key={record.id}
                    className={cn("cursor-pointer", selected?.id === record.id && "bg-accent hover:bg-accent")}
                    onClick={() => setSelected(record)}
                  >
                    <TableCell className="text-xs text-muted-foreground tabular-nums">
                      {fmtTime(record.updated_at, locale)}
                    </TableCell>
                    <TableCell className="font-mono text-xs text-muted-foreground">#{record.id}</TableCell>
                    <TableCell>{record.case_id ? <Badge variant="outline">#{record.case_id}</Badge> : "—"}</TableCell>
                    <TableCell>
                      <Badge variant="secondary" className="font-mono text-xs">
                        #{record.analysis_run_id}
                      </Badge>
                    </TableCell>
                    <TableCell className="max-w-0">
                      <code className="block truncate font-mono text-xs">
                        {preview(record.description || record.title)}
                      </code>
                    </TableCell>
                    <TableCell>
                      <Badge variant={record.status === "blocked" ? "destructive" : "secondary"}>{record.status}</Badge>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        </Card>
      </div>

      <Dialog open={statsOpen} onOpenChange={setStatsOpen}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>{t.statsTitle}</DialogTitle>
            <DialogDescription>{t.statsDesc}</DialogDescription>
          </DialogHeader>
          <div className="space-y-2">
            {statusCounts.map(([status, count]) => (
              <div key={status} className="flex items-center justify-between rounded-md border p-3">
                <Badge variant="secondary">{status}</Badge>
                <span className="font-semibold tabular-nums">{count}</span>
              </div>
            ))}
          </div>
        </DialogContent>
      </Dialog>

      <Sheet open={selected !== null} onOpenChange={(open) => !open && setSelected(null)}>
        <SheetContent className="w-full! max-w-none! gap-0 p-0 sm:w-[46rem]! sm:max-w-[46rem]!">
          {selected ? (
            <>
              <SheetHeader className="border-b px-5 py-4">
                <SheetTitle className="pr-8">{t.detail}</SheetTitle>
                <SheetDescription>{fmtTime(selected.updated_at, locale)}</SheetDescription>
                <div className="flex flex-wrap items-center gap-2 pt-2">
                  <Badge variant="outline">#{selected.id}</Badge>
                  {selected.case_id ? (
                    <Badge variant="outline">
                      {t.case} #{selected.case_id}
                    </Badge>
                  ) : null}
                  <Badge variant="secondary">
                    {t.run} #{selected.analysis_run_id}
                  </Badge>
                  <Badge variant="secondary">{selected.status}</Badge>
                </div>
              </SheetHeader>
              <div className="grid min-h-0 flex-1 grid-rows-2 divide-y">
                <div className="flex min-h-0 min-w-0 flex-col">
                  <div className="border-b px-5 py-2 text-xs font-medium text-muted-foreground">{t.input}</div>
                  <div className="min-h-0 flex-1 overflow-auto">
                    <pre className="p-5 font-mono text-xs break-all whitespace-pre-wrap">
                      {selected.description || selected.title}
                    </pre>
                  </div>
                </div>
                <div className="flex min-h-0 min-w-0 flex-col">
                  <div className="border-b px-5 py-2 text-xs font-medium text-muted-foreground">{t.output}</div>
                  <div className="min-h-0 flex-1 overflow-auto">
                    <pre className="p-5 font-mono text-xs break-all whitespace-pre-wrap">
                      {selected.result || t.noOutput}
                    </pre>
                  </div>
                </div>
              </div>
            </>
          ) : null}
        </SheetContent>
      </Sheet>
    </div>
  );
}
