"use client";

import * as React from "react";

import { Save } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { ApiError } from "@/lib/api";
import { type BlueAsset, blueAssetsApi } from "@/lib/blue-assets-api";

const labels = {
  en: {
    title: "Collection configuration",
    description: "Versioned declarative settings fetched by the collector. Saving activates a new version.",
    log: "Log collection",
    packet: "Packet metadata",
    save: "Save configuration",
    saving: "Saving…",
    version: "Version",
    saved: "Collection configuration saved.",
    failed: "Could not save collection configuration.",
    invalid: "Configuration must be a JSON object.",
    packetWarning:
      "Payload capture is off by default. Enabling it requires payload_consent=true and may collect sensitive data.",
  },
  ko: {
    title: "수집 설정",
    description: "수집기가 가져가는 버전형 선언 설정입니다. 저장하면 새 버전이 즉시 활성화됩니다.",
    log: "로그 수집",
    packet: "패킷 메타데이터",
    save: "설정 저장",
    saving: "저장 중…",
    version: "버전",
    saved: "수집 설정을 저장했습니다.",
    failed: "수집 설정을 저장하지 못했습니다.",
    invalid: "설정은 JSON 객체여야 합니다.",
    packetWarning:
      "페이로드 수집은 기본적으로 꺼져 있습니다. 켜려면 payload_consent=true가 필요하며 민감한 데이터가 수집될 수 있습니다.",
  },
  zh: {
    title: "采集配置",
    description: "采集器读取的版本化声明式配置。保存会启用新版本。",
    log: "日志采集",
    packet: "数据包元数据",
    save: "保存配置",
    saving: "正在保存…",
    version: "版本",
    saved: "采集配置已保存。",
    failed: "无法保存采集配置。",
    invalid: "配置必须是 JSON 对象。",
    packetWarning: "默认不采集负载。启用时需要 payload_consent=true，并可能采集敏感数据。",
  },
  es: {
    title: "Configuración de recopilación",
    description: "Configuración declarativa versionada que obtiene el recopilador.",
    log: "Recopilación de logs",
    packet: "Metadatos de paquetes",
    save: "Guardar configuración",
    saving: "Guardando…",
    version: "Versión",
    saved: "Configuración guardada.",
    failed: "No se pudo guardar la configuración.",
    invalid: "La configuración debe ser un objeto JSON.",
    packetWarning:
      "La captura de carga útil está desactivada. Activarla requiere payload_consent=true y puede recopilar datos sensibles.",
  },
} as const;

type Locale = keyof typeof labels;
type Kind = "log" | "packet";

const defaults: Record<Kind, Record<string, unknown>> = {
  log: {
    inputs: [
      { type: "file", path: "/var/log/app.jsonl", format: "jsonl", source: "asset-log", event_type: "application.log" },
    ],
    batch_size: 100,
  },
  packet: {
    interfaces: [],
    bpf: "tcp or udp",
    mode: "metadata",
    payload: false,
    capture_seconds: 5,
    max_packets: 2000,
    max_events: 500,
    snapshot_length: 2048,
    promiscuous: true,
  },
};

function pretty(value: Record<string, unknown>): string {
  return JSON.stringify(value, null, 2);
}

export function BlueAssetCollectionPanel({ asset, locale }: { asset: BlueAsset; locale: Locale }) {
  const t = labels[locale];
  const [drafts, setDrafts] = React.useState<Record<Kind, string>>({
    log: pretty(defaults.log),
    packet: pretty(defaults.packet),
  });
  const [versions, setVersions] = React.useState<Partial<Record<Kind, number>>>({});
  const [saving, setSaving] = React.useState<Kind | null>(null);

  React.useEffect(() => {
    let active = true;
    setDrafts({ log: pretty(defaults.log), packet: pretty(defaults.packet) });
    setVersions({});
    for (const kind of ["log", "packet"] as const) {
      blueAssetsApi.collectionConfig(asset.id, kind).then(
        (config) => {
          if (!active) return;
          setDrafts((current) => ({ ...current, [kind]: pretty(config.spec) }));
          setVersions((current) => ({ ...current, [kind]: config.version }));
        },
        (cause) => {
          if (!(cause instanceof ApiError && cause.status === 404) && active) {
            toast.error(cause instanceof Error ? cause.message : t.failed);
          }
        },
      );
    }
    return () => {
      active = false;
    };
  }, [asset.id, t.failed]);

  async function save(kind: Kind) {
    let spec: unknown;
    try {
      spec = JSON.parse(drafts[kind]);
    } catch {
      toast.error(t.invalid);
      return;
    }
    if (!spec || Array.isArray(spec) || typeof spec !== "object") {
      toast.error(t.invalid);
      return;
    }
    setSaving(kind);
    try {
      const result = await blueAssetsApi.putCollectionConfig(asset.id, kind, spec as Record<string, unknown>);
      setVersions((current) => ({ ...current, [kind]: result.version }));
      setDrafts((current) => ({ ...current, [kind]: pretty(result.spec) }));
      toast.success(t.saved);
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : t.failed);
    } finally {
      setSaving(null);
    }
  }

  return (
    <section className="space-y-3 border-t pt-4">
      <div>
        <h2 className="font-semibold">{t.title}</h2>
        <p className="mt-1 text-muted-foreground text-xs">{t.description}</p>
      </div>
      {(["log", "packet"] as const).map((kind) => (
        <div key={kind} className="space-y-2 rounded-md border p-3">
          <div className="flex items-center justify-between gap-2">
            <Label htmlFor={`blue-${kind}-config`}>{t[kind]}</Label>
            {versions[kind] && (
              <Badge variant="outline">
                {t.version} {versions[kind]}
              </Badge>
            )}
          </div>
          <Textarea
            id={`blue-${kind}-config`}
            className="min-h-44 font-mono text-xs"
            spellCheck={false}
            value={drafts[kind]}
            onChange={(event) => setDrafts((current) => ({ ...current, [kind]: event.target.value }))}
          />
          {kind === "packet" && <p className="text-amber-700 text-xs dark:text-amber-300">{t.packetWarning}</p>}
          <Button
            size="sm"
            variant="outline"
            onClick={() => void save(kind)}
            disabled={saving !== null || asset.status !== "active"}
          >
            <Save /> {saving === kind ? t.saving : t.save}
          </Button>
        </div>
      ))}
    </section>
  );
}
