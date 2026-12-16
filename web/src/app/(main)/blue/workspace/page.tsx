"use client";

import * as React from "react";

import Link from "next/link";

import { ArrowUpRight, BriefcaseBusiness, ClipboardList, Network, RefreshCw, ShieldCheck } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { useActiveLocale } from "@/i18n/locale-store";
import { type BlueCase, blueApi } from "@/lib/blue-api";
import { type BlueAsset, blueAssetsApi } from "@/lib/blue-assets-api";
import { type BlueTask, blueTaskApi } from "@/lib/blue-task-api";

import { BlueCaseStatusBadge, BlueError, BlueLoading, BluePageHeader, blueDate } from "../_components/blue-ui";

const copy = {
  en: {
    title: "Blue Team workspace",
    description: "A case-centered workspace for defensive evidence, tasks, and assets.",
    boundary:
      "This workspace never exposes the Red Team task filesystem. Open evidence through Blue Team cases and assets.",
    cases: "Recent cases",
    tasks: "Recent tasks",
    assets: "Blue assets",
    openAll: "Open all",
    refresh: "Refresh",
    loading: "Loading Blue Team workspace…",
    empty: "No records yet",
    unassigned: "No case",
  },
  ko: {
    title: "블루팀 작업 공간",
    description: "방어 증거·작업·자산을 사건 중심으로 모아 보는 전용 작업 공간입니다.",
    boundary: "이 작업 공간은 레드팀 작업 파일시스템을 노출하지 않습니다. 증거는 블루팀 사건과 자산을 통해 확인합니다.",
    cases: "최근 사건",
    tasks: "최근 작업",
    assets: "블루팀 자산",
    openAll: "전체 보기",
    refresh: "새로고침",
    loading: "블루팀 작업 공간을 불러오는 중…",
    empty: "아직 기록이 없습니다",
    unassigned: "사건 미지정",
  },
  zh: {
    title: "蓝队工作区",
    description: "以案件为中心管理防御证据、任务和资产的专属工作区。",
    boundary: "此工作区不会公开红队任务文件系统。请通过蓝队案件和资产查看证据。",
    cases: "最近案件",
    tasks: "最近任务",
    assets: "蓝队资产",
    openAll: "查看全部",
    refresh: "刷新",
    loading: "正在加载蓝队工作区…",
    empty: "暂无记录",
    unassigned: "未分配案件",
  },
  es: {
    title: "Espacio de trabajo del equipo azul",
    description: "Un espacio centrado en casos para pruebas, tareas y activos defensivos.",
    boundary:
      "Este espacio nunca expone el sistema de archivos de tareas del equipo rojo. Accede a las pruebas desde casos y activos azules.",
    cases: "Casos recientes",
    tasks: "Tareas recientes",
    assets: "Activos azules",
    openAll: "Abrir todo",
    refresh: "Actualizar",
    loading: "Cargando el espacio del equipo azul…",
    empty: "Aún no hay registros",
    unassigned: "Sin caso",
  },
} as const;

