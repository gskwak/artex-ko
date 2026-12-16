"use client";

import * as React from "react";

import { Copy, KeyRound, Link2, RefreshCw, Unplug } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ApiError } from "@/lib/api";
import { type BlueAsset, type BlueAssetAgent, type BlueEnrollmentToken, blueAssetsApi } from "@/lib/blue-assets-api";

import { blueDate } from "../_components/blue-ui";

const copy = {
  en: {
    title: "Collector connection",
    description: "Enroll a least-privilege collector that can submit telemetry only for this asset.",
    connected: "Connected",
    online: "Online",
    offline: "Offline",
    revoked: "Revoked",
    notConnected: "No collector is connected.",
    connect: "Connect collector",
    refresh: "Refresh",
    rotate: "Rotate credential",
    revoke: "Revoke connection",
    lastSeen: "Last seen",
    host: "Host",
    version: "Version",
    command: "Run this command on the asset. The token expires in 30 minutes and works once.",
    credential: "Replace the collector credential with this value. It is shown only once.",
    copied: "Copied.",
    issued: "Enrollment token issued.",
    rotated: "Credential rotated. The previous credential is already invalid.",
    revokedDone: "Collector connection revoked.",
    revokeConfirm: "Revoke this collector now? New telemetry will be rejected immediately.",
    failed: "Collector operation failed.",
  },
  ko: {
    title: "수집기 연결",
    description: "이 자산의 텔레메트리만 전송할 수 있는 최소 권한 수집기를 연결합니다.",
    connected: "연결됨",
    online: "온라인",
    offline: "오프라인",
    revoked: "폐기됨",
    notConnected: "연결된 수집기가 없습니다.",
    connect: "수집기 연결",
    refresh: "새로고침",
    rotate: "자격증명 교체",
    revoke: "연결 폐기",
    lastSeen: "마지막 수신",
    host: "호스트",
    version: "버전",
    command: "자산에서 이 명령을 실행하세요. 토큰은 30분 동안 한 번만 사용할 수 있습니다.",
    credential: "수집기의 credential 값을 아래 값으로 교체하세요. 이 값은 한 번만 표시됩니다.",
    copied: "복사했습니다.",
    issued: "등록 토큰을 발급했습니다.",
    rotated: "자격증명을 교체했습니다. 이전 자격증명은 이미 무효입니다.",
    revokedDone: "수집기 연결을 폐기했습니다.",
    revokeConfirm: "이 수집기 연결을 폐기할까요? 새 텔레메트리는 즉시 거부됩니다.",
    failed: "수집기 작업에 실패했습니다.",
  },
  zh: {
    title: "采集器连接",
    description: "连接只能为此资产提交遥测的最小权限采集器。",
    connected: "已连接",
    online: "在线",
    offline: "离线",
    revoked: "已撤销",
    notConnected: "未连接采集器。",
    connect: "连接采集器",
    refresh: "刷新",
    rotate: "轮换凭据",
    revoke: "撤销连接",
    lastSeen: "最后接收",
    host: "主机",
    version: "版本",
    command: "在资产上运行此命令。令牌在 30 分钟内只能使用一次。",
    credential: "用此值替换采集器凭据。该值仅显示一次。",
    copied: "已复制。",
    issued: "已签发注册令牌。",
    rotated: "凭据已轮换，旧凭据已失效。",
    revokedDone: "采集器连接已撤销。",
    revokeConfirm: "立即撤销此采集器吗？新的遥测将立即被拒绝。",
    failed: "采集器操作失败。",
  },
  es: {
    title: "Conexión del recopilador",
    description: "Conecte un recopilador con privilegios mínimos limitado a este activo.",
    connected: "Conectado",
    online: "En línea",
    offline: "Sin conexión",
    revoked: "Revocado",
    notConnected: "No hay ningún recopilador conectado.",
    connect: "Conectar recopilador",
    refresh: "Actualizar",
    rotate: "Rotar credencial",
    revoke: "Revocar conexión",
    lastSeen: "Última recepción",
    host: "Host",
    version: "Versión",
    command: "Ejecute este comando en el activo. El token caduca en 30 minutos y funciona una vez.",
    credential: "Sustituya la credencial del recopilador por este valor. Solo se muestra una vez.",
    copied: "Copiado.",
    issued: "Token de registro emitido.",
    rotated: "Credencial rotada; la anterior ya no es válida.",
    revokedDone: "Conexión revocada.",
    revokeConfirm: "¿Revocar este recopilador? La nueva telemetría se rechazará de inmediato.",
    failed: "Falló la operación del recopilador.",
  },
} as const;

type Locale = keyof typeof copy;

