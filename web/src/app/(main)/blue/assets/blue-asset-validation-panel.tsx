"use client";

import * as React from "react";

import { Bot, CheckCircle2, RefreshCw, ShieldAlert, XCircle } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  type BlueAsset,
  type BlueValidationDetail,
  type BlueValidationRun,
  blueAssetsApi,
} from "@/lib/blue-assets-api";

const labels = {
  en: {
    title: "CTEM validation",
    description:
      "Compare Red Team attack intents with alerts attributed to this asset, then record a baseline or retest.",
    task: "Red Team task ID",
    baseline: "Baseline (optional for a retest)",
    none: "No baseline",
    create: "Calculate coverage",
    creating: "Calculating…",
    empty: "No validation runs yet.",
    coverage: "detected",
    improved: "change",
    missed: "Missed attack steps",
    allDetected: "Every snapshotted attack step had an alert.",
    suggest: "Generate drafts from gaps",
    suggesting: "Generating…",
    saved: "Validation coverage was recorded.",
    suggested: "Rule and filter drafts were generated from the missed steps.",
    failed: "Could not process validation.",
  },
  ko: {
    title: "CTEM 검증",
    description: "레드팀 공격 인텐트와 이 자산의 경보를 맞춰 기준선 또는 재검증 탐지율을 기록합니다.",
    task: "레드팀 작업 ID",
    baseline: "비교 기준선(재검증 시 선택)",
    none: "기준선 없음",
    create: "커버리지 계산",
    creating: "계산 중…",
    empty: "아직 검증 실행이 없습니다.",
    coverage: "탐지",
    improved: "변화",
    missed: "탐지하지 못한 공격 단계",
    allDetected: "스냅샷한 모든 공격 단계에서 경보가 발생했습니다.",
    suggest: "미탐지 단계에서 초안 생성",
    suggesting: "생성 중…",
    saved: "검증 커버리지를 기록했습니다.",
    suggested: "미탐지 단계를 입력으로 룰·필터 초안을 생성했습니다.",
    failed: "검증을 처리하지 못했습니다.",
  },
  zh: {
    title: "CTEM 验证",
    description: "将红队攻击意图与此资产的告警对应，并记录基线或复测覆盖率。",
    task: "红队任务 ID",
    baseline: "基线（复测时可选）",
    none: "无基线",
    create: "计算覆盖率",
    creating: "计算中…",
    empty: "尚无验证运行。",
    coverage: "已检测",
    improved: "变化",
    missed: "未检测的攻击步骤",
    allDetected: "所有快照攻击步骤都产生了告警。",
    suggest: "根据缺口生成草稿",
    suggesting: "生成中…",
    saved: "已记录验证覆盖率。",
    suggested: "已根据未检测步骤生成规则和过滤器草稿。",
    failed: "无法处理验证。",
  },
  es: {
    title: "Validación CTEM",
    description:
      "Compare las intenciones de ataque del equipo rojo con las alertas del activo y registre una línea base o repetición.",
    task: "ID de tarea del equipo rojo",
    baseline: "Línea base (opcional para repetición)",
    none: "Sin línea base",
    create: "Calcular cobertura",
    creating: "Calculando…",
    empty: "Aún no hay validaciones.",
    coverage: "detectados",
    improved: "cambio",
    missed: "Pasos de ataque no detectados",
    allDetected: "Todos los pasos capturados produjeron una alerta.",
    suggest: "Generar borradores desde las brechas",
    suggesting: "Generando…",
    saved: "Se registró la cobertura de validación.",
    suggested: "Se generaron borradores desde los pasos no detectados.",
    failed: "No se pudo procesar la validación.",
  },
} as const;

type Locale = keyof typeof labels;

function percent(detected: number, total: number): number {
  return total > 0 ? Math.round((detected / total) * 100) : 0;
}