export default function BlueWorkspacePage() {
  const locale = useActiveLocale();
  const t = copy[locale] ?? copy.en;
  const [cases, setCases] = React.useState<BlueCase[]>([]);
  const [tasks, setTasks] = React.useState<BlueTask[]>([]);
  const [assets, setAssets] = React.useState<BlueAsset[]>([]);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState("");
  const [reload, setReload] = React.useState(0);

  // biome-ignore lint/correctness/useExhaustiveDependencies: reload is an explicit refetch trigger.
  React.useEffect(() => {
    let active = true;
    setLoading(true);
    setError("");
    Promise.all([
      blueApi.cases({ limit: 6 }),
      blueTaskApi.list({ sort: "updated", order: "desc", limit: 6 }),
      blueAssetsApi.list({ status: "active", limit: 6 }),
    ])
      .then(([caseItems, taskItems, assetItems]) => {
        if (!active) return;
        setCases(caseItems);
        setTasks(taskItems);
        setAssets(assetItems);
      })
      .catch((cause: unknown) => {
        if (active) setError(cause instanceof Error ? cause.message : "Failed to load Blue Team workspace");
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [reload]);

  return (
    <div className="space-y-5 pb-6">
      <BluePageHeader
        title={t.title}
        description={t.description}
        actions={
          <Button size="sm" variant="outline" onClick={() => setReload((value) => value + 1)} disabled={loading}>
            <RefreshCw className={loading ? "animate-spin" : ""} aria-hidden="true" />
            {t.refresh}
          </Button>
        }
      />
      <Card className="border-primary/20 bg-primary/5">
        <CardContent className="flex items-start gap-3 p-4 text-sm text-muted-foreground">
          <ShieldCheck className="mt-0.5 size-5 shrink-0 text-primary" aria-hidden="true" />
          <p className="leading-6">{t.boundary}</p>
        </CardContent>
      </Card>
      {error && <BlueError message={error} retry={() => setReload((value) => value + 1)} retryLabel={t.refresh} />}
      {loading ? (
        <BlueLoading label={t.loading} />
      ) : (
        <div className="grid gap-4 xl:grid-cols-3">
          <WorkspaceCard title={t.cases} href="/blue/cases" openAll={t.openAll} icon={<BriefcaseBusiness />}>
            {cases.length === 0 ? (
              <EmptyLine label={t.empty} />
            ) : (
              cases.map((item) => (
                <Link
                  key={item.id}
                  href={`/blue/cases/detail?id=${item.id}`}
                  className="block space-y-1 px-4 py-3 hover:bg-muted/50"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate font-medium">{item.title}</span>
                    <BlueCaseStatusBadge status={item.status} locale={locale} />
                  </div>
                  <p className="text-xs text-muted-foreground">{blueDate(item.updated_at, locale)}</p>
                </Link>
              ))
            )}
          </WorkspaceCard>
          <WorkspaceCard title={t.tasks} href="/blue/tasks" openAll={t.openAll} icon={<ClipboardList />}>
            {tasks.length === 0 ? (
              <EmptyLine label={t.empty} />
            ) : (
              tasks.map((item) => (
                <Link
                  key={item.id}
                  href={`/blue/tasks/detail?id=${item.id}`}
                  className="block space-y-1 px-4 py-3 hover:bg-muted/50"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate font-medium">{item.title}</span>
                    <Badge variant="secondary">{item.status}</Badge>
                  </div>
                  <p className="text-xs text-muted-foreground">
                    {item.case_id ? `#${item.case_id}` : t.unassigned} · {blueDate(item.updated_at, locale)}
                  </p>
                </Link>
              ))
            )}
          </WorkspaceCard>
          <WorkspaceCard title={t.assets} href="/blue/assets" openAll={t.openAll} icon={<Network />}>
            {assets.length === 0 ? (
              <EmptyLine label={t.empty} />
            ) : (
              assets.map((item) => (
                <Link key={item.id} href="/blue/assets" className="block space-y-1 px-4 py-3 hover:bg-muted/50">
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate font-medium">{item.label || item.identifier}</span>
                    <Badge variant="outline">{item.kind}</Badge>
                  </div>
                  <p className="truncate text-xs text-muted-foreground">{item.identifier}</p>
                </Link>
              ))
            )}
          </WorkspaceCard>
        </div>
      )}
    </div>
  );
}

function WorkspaceCard({
  title,
  href,
  openAll,
  icon,
  children,
}: {
  title: string;
  href: string;
  openAll: string;
  icon: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <Card className="overflow-hidden">
      <CardHeader className="flex-row items-center justify-between space-y-0 pb-3">
        <CardTitle className="flex items-center gap-2 text-base">
          <span className="[&>svg]:size-4" aria-hidden="true">
            {icon}
          </span>
          {title}
        </CardTitle>
        <Button asChild size="sm" variant="ghost">
          <Link href={href}>
            {openAll}
            <ArrowUpRight aria-hidden="true" />
          </Link>
        </Button>
      </CardHeader>
      <CardContent className="divide-y p-0">{children}</CardContent>
    </Card>
  );
}

function EmptyLine({ label }: { label: string }) {
  return <p className="px-4 py-8 text-center text-sm text-muted-foreground">{label}</p>;
}