export function BlueAssetAgentPanel({ asset, locale }: { asset: BlueAsset; locale: Locale }) {
  const t = copy[locale];
  const [agent, setAgent] = React.useState<BlueAssetAgent | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [busy, setBusy] = React.useState(false);
  const [secret, setSecret] = React.useState<{ kind: "token" | "credential"; value: string; expires?: string } | null>(
    null,
  );

  const load = React.useCallback(async () => {
    setLoading(true);
    try {
      setAgent(await blueAssetsApi.agent(asset.id));
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 404) setAgent(null);
      else toast.error(cause instanceof Error ? cause.message : t.failed);
    } finally {
      setLoading(false);
    }
  }, [asset.id, t.failed]);

  React.useEffect(() => {
    setSecret(null);
    void load();
  }, [load]);

  async function issueToken() {
    setBusy(true);
    try {
      const result: BlueEnrollmentToken = await blueAssetsApi.createEnrollmentToken(asset.id);
      setSecret({ kind: "token", value: result.token, expires: result.expires_at });
      toast.success(t.issued);
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : t.failed);
    } finally {
      setBusy(false);
    }
  }

  async function rotate() {
    setBusy(true);
    try {
      const result = await blueAssetsApi.rotateAgentCredential(asset.id);
      setAgent(result.agent);
      setSecret({ kind: "credential", value: result.credential });
      toast.success(t.rotated);
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : t.failed);
    } finally {
      setBusy(false);
    }
  }

  async function revoke() {
    if (!window.confirm(t.revokeConfirm)) return;
    setBusy(true);
    try {
      await blueAssetsApi.revokeAgent(asset.id);
      setSecret(null);
      await load();
      toast.success(t.revokedDone);
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : t.failed);
    } finally {
      setBusy(false);
    }
  }

  const server = typeof window === "undefined" ? "https://ARTEX-SERVER" : window.location.origin;
  let command = "";
  if (secret?.kind === "token") command = `artex-collector enroll --server ${server} --token ${secret.value}`;
  else if (secret?.value) command = `artex-collector credential --value ${secret.value}`;
  let agentStateLabel: string = t.offline;
  if (agent?.status === "revoked") agentStateLabel = t.revoked;
  else if (agent?.online) agentStateLabel = t.online;

  async function copySecret() {
    await navigator.clipboard.writeText(command);
    toast.success(t.copied);
  }

  return (
    <section className="space-y-3 border-t pt-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <h2 className="font-semibold">{t.title}</h2>
          <p className="mt-1 text-muted-foreground text-xs">{t.description}</p>
        </div>
        <Button size="sm" variant="ghost" onClick={() => void load()} disabled={loading || busy}>
          <RefreshCw className={loading ? "animate-spin" : ""} /> {t.refresh}
        </Button>
      </div>
      {agent ? (
        <div className="space-y-3 rounded-md border p-3">
          <div className="flex flex-wrap items-center gap-2">
            <Badge variant={agent.status === "revoked" ? "outline" : "secondary"}>{t.connected}</Badge>
            <Badge variant={agent.online ? "default" : "outline"}>{agentStateLabel}</Badge>
          </div>
          <dl className="grid grid-cols-[7rem_1fr] gap-2 text-xs">
            <dt className="text-muted-foreground">{t.host}</dt>
            <dd>
              {agent.hostname || "—"} · {agent.os || "—"}
            </dd>
            <dt className="text-muted-foreground">{t.version}</dt>
            <dd>{agent.version || "—"}</dd>
            <dt className="text-muted-foreground">{t.lastSeen}</dt>
            <dd>{agent.last_seen_at ? blueDate(agent.last_seen_at, locale) : "—"}</dd>
          </dl>
          <div className="flex flex-wrap gap-2">
            <Button size="sm" variant="outline" onClick={() => void rotate()} disabled={busy}>
              <KeyRound /> {t.rotate}
            </Button>
            {agent.status !== "revoked" && (
              <Button size="sm" variant="outline" onClick={() => void revoke()} disabled={busy}>
                <Unplug /> {t.revoke}
              </Button>
            )}
          </div>
        </div>
      ) : (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-dashed p-3">
          <p className="text-muted-foreground text-xs">{t.notConnected}</p>
          <Button size="sm" onClick={() => void issueToken()} disabled={busy || asset.status !== "active"}>
            <Link2 /> {t.connect}
          </Button>
        </div>
      )}
      {secret && (
        <div className="space-y-2 rounded-md border border-amber-500/40 bg-amber-500/5 p-3">
          <p className="text-xs">{secret.kind === "token" ? t.command : t.credential}</p>
          <div className="flex items-start gap-2">
            <code className="min-w-0 flex-1 select-all break-all rounded bg-muted p-2 text-xs">{command}</code>
            <Button size="icon" variant="outline" aria-label={t.copied} onClick={() => void copySecret()}>
              <Copy />
            </Button>
          </div>
          {secret.expires && <p className="text-muted-foreground text-xs">{blueDate(secret.expires, locale)}</p>}
        </div>
      )}
    </section>
  );
}