export function BlueAssetValidationPanel({ asset, locale }: { asset: BlueAsset; locale: Locale }) {
  const t = labels[locale];
  const [runs, setRuns] = React.useState<BlueValidationRun[]>([]);
  const [taskID, setTaskID] = React.useState("");
  const [baselineID, setBaselineID] = React.useState("");
  const [selected, setSelected] = React.useState<BlueValidationDetail | null>(null);
  const [loading, setLoading] = React.useState(false);
  const [creating, setCreating] = React.useState(false);
  const [suggesting, setSuggesting] = React.useState(false);

  const load = React.useCallback(async () => {
    setLoading(true);
    try {
      setRuns(await blueAssetsApi.validations(asset.id));
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : t.failed);
    } finally {
      setLoading(false);
    }
  }, [asset.id, t.failed]);

  React.useEffect(() => {
    setSelected(null);
    void load();
  }, [load]);

  async function create() {
    const redTaskID = Number(taskID);
    const baselineRunID = baselineID ? Number(baselineID) : undefined;
    if (!Number.isSafeInteger(redTaskID) || redTaskID <= 0) return;
    setCreating(true);
    try {
      const detail = await blueAssetsApi.createValidation(asset.id, {
        red_task_id: redTaskID,
        ...(baselineRunID ? { baseline_run_id: baselineRunID } : {}),
      });
      setSelected(detail);
      await load();
      toast.success(t.saved);
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : t.failed);
    } finally {
      setCreating(false);
    }
  }

  async function select(run: BlueValidationRun) {
    try {
      setSelected(await blueAssetsApi.validation(run.id));
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : t.failed);
    }
  }

  async function suggest() {
    if (!selected) return;
    setSuggesting(true);
    try {
      await blueAssetsApi.generateSuggestions(asset.id, selected.run.id);
      toast.success(t.suggested);
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : t.failed);
    } finally {
      setSuggesting(false);
    }
  }

  const missed = selected?.steps.filter((step) => !step.detected) ?? [];

  return (
    <section className="space-y-3 border-t pt-4">
      <div className="flex items-start justify-between gap-2">
        <div>
          <h2 className="font-semibold">{t.title}</h2>
          <p className="mt-1 text-muted-foreground text-xs">{t.description}</p>
        </div>
        <Button size="icon-sm" variant="ghost" aria-label="Refresh validation runs" onClick={() => void load()}>
          <RefreshCw className={loading ? "animate-spin" : ""} />
        </Button>
      </div>
      <div className="grid gap-2 sm:grid-cols-2">
        <div className="space-y-1">
          <Label htmlFor="blue-validation-task">{t.task}</Label>
          <Input
            id="blue-validation-task"
            inputMode="numeric"
            value={taskID}
            onChange={(event) => setTaskID(event.target.value)}
          />
        </div>
        <div className="space-y-1">
          <Label htmlFor="blue-validation-baseline">{t.baseline}</Label>
          <select
            id="blue-validation-baseline"
            className="h-9 w-full rounded-md border border-input bg-background px-3 text-sm"
            value={baselineID}
            onChange={(event) => setBaselineID(event.target.value)}
          >
            <option value="">{t.none}</option>
            {runs.map((run) => (
              <option key={run.id} value={run.id}>
                #{run.id} · task #{run.red_task_id} · {run.detected_steps}/{run.total_steps}
              </option>
            ))}
          </select>
        </div>
      </div>
      <Button
        size="sm"
        variant="outline"
        disabled={creating || asset.status !== "active" || !taskID}
        onClick={() => void create()}
      >
        <ShieldAlert /> {creating ? t.creating : t.create}
      </Button>
      {runs.length === 0 ? (
        <p className="text-muted-foreground text-xs">{t.empty}</p>
      ) : (
        <div className="flex flex-wrap gap-2">
          {runs.map((run) => {
            const current = percent(run.detected_steps, run.total_steps);
            const baseline = percent(run.baseline_detected_steps ?? 0, run.baseline_total_steps ?? 0);
            return (
              <Button
                key={run.id}
                size="sm"
                variant={selected?.run.id === run.id ? "secondary" : "outline"}
                onClick={() => void select(run)}
              >
                #{run.id} · {run.detected_steps}/{run.total_steps} {t.coverage} ({current}%)
                {run.baseline_run_id
                  ? ` · ${t.improved} ${current - baseline >= 0 ? "+" : ""}${current - baseline}%p`
                  : ""}
              </Button>
            );
          })}
        </div>
      )}
      {selected && (
        <div className="space-y-2 rounded-md border p-3">
          <div className="flex items-center justify-between gap-2">
            <strong className="text-sm">{t.missed}</strong>
            <Badge variant={missed.length === 0 ? "secondary" : "destructive"}>
              {selected.run.detected_steps}/{selected.run.total_steps}
            </Badge>
          </div>
          {missed.length === 0 ? (
            <p className="flex items-center gap-2 text-muted-foreground text-xs">
              <CheckCircle2 className="size-4" /> {t.allDetected}
            </p>
          ) : (
            <ul className="space-y-1 text-xs">
              {missed.map((step) => (
                <li key={step.id} className="flex items-start gap-2">
                  <XCircle className="mt-0.5 size-3.5 text-destructive" /> intent #{step.red_intent_id} · {step.title}
                </li>
              ))}
            </ul>
          )}
          {missed.length > 0 && (
            <Button size="sm" onClick={() => void suggest()} disabled={suggesting}>
              <Bot /> {suggesting ? t.suggesting : t.suggest}
            </Button>
          )}
        </div>
      )}
    </section>
  );
}
