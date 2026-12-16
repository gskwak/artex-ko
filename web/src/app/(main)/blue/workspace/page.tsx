"use client";

import * as React from "react";

import Link from "next/link";

import { ExternalLinkIcon, FileIcon, FolderIcon, HardDriveIcon, RefreshCwIcon } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useActiveLocale } from "@/i18n/locale-store";
import { type BlueCase, blueApi } from "@/lib/blue-api";
import { type BlueAsset, blueAssetsApi } from "@/lib/blue-assets-api";
import { type BlueTask, blueTaskApi } from "@/lib/blue-task-api";
import { cn } from "@/lib/utils";

type Folder = "" | "cases" | "tasks" | "assets";

const copy = {
  en: {
    root: "Blue workspace",
    cases: "Cases",
    tasks: "Tasks",
    assets: "Assets",
    name: "Name",
    type: "Type / status",
    updated: "Modified",
    actions: "Actions",
    loading: "Loading…",
    empty: "This folder is empty",
    open: "Open",
    case: "Case evidence",
    task: "Analysis task",
    asset: "Defensive asset",
  },
  ko: {
    root: "블루팀 작업 공간",
    cases: "사건",
    tasks: "작업",
    assets: "자산",
    name: "이름",
    type: "종류 / 상태",
    updated: "수정 시각",
    actions: "작업",
    loading: "불러오는 중…",
    empty: "이 폴더가 비어 있습니다",
    open: "열기",
    case: "사건 증거",
    task: "분석 작업",
    asset: "방어 자산",
  },
  zh: {
    root: "蓝队工作区",
    cases: "案件",
    tasks: "任务",
    assets: "资产",
    name: "名称",
    type: "类型 / 状态",
    updated: "修改时间",
    actions: "操作",
    loading: "加载中…",
    empty: "此文件夹为空",
    open: "打开",
    case: "案件证据",
    task: "分析任务",
    asset: "防御资产",
  },
  es: {
    root: "Espacio azul",
    cases: "Casos",
    tasks: "Tareas",
    assets: "Activos",
    name: "Nombre",
    type: "Tipo / estado",
    updated: "Modificado",
    actions: "Acciones",
    loading: "Cargando…",
    empty: "Esta carpeta está vacía",
    open: "Abrir",
    case: "Pruebas del caso",
    task: "Tarea de análisis",
    asset: "Activo defensivo",
  },
} as const;

