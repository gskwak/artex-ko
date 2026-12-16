"use client";

import Link from "next/link";

import { ArrowUpRight, DatabaseZap, Network, ShieldCheck } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { useActiveLocale } from "@/i18n/locale-store";

import { BlueSourcesPanel } from "../_components/blue-sources-panel";
import { BluePageHeader } from "../_components/blue-ui";

const copy = {
  en: {
    title: "Blue Team asset sync",
    description:
      "Manage defensive telemetry sources and asset-bound collectors independently from Red Team scope sync.",
    boundary: "Blue-only boundary",
    boundaryDetail:
      "This page uses Blue Team event sources and collectors only. It cannot import Red Team task assets or scope data.",
    collectors: "Asset collectors",
    collectorsDetail:
      "Enroll a least-privilege collector and manage declarative log or packet collection on each Blue asset.",
    assets: "Open Blue assets",
    events: "Review collected events",
  },
  ko: {
    title: "블루팀 자산 동기화",
    description: "레드팀 범위 동기화와 분리된 방어 텔레메트리 소스와 자산별 수집기를 관리합니다.",
    boundary: "블루팀 전용 경계",
    boundaryDetail:
      "이 화면은 블루팀 이벤트 소스와 수집기만 사용합니다. 레드팀 작업 자산이나 범위 데이터는 가져오지 않습니다.",
    collectors: "자산 수집기",
    collectorsDetail: "최소 권한 수집기를 등록하고 각 블루팀 자산에서 선언형 로그·패킷 수집 설정을 관리합니다.",
    assets: "블루팀 자산 열기",
    events: "수집 이벤트 확인",
  },
  zh: {
    title: "蓝队资产同步",
    description: "管理与红队范围同步相互独立的防御遥测源和资产收集器。",
    boundary: "蓝队专属边界",
    boundaryDetail: "此页面仅使用蓝队事件源和收集器，不会导入红队任务资产或范围数据。",
    collectors: "资产收集器",
    collectorsDetail: "注册最小权限收集器，并为每个蓝队资产管理声明式日志或数据包收集配置。",
    assets: "打开蓝队资产",
    events: "查看已收集事件",
  },
  es: {
    title: "Sincronización de activos del equipo azul",
    description: "Gestiona fuentes de telemetría defensiva y recolectores separados del alcance del equipo rojo.",
    boundary: "Límite exclusivo del equipo azul",
    boundaryDetail:
      "Esta página solo usa fuentes y recolectores del equipo azul; no importa activos ni alcance del equipo rojo.",
    collectors: "Recolectores de activos",
    collectorsDetail:
      "Registra un recolector con privilegios mínimos y configura la recolección declarativa por activo azul.",
    assets: "Abrir activos azules",
    events: "Revisar eventos recolectados",
  },
} as const;

export default function BlueSyncPage() {
  const locale = useActiveLocale();
  const t = copy[locale] ?? copy.en;

  return (
    <div className="space-y-5 pb-6">
      <BluePageHeader title={t.title} description={t.description} />
      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="flex items-center gap-2 text-base">
              <ShieldCheck className="size-4" aria-hidden="true" />
              {t.boundary}
            </CardTitle>
          </CardHeader>
          <CardContent className="text-sm leading-6 text-muted-foreground">{t.boundaryDetail}</CardContent>
        </Card>
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="flex items-center gap-2 text-base">
              <Network className="size-4" aria-hidden="true" />
              {t.collectors}
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-3">
            <p className="text-sm leading-6 text-muted-foreground">{t.collectorsDetail}</p>
            <Button asChild size="sm" variant="outline">
              <Link href="/blue/assets">
                {t.assets}
                <ArrowUpRight aria-hidden="true" />
              </Link>
            </Button>
          </CardContent>
        </Card>
      </div>
      <BlueSourcesPanel onEventsChanged={() => undefined} />
      <Button asChild variant="outline">
        <Link href="/blue/events">
          <DatabaseZap aria-hidden="true" />
          {t.events}
        </Link>
      </Button>
    </div>
  );
}
