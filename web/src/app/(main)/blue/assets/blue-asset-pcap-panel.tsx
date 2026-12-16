"use client";

import * as React from "react";

import { Download, RefreshCw, TimerReset } from "lucide-react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { type BlueAsset, type BluePcapFile, blueAssetsApi } from "@/lib/blue-assets-api";

const labels = {
  en: {
    title: "PCAP ring extraction",
    description:
      "Request a bounded time window from this asset's local ring. The collector uploads only that interval.",
    start: "Start",
    end: "End",
    caseID: "Case ID (optional)",
    request: "Request extraction",
    requesting: "Requesting…",
    empty: "No uploaded PCAP files.",
    requested: "The collector will upload this interval on its next cycle.",
    failed: "Could not process the PCAP request.",
    download: "Download",
  },
  ko: {
    title: "PCAP 링 구간 추출",
    description: "이 자산의 로컬 링에서 제한된 시간 구간을 요청합니다. 수집기는 해당 구간만 업로드합니다.",
    start: "시작",
    end: "종료",
    caseID: "사건 ID(선택)",
    request: "구간 추출 요청",
    requesting: "요청 중…",
    empty: "업로드된 PCAP 파일이 없습니다.",
    requested: "다음 수집 주기에 해당 구간을 업로드합니다.",
    failed: "PCAP 요청을 처리하지 못했습니다.",
    download: "다운로드",
  },
  zh: {
    title: "PCAP 环形缓冲区提取",
    description: "从此资产的本地环形缓冲区请求受限时间段，采集器仅上传该区间。",
    start: "开始",
    end: "结束",
    caseID: "案件 ID（可选）",
    request: "请求提取",
    requesting: "请求中…",
    empty: "没有已上传的 PCAP 文件。",
    requested: "采集器将在下一个周期上传该区间。",
    failed: "无法处理 PCAP 请求。",
    download: "下载",
  },
  es: {
    title: "Extracción del anillo PCAP",
    description: "Solicite un intervalo limitado del anillo local. El recopilador solo carga ese intervalo.",
    start: "Inicio",
    end: "Fin",
    caseID: "ID del caso (opcional)",
    request: "Solicitar extracción",
    requesting: "Solicitando…",
    empty: "No hay archivos PCAP cargados.",
    requested: "El recopilador cargará el intervalo en el siguiente ciclo.",
    failed: "No se pudo procesar la solicitud PCAP.",
    download: "Descargar",
  },
} as const;

type Locale = keyof typeof labels;

function localInput(date: Date): string {
  const shifted = new Date(date.getTime() - date.getTimezoneOffset() * 60_000);
  return shifted.toISOString().slice(0, 16);
}

export function BlueAssetPcapPanel({ asset, locale }: { asset: BlueAsset; locale: Locale }) {
  const t = labels[locale];
  const [files, setFiles] = React.useState<BluePcapFile[]>([]);
  const [start, setStart] = React.useState(() => localInput(new Date(Date.now() - 5 * 60_000)));
  const [end, setEnd] = React.useState(() => localInput(new Date()));
  const [caseID, setCaseID] = React.useState("");
  const [loading, setLoading] = React.useState(false);
  const [requesting, setRequesting] = React.useState(false);

  const load = React.useCallback(async () => {
    setLoading(true);
    try {
      setFiles(await blueAssetsApi.pcapFiles(asset.id));
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : t.failed);
    } finally {
      setLoading(false);
    }
  }, [asset.id, t.failed]);

  React.useEffect(() => {
    void load();
  }, [load]);

  async function request() {
    const parsedCase = caseID.trim() ? Number(caseID) : undefined;
    if (!start || !end || (parsedCase !== undefined && (!Number.isSafeInteger(parsedCase) || parsedCase <= 0))) return;
    setRequesting(true);
    try {
      await blueAssetsApi.requestPcap(asset.id, {
        start_at: new Date(start).toISOString(),
        end_at: new Date(end).toISOString(),
        ...(parsedCase ? { case_id: parsedCase } : {}),
      });
      toast.success(t.requested);
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : t.failed);
    } finally {
      setRequesting(false);
    }
  }

  return (
    <section className="space-y-3 border-t pt-4">
      <div className="flex items-start justify-between gap-2">
        <div>
          <h2 className="font-semibold">{t.title}</h2>
          <p className="mt-1 text-muted-foreground text-xs">{t.description}</p>
        </div>
        <Button size="icon-sm" variant="ghost" aria-label="Refresh PCAP files" onClick={() => void load()}>
          <RefreshCw className={loading ? "animate-spin" : ""} />
        </Button>
      </div>
      <div className="grid gap-2 sm:grid-cols-2">
        <div className="space-y-1">
          <Label htmlFor="blue-pcap-start">{t.start}</Label>
          <Input
            id="blue-pcap-start"
            type="datetime-local"
            value={start}
            onChange={(event) => setStart(event.target.value)}
          />
        </div>
        <div className="space-y-1">
          <Label htmlFor="blue-pcap-end">{t.end}</Label>
          <Input
            id="blue-pcap-end"
            type="datetime-local"
            value={end}
            onChange={(event) => setEnd(event.target.value)}
          />
        </div>
      </div>
      <div className="flex items-end gap-2">
        <div className="flex-1 space-y-1">
          <Label htmlFor="blue-pcap-case">{t.caseID}</Label>
          <Input
            id="blue-pcap-case"
            inputMode="numeric"
            value={caseID}
            onChange={(event) => setCaseID(event.target.value)}
          />
        </div>
        <Button
          size="sm"
          variant="outline"
          disabled={requesting || asset.status !== "active"}
          onClick={() => void request()}
        >
          <TimerReset /> {requesting ? t.requesting : t.request}
        </Button>
      </div>
      {files.length === 0 ? (
        <p className="text-muted-foreground text-xs">{t.empty}</p>
      ) : (
        <div className="space-y-2">
          {files.map((file) => (
            <div
              key={file.id}
              className="flex flex-wrap items-center justify-between gap-2 rounded-md border p-2 text-xs"
            >
              <span>
                #{file.id} · {(file.size / 1024).toFixed(1)} KiB · {new Date(file.start_at).toLocaleString(locale)}
                {file.case_id ? ` · case #${file.case_id}` : ""}
              </span>
              <Button size="xs" variant="ghost" onClick={() => void blueAssetsApi.downloadPcap(file.id)}>
                <Download /> {t.download}
              </Button>
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