function fmtTime(value: string, locale: string) {
  return new Date(value).toLocaleString(locale === "ko" ? "ko-KR" : "en-US", {
    year: "2-digit",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export default function BlueWorkspacePage() {
  const locale = useActiveLocale();
  const t = copy[locale] ?? copy.en;
  const [folder, setFolder] = React.useState<Folder>("");
  const [cases, setCases] = React.useState<BlueCase[]>([]);
  const [tasks, setTasks] = React.useState<BlueTask[]>([]);
  const [assets, setAssets] = React.useState<BlueAsset[]>([]);
  const [loading, setLoading] = React.useState(true);
  const [reload, setReload] = React.useState(0);

  // biome-ignore lint/correctness/useExhaustiveDependencies: reload is an explicit refresh trigger.
  React.useEffect(() => {
    let active = true;
    setLoading(true);
    Promise.all([
      blueApi.cases({ limit: 100 }),
      blueTaskApi.list({ sort: "updated", order: "desc", limit: 100 }),
      blueAssetsApi.list({ limit: 100 }),
    ])
      .then(([caseItems, taskItems, assetItems]) => {
        if (!active) return;
        setCases(caseItems);
        setTasks(taskItems);
        setAssets(assetItems);
      })
      .catch(() => {
        if (!active) return;
        setCases([]);
        setTasks([]);
        setAssets([]);
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [reload]);

  const folders = [
    { id: "cases" as const, label: t.cases, count: cases.length },
    { id: "tasks" as const, label: t.tasks, count: tasks.length },
    { id: "assets" as const, label: t.assets, count: assets.length },
  ];
  const countsByFolder: Record<Folder, number> = {
    "": folders.length,
    cases: cases.length,
    tasks: tasks.length,
    assets: assets.length,
  };
  const rowCount = countsByFolder[folder];

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex min-w-0 items-center gap-1 text-sm">
          <HardDriveIcon className="mr-1 size-4 shrink-0 text-muted-foreground" />
          <button
            type="button"
            onClick={() => setFolder("")}
            className={cn(
              "max-w-[160px] truncate rounded px-1.5 py-0.5 hover:bg-accent",
              folder === "" ? "font-medium text-foreground" : "text-muted-foreground",
            )}
          >
            {t.root}
          </button>
          {folder ? (
            <>
              <span className="text-muted-foreground">/</span>
              <button
                type="button"
                className="max-w-[160px] truncate rounded px-1.5 py-0.5 font-medium text-foreground"
              >
                {t[folder]}
              </button>
            </>
          ) : null}
        </div>
        <Button
          variant="ghost"
          size="icon"
          className="size-8"
          onClick={() => setReload((value) => value + 1)}
          title="Refresh"
        >
          <RefreshCwIcon className={cn("size-4", loading && "animate-spin")} />
        </Button>
      </div>

      <Card>
        <CardContent className="p-0">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t.name}</TableHead>
                <TableHead className="w-44">{t.type}</TableHead>
                <TableHead className="w-40">{t.updated}</TableHead>
                <TableHead className="w-24 text-right">{t.actions}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {loading ? (
                <TableRow>
                  <TableCell colSpan={4} className="py-10 text-center text-sm text-muted-foreground">
                    {t.loading}
                  </TableCell>
                </TableRow>
              ) : null}
              {!loading && rowCount === 0 ? (
                <TableRow>
                  <TableCell colSpan={4} className="py-10 text-center text-sm text-muted-foreground">
                    {t.empty}
                  </TableCell>
                </TableRow>
              ) : null}
              {!loading && folder === ""
                ? folders.map((item) => (
                    <TableRow key={item.id} className="cursor-pointer" onClick={() => setFolder(item.id)}>
                      <TableCell>
                        <button type="button" className="flex items-center gap-2 text-left hover:underline">
                          <FolderIcon className="size-4 shrink-0 text-blue-500" />
                          <span className="font-mono text-sm">{item.label}</span>
                        </button>
                      </TableCell>
                      <TableCell>
                        <Badge variant="secondary">{item.count}</Badge>
                      </TableCell>
                      <TableCell className="text-xs text-muted-foreground">—</TableCell>
                      <TableCell />
                    </TableRow>
                  ))
                : null}
              {!loading && folder === "cases"
                ? cases.map((item) => (
                    <EntityRow
                      key={item.id}
                      name={item.title}
                      type={`${t.case} · ${item.status}`}
                      updated={item.updated_at}
                      href={`/blue/cases/detail?id=${item.id}`}
                      locale={locale}
                      open={t.open}
                    />
                  ))
                : null}
              {!loading && folder === "tasks"
                ? tasks.map((item) => (
                    <EntityRow
                      key={item.id}
                      name={item.title}
                      type={`${t.task} · ${item.status}`}
                      updated={item.updated_at}
                      href={`/blue/tasks/detail?id=${item.id}`}
                      locale={locale}
                      open={t.open}
                    />
                  ))
                : null}
              {!loading && folder === "assets"
                ? assets.map((item) => (
                    <EntityRow
                      key={item.id}
                      name={item.label || item.identifier}
                      type={`${t.asset} · ${item.kind}`}
                      updated={item.updated_at}
                      href={`/blue/assets?asset=${item.id}`}
                      locale={locale}
                      open={t.open}
                    />
                  ))
                : null}
            </TableBody>
          </Table>
        </CardContent>
      </Card>
    </div>
  );
}

function EntityRow({
  name,
  type,
  updated,
  href,
  locale,
  open,
}: {
  name: string;
  type: string;
  updated: string;
  href: string;
  locale: string;
  open: string;
}) {
  return (
    <TableRow>
      <TableCell>
        <Link href={href} className="flex items-center gap-2 text-left hover:underline">
          <FileIcon className="size-4 shrink-0 text-muted-foreground" />
          <span className="truncate font-mono text-sm">{name}</span>
        </Link>
      </TableCell>
      <TableCell>
        <Badge variant="outline">{type}</Badge>
      </TableCell>
      <TableCell className="text-xs text-muted-foreground">{fmtTime(updated, locale)}</TableCell>
      <TableCell className="text-right">
        <Button asChild variant="ghost" size="icon" className="size-7" title={open}>
          <Link href={href}>
            <ExternalLinkIcon className="size-3.5" />
          </Link>
        </Button>
      </TableCell>
    </TableRow>
  );
}
