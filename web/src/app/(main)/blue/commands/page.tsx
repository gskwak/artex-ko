"use client";

import * as React from "react";

import Link from "next/link";

import { ArrowUpRight, RefreshCw, ShieldCheck } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { useActiveLocale } from "@/i18n/locale-store";
import { type BlueTask, blueTaskApi } from "@/lib/blue-task-api";

import { BlueEmpty, BlueError, BlueLoading, BluePageHeader, blueDate } from "../_components/blue-ui";

const copy = {
  en: {
    title: "Blue Team tool executions",
    description: "Blue Team investigations do not execute shell or network tools.",
    detail:
      "Blue Team chat and case analysis read stored evidence and propose findings. They cannot run commands or perform response actions. Review analysis results in the linked task or case; approved response actions are recorded in Investigation.",
    records: "Defensive analysis executions",
    empty: "No Blue Team analysis has been executed yet.",
    refresh: "Refresh",
    run: "Analysis run",
    case: "Case",
    tasks: "View analysis tasks",
    cases: "View cases",
  },
  ko: {
    title: "블루팀 도구 실행",
    description: "블루팀 조사는 셸 명령이나 네트워크 도구를 실행하지 않습니다.",
    detail:
      "블루팀 대화와 사건 분석은 저장된 증거를 읽고 판단을 제안합니다. 명령을 실행하거나 대응 조치를 직접 수행하지 않습니다. 분석 결과는 연결된 작업 또는 사건에서, 승인된 대응 조치의 기록은 조사에서 확인하세요.",
    records: "방어 분석 실행 기록",
    empty: "아직 실행된 블루팀 분석이 없습니다.",
    refresh: "새로고침",
    run: "분석 실행",
    case: "사건",
    tasks: "분석 작업 보기",
    cases: "사건 보기",
  },
  zh: {
    title: "蓝队工具执行",
    description: "蓝队调查不会执行 Shell 命令或网络工具。",
    detail:
      "蓝队对话和案件分析仅读取已保存的证据并提出判断，无法运行命令或执行响应措施。分析结果可在关联任务或案件中查看；已批准的响应措施记录可在调查中查看。",
    records: "防御分析执行记录",
    empty: "尚无蓝队分析执行记录。",
    refresh: "刷新",
    run: "分析运行",
    case: "案件",
    tasks: "查看分析任务",
    cases: "查看案件",
  },
  es: {
    title: "Ejecuciones de herramientas del equipo azul",
    description: "Las investigaciones del equipo azul no ejecutan comandos ni herramientas de red.",
    detail:
      "El chat y el análisis de casos leen pruebas guardadas y proponen conclusiones. No pueden ejecutar comandos ni llevar a cabo acciones de respuesta. Consulte los resultados en la tarea o el caso vinculado y las acciones aprobadas en Investigación.",
    records: "Ejecuciones de análisis defensivo",
    empty: "Todavía no hay análisis del equipo azul ejecutados.",
    refresh: "Actualizar",
    run: "Ejecución de análisis",
    case: "Caso",
    tasks: "Ver tareas de análisis",
    cases: "Ver casos",
  },
} as const;

export default function BlueCommandsPage() {
  const locale = useActiveLocale();
  const t = copy[locale] ?? copy.en;
  const [records, setRecords] = React.useState<BlueTask[]>([]);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState("");
  const [reload, setReload] = React.useState(0);

  // biome-ignore lint/correctness/useExhaustiveDependencies: reload is an explicit refetch trigger.
  React.useEffect(() => {
    let active = true;
    setLoading(true);
    setError("");
    blueTaskApi
      .list({ sort: "updated", order: "desc", limit: 100 })
      .then((items) => {
        if (active) setRecords(items.filter((item) => item.analysis_run_id));
      })
      .catch((cause: unknown) => {
        if (active) setError(cause instanceof Error ? cause.message : "Failed to load Blue Team executions");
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
      <Card>
        <CardContent className="flex flex-col gap-5 p-6">
          <ShieldCheck className="size-8 text-primary" aria-hidden="true" />
          <p className="max-w-2xl text-muted-foreground text-sm leading-6">{t.detail}</p>
          <div className="flex flex-wrap gap-2">
            <Button asChild size="sm">
              <Link href="/blue/tasks">
                {t.tasks}
                <ArrowUpRight aria-hidden="true" />
              </Link>
            </Button>
            <Button asChild size="sm" variant="outline">
              <Link href="/blue/cases">
                {t.cases}
                <ArrowUpRight aria-hidden="true" />
              </Link>
            </Button>
          </div>
        </CardContent>
      </Card>
      <div className="space-y-3">
        <h2 className="font-semibold text-lg">{t.records}</h2>
        {error && <BlueError message={error} retry={() => setReload((value) => value + 1)} retryLabel={t.refresh} />}
        {loading ? (
          <BlueLoading label={t.refresh} />
        ) : records.length === 0 ? (
          <BlueEmpty message={t.empty} />
        ) : (
          <Card>
            <CardContent className="divide-y p-0">
              {records.map((record) => (
                <Link
                  key={record.id}
                  href={`/blue/tasks/detail?id=${record.id}`}
                  className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 transition-colors hover:bg-muted/50"
                >
                  <div className="min-w-0">
                    <p className="truncate font-medium">{record.title}</p>
                    <p className="text-xs text-muted-foreground">
                      {t.run} #{record.analysis_run_id} · {blueDate(record.updated_at, locale)}
                    </p>
                  </div>
                  <div className="flex items-center gap-2">
                    {record.case_id ? (
                      <Badge variant="outline">
                        {t.case} #{record.case_id}
                      </Badge>
                    ) : null}
                    <Badge variant="secondary">{record.status}</Badge>
                    <ArrowUpRight className="size-4 text-muted-foreground" aria-hidden="true" />
                  </div>
                </Link>
              ))}
            </CardContent>
          </Card>
        )}
      </div>
    </div>
  );
}
