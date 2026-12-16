"use client";

import Link from "next/link";

import { ArrowUpRight, Network } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useActiveLocale } from "@/i18n/locale-store";

import { BlueSourcesPanel } from "../_components/blue-sources-panel";

const copy = {
  en: {
    title: "Asset sync",
    subtitle: "Synchronize Blue Team telemetry without importing Red Team scope data.",
    sources: "Event sources",
    collectors: "Asset collectors",
    collectorTitle: "Blue Team collectors",
    collectorDetail:
      "Enroll asset-bound, least-privilege collectors and manage declarative log and packet collection from the asset page.",
    openAssets: "Open Blue assets",
  },
  ko: {
    title: "자산 동기화",
    subtitle: "레드팀 범위 데이터와 분리된 블루팀 텔레메트리를 동기화합니다.",
    sources: "이벤트 소스",
    collectors: "자산 수집기",
    collectorTitle: "블루팀 수집기",
    collectorDetail: "자산별 최소 권한 수집기를 등록하고 자산 화면에서 선언형 로그·패킷 수집 설정을 관리합니다.",
    openAssets: "블루팀 자산 열기",
  },
  zh: {
    title: "资产同步",
    subtitle: "同步蓝队遥测，不导入红队范围数据。",
    sources: "事件源",
    collectors: "资产收集器",
    collectorTitle: "蓝队收集器",
    collectorDetail: "注册资产绑定的最小权限收集器，并在资产页面管理声明式日志和数据包收集。",
    openAssets: "打开蓝队资产",
  },
  es: {
    title: "Sincronización de activos",
    subtitle: "Sincroniza telemetría azul sin importar el alcance del equipo rojo.",
    sources: "Fuentes de eventos",
    collectors: "Recolectores",
    collectorTitle: "Recolectores del equipo azul",
    collectorDetail:
      "Registra recolectores vinculados a activos y gestiona la recolección declarativa desde la página de activos.",
    openAssets: "Abrir activos azules",
  },
} as const;

export default function BlueSyncPage() {
  const locale = useActiveLocale();
  const t = copy[locale] ?? copy.en;

  return (
    <div className="p-4 md:p-6">
      <div className="mb-4">
        <h1 className="font-semibold text-xl">{t.title}</h1>
        <p className="text-muted-foreground text-sm">{t.subtitle}</p>
      </div>
      <Tabs defaultValue="sources">
        <TabsList>
          <TabsTrigger value="sources">{t.sources}</TabsTrigger>
          <TabsTrigger value="collectors">{t.collectors}</TabsTrigger>
        </TabsList>
        <TabsContent value="sources" className="mt-4">
          <BlueSourcesPanel onEventsChanged={() => undefined} />
        </TabsContent>
        <TabsContent value="collectors" className="mt-4">
          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2 text-base">
                <Network className="size-4" />
                {t.collectorTitle}
              </CardTitle>
            </CardHeader>
            <CardContent className="space-y-4">
              <p className="text-muted-foreground text-sm">{t.collectorDetail}</p>
              <Button asChild>
                <Link href="/blue/assets">
                  {t.openAssets}
                  <ArrowUpRight />
                </Link>
              </Button>
            </CardContent>
          </Card>
        </TabsContent>
      </Tabs>
    </div>
  );
}
