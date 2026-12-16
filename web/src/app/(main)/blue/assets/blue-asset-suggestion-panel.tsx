"use client";

import * as React from "react";

import { Check, RefreshCw, Sparkles, X } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { type BlueAsset, type BlueSuggestion, blueAssetsApi } from "@/lib/blue-assets-api";

const labels = {
  en: {
    title: "Rule and filter suggestions",
    description: "Generate read-only drafts from recent asset evidence. Nothing is activated without approval.",
    generate: "Generate suggestions",
    refresh: "Refresh",
    empty: "No suggestions yet.",
    rule: "Detection rule",
    filter: "Collection filter",
    pending: "Pending",
    approved: "Approved",
    rejected: "Rejected",
    approve: "Approve",
    reject: "Reject",
    generating: "Analyzing…",
    failed: "Could not process suggestions.",
    created: "Suggestions generated.",
  },
  ko: {
    title: "룰·필터 제안",
    description: "최근 자산 증거에서 읽기 전용 초안을 만듭니다. 승인 전에는 아무 설정도 활성화되지 않습니다.",
    generate: "제안 생성",
    refresh: "새로고침",
    empty: "아직 제안이 없습니다.",
    rule: "탐지 규칙",
    filter: "수집 필터",
    pending: "승인 대기",
    approved: "승인됨",
    rejected: "거절됨",
    approve: "승인",
    reject: "거절",
    generating: "분석 중…",
    failed: "제안을 처리하지 못했습니다.",
    created: "제안을 생성했습니다.",
  },
  zh: {
    title: "规则和过滤器建议",
    description: "根据最近的资产证据生成只读草稿。未经批准不会启用任何设置。",
    generate: "生成建议",
    refresh: "刷新",
    empty: "暂无建议。",
    rule: "检测规则",
    filter: "采集过滤器",
    pending: "待批准",
    approved: "已批准",
    rejected: "已拒绝",
    approve: "批准",
    reject: "拒绝",
    generating: "分析中…",
    failed: "无法处理建议。",
    created: "建议已生成。",
  },
  es: {
    title: "Sugerencias de reglas y filtros",
    description: "Genera borradores de solo lectura. Nada se activa sin aprobación.",
    generate: "Generar sugerencias",
    refresh: "Actualizar",
    empty: "Aún no hay sugerencias.",
    rule: "Regla de detección",
    filter: "Filtro de recopilación",
    pending: "Pendiente",
    approved: "Aprobada",
    rejected: "Rechazada",
    approve: "Aprobar",
    reject: "Rechazar",
    generating: "Analizando…",
    failed: "No se pudieron procesar las sugerencias.",
    created: "Sugerencias generadas.",
  },
} as const;

type Locale = keyof typeof labels;

export function BlueAssetSuggestionPanel({ asset, locale }: { asset: BlueAsset; locale: Locale }) {
  const t = labels[locale];
  const [items, setItems] = React.useState<BlueSuggestion[]>([]);
  const [loading, setLoading] = React.useState(true);
  const [generating, setGenerating] = React.useState(false);
  const [working, setWorking] = React.useState<number | null>(null);

  const load = React.useCallback(async () => {
    setLoading(true);
    try {
      setItems(await blueAssetsApi.suggestions(asset.id));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t.failed);
    } finally {
      setLoading(false);
    }
  }, [asset.id, t.failed]);

  React.useEffect(() => {
    void load();
  }, [load]);

  async function generate() {
    setGenerating(true);
    try {
      const result = await blueAssetsApi.generateSuggestions(asset.id);
      toast.success(t.created);
      for (const warning of result.warnings) toast.warning(warning);
      await load();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t.failed);
    } finally {
      setGenerating(false);
    }
  }

  async function decide(item: BlueSuggestion, decision: "approved" | "rejected") {
    setWorking(item.id);
    try {
      const updated = await blueAssetsApi.decideSuggestion(item.id, decision);
      setItems((current) => current.map((entry) => (entry.id === item.id ? updated : entry)));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t.failed);
    } finally {
      setWorking(null);
    }
  }

  return (
    <Card>
      <CardHeader>
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <CardTitle className="flex items-center gap-2 text-base">
              <Sparkles className="size-4" /> {t.title}
            </CardTitle>
            <CardDescription>{t.description}</CardDescription>
          </div>
          <div className="flex gap-2">
            <Button size="sm" variant="outline" onClick={() => void load()} disabled={loading || generating}>
              <RefreshCw className="size-3.5" /> {t.refresh}
            </Button>
            <Button size="sm" onClick={() => void generate()} disabled={generating || asset.status !== "active"}>
              <Sparkles className="size-3.5" /> {generating ? t.generating : t.generate}
            </Button>
          </div>
        </div>
      </CardHeader>
      <CardContent className="space-y-3">
        {!loading && items.length === 0 && <p className="text-muted-foreground text-sm">{t.empty}</p>}
        {items.map((item) => {
          const fallbackLabel = item.kind === "rule" ? t.rule : t.filter;
          const label = typeof item.draft.name === "string" ? item.draft.name : fallbackLabel;
          const rationale = typeof item.draft.rationale === "string" ? item.draft.rationale : "";
          const matched = typeof item.test_result.matched === "number" ? item.test_result.matched : null;
          return (
            <div key={item.id} className="space-y-2 rounded-lg border p-3">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div>
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-medium">{label}</span>
                    <Badge variant="outline">{item.kind === "rule" ? t.rule : t.filter}</Badge>
                    <Badge variant={item.status === "approved" ? "default" : "secondary"}>{t[item.status]}</Badge>
                  </div>
                  {rationale && <p className="mt-1 text-muted-foreground text-sm">{rationale}</p>}
                  {matched !== null && <p className="text-muted-foreground text-xs">matched: {matched}</p>}
                </div>
                {item.status === "pending" && (
                  <div className="flex gap-2">
                    <Button size="sm" onClick={() => void decide(item, "approved")} disabled={working === item.id}>
                      <Check className="size-3.5" /> {t.approve}
                    </Button>
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => void decide(item, "rejected")}
                      disabled={working === item.id}
                    >
                      <X className="size-3.5" /> {t.reject}
                    </Button>
                  </div>
                )}
              </div>
              <details>
                <summary className="cursor-pointer text-muted-foreground text-xs">JSON</summary>
                <pre className="mt-2 max-h-72 overflow-auto rounded bg-muted p-2 text-xs">
                  {JSON.stringify(item.draft, null, 2)}
                </pre>
              </details>
            </div>
          );
        })}
      </CardContent>
    </Card>
  );
}
