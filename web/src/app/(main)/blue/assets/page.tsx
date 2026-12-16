"use client";

import * as React from "react";

import Link from "next/link";

import { Archive, Plus, RefreshCw, Search } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import { useActiveLocale } from "@/i18n/locale-store";
import { type BlueAsset, type BlueAssetActivity, type BlueAssetKind, blueAssetsApi } from "@/lib/blue-assets-api";

import { BlueLoading, blueDate } from "../_components/blue-ui";
import { BlueAssetAgentPanel } from "./blue-asset-agent-panel";
import { BlueAssetCollectionPanel } from "./blue-asset-collection-panel";
import { BlueAssetPcapPanel } from "./blue-asset-pcap-panel";
import { BlueAssetSuggestionPanel } from "./blue-asset-suggestion-panel";
import { BlueAssetValidationPanel } from "./blue-asset-validation-panel";

const KINDS: BlueAssetKind[] = ["host", "ip", "domain", "service", "application", "other"];

const copy = {
  en: {
    title: "Assets",
    total: "Total assets",
    add: "Add asset",
    edit: "Edit asset",
    refresh: "Refresh",
    search: "Search ID, identifier or name",
    all: "All",
    active: "Active",
    archived: "Archived",
    kind: "Type",
    identifier: "Identifier",
    label: "Display name",
    notes: "Notes",
    status: "Status",
    updated: "Updated",
    actions: "Actions",
    view: "View",
    save: "Save",
    saving: "Saving…",
    cancel: "Cancel",
    archive: "Archive",
    restore: "Restore",
    loading: "Loading assets…",
    empty: "No assets match this view.",
    activity: "Related investigation records",
    cases: "Cases",
    events: "Events",
    responseActions: "Response actions",
    noActivity: "No linked records yet.",
    description: "Blue Team assets are stored separately from Red Team task assets.",
    saved: "Asset saved.",
    failed: "Could not save the asset.",
    kinds: {
      host: "Host",
      ip: "IP address",
      domain: "Domain",
      service: "Service",
      application: "Application",
      other: "Other",
    },
  },
  ko: {
    title: "자산",
    total: "전체 자산",
    add: "자산 추가",
    edit: "자산 수정",
    refresh: "새로고침",
    search: "ID, 식별자 또는 이름 검색",
    all: "전체",
    active: "사용 중",
    archived: "보관됨",
    kind: "종류",
    identifier: "식별자",
    label: "표시 이름",
    notes: "메모",
    status: "상태",
    updated: "수정 시각",
    actions: "작업",
    view: "보기",
    save: "저장",
    saving: "저장 중…",
    cancel: "취소",
    archive: "보관",
    restore: "복원",
    loading: "자산을 불러오는 중…",
    empty: "표시할 자산이 없습니다.",
    activity: "관련 조사 기록",
    cases: "사건",
    events: "이벤트",
    responseActions: "대응 조치",
    noActivity: "연결된 기록이 없습니다.",
    description: "블루팀 자산은 레드팀 작업 자산과 분리해 저장합니다.",
    saved: "자산을 저장했습니다.",
    failed: "자산을 저장하지 못했습니다.",
    kinds: {
      host: "호스트",
      ip: "IP 주소",
      domain: "도메인",
      service: "서비스",
      application: "애플리케이션",
      other: "기타",
    },
  },
  zh: {
    title: "资产",
    total: "资产总数",
    add: "添加资产",
    edit: "编辑资产",
    refresh: "刷新",
    search: "搜索 ID、标识符或名称",
    all: "全部",
    active: "使用中",
    archived: "已归档",
    kind: "类型",
    identifier: "标识符",
    label: "显示名称",
    notes: "备注",
    status: "状态",
    updated: "更新时间",
    actions: "操作",
    view: "查看",
    save: "保存",
    saving: "保存中…",
    cancel: "取消",
    archive: "归档",
    restore: "恢复",
    loading: "正在加载资产…",
    empty: "没有匹配的资产。",
    activity: "相关调查记录",
    cases: "案件",
    events: "事件",
    responseActions: "响应操作",
    noActivity: "尚无关联记录。",
    description: "蓝队资产与红队任务资产分开存储。",
    saved: "资产已保存。",
    failed: "无法保存资产。",
    kinds: { host: "主机", ip: "IP 地址", domain: "域名", service: "服务", application: "应用程序", other: "其他" },
  },
  es: {
    title: "Activos",
    total: "Activos totales",
    add: "Añadir activo",
    edit: "Editar activo",
    refresh: "Actualizar",
    search: "Buscar ID, identificador o nombre",
    all: "Todos",
    active: "Activo",
    archived: "Archivado",
    kind: "Tipo",
    identifier: "Identificador",
    label: "Nombre visible",
    notes: "Notas",
    status: "Estado",
    updated: "Actualizado",
    actions: "Acciones",
    view: "Ver",
    save: "Guardar",
    saving: "Guardando…",
    cancel: "Cancelar",
    archive: "Archivar",
    restore: "Restaurar",
    loading: "Cargando activos…",
    empty: "No hay activos en esta vista.",
    activity: "Registros relacionados",
    cases: "Casos",
    events: "Eventos",
    responseActions: "Acciones de respuesta",
    noActivity: "No hay registros vinculados.",
    description: "Los activos azules se almacenan separados de los activos rojos.",
    saved: "Activo guardado.",
    failed: "No se pudo guardar el activo.",
    kinds: {
      host: "Equipo",
      ip: "Dirección IP",
      domain: "Dominio",
      service: "Servicio",
      application: "Aplicación",
      other: "Otro",
    },
  },
} as const;

type AssetForm = { kind: BlueAssetKind; identifier: string; label: string; notes: string };
const blankForm: AssetForm = { kind: "host", identifier: "", label: "", notes: "" };

export default function BlueAssetsPage() {
  const locale = useActiveLocale();
  const t = copy[locale] ?? copy.en;
  const [assets, setAssets] = React.useState<BlueAsset[]>([]);
  const [loading, setLoading] = React.useState(true);
  const [search, setSearch] = React.useState("");
  const [query, setQuery] = React.useState("");
  const [status, setStatus] = React.useState<"all" | "active" | "archived">("all");
  const [kind, setKind] = React.useState<"all" | BlueAssetKind>("all");
  const [selected, setSelected] = React.useState<BlueAsset | null>(null);
  const [activity, setActivity] = React.useState<BlueAssetActivity | null>(null);
  const [detailLoading, setDetailLoading] = React.useState(false);
  const [formOpen, setFormOpen] = React.useState(false);
  const [editing, setEditing] = React.useState<BlueAsset | null>(null);
  const [form, setForm] = React.useState<AssetForm>(blankForm);
  const [saving, setSaving] = React.useState(false);
  const [changingStatus, setChangingStatus] = React.useState(false);
  const [reload, setReload] = React.useState(0);

  React.useEffect(() => {
    const timer = window.setTimeout(() => setQuery(search.trim()), 250);
    return () => window.clearTimeout(timer);
  }, [search]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: reload is an explicit refresh trigger.
  React.useEffect(() => {
    let active = true;
    setLoading(true);
    blueAssetsApi
      .list({ q: query, status: status === "all" ? undefined : status, limit: 200 })
      .then((items) => {
        if (active) setAssets(items);
      })
      .catch((cause: unknown) => toast.error(cause instanceof Error ? cause.message : t.failed))
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [query, status, reload, t.failed]);

  const counts = React.useMemo(
    () => Object.fromEntries(KINDS.map((item) => [item, assets.filter((asset) => asset.kind === item).length])),
    [assets],
  );
  const visibleAssets = kind === "all" ? assets : assets.filter((asset) => asset.kind === kind);

  const selectAsset = React.useCallback(
    async (id: number) => {
      setDetailLoading(true);
      try {
        const [asset, history] = await Promise.all([blueAssetsApi.get(id), blueAssetsApi.activity(id)]);
        setSelected(asset);
        setActivity(history);
      } catch (cause) {
        toast.error(cause instanceof Error ? cause.message : t.failed);
      } finally {
        setDetailLoading(false);
      }
    },
    [t.failed],
  );

  React.useEffect(() => {
    const raw = new URLSearchParams(window.location.search).get("asset");
    if (raw && /^\d+$/.test(raw)) void selectAsset(Number(raw));
  }, [selectAsset]);

  function openForm(asset?: BlueAsset) {
    setEditing(asset ?? null);
    setForm(
      asset ? { kind: asset.kind, identifier: asset.identifier, label: asset.label, notes: asset.notes } : blankForm,
    );
    setFormOpen(true);
  }

  async function saveAsset(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!form.identifier.trim() || !form.label.trim()) return;
    setSaving(true);
    try {
      const payload = {
        ...form,
        identifier: form.identifier.trim(),
        label: form.label.trim(),
        notes: form.notes.trim(),
      };
      const asset = editing ? await blueAssetsApi.patch(editing.id, payload) : await blueAssetsApi.create(payload);
      setFormOpen(false);
      setReload((value) => value + 1);
      await selectAsset(asset.id);
      toast.success(t.saved);
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : t.failed);
    } finally {
      setSaving(false);
    }
  }

  async function changeStatus(asset: BlueAsset) {
    setChangingStatus(true);
    try {
      const updated = await blueAssetsApi.patch(asset.id, {
        status: asset.status === "active" ? "archived" : "active",
      });
      setSelected(updated);
      setReload((value) => value + 1);
      toast.success(t.saved);
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : t.failed);
    } finally {
      setChangingStatus(false);
    }
  }

  return (
    <div className="flex h-[calc(100vh-6rem)] min-h-0 flex-col gap-4">
      <div className="flex items-center justify-between gap-4">
        <h1 className="text-xl font-semibold tracking-tight">{t.title}</h1>
        <div className="flex items-center gap-3">
          <span className="text-sm text-muted-foreground">
            {t.total} <span className="tabular-nums">{assets.length}</span>
          </span>
          <Button variant="outline" size="sm" onClick={() => setReload((value) => value + 1)} disabled={loading}>
            <RefreshCw className={loading ? "size-4 animate-spin" : "size-4"} />
            {t.refresh}
          </Button>
          <Button size="sm" onClick={() => openForm()}>
            <Plus />
            {t.add}
          </Button>
        </div>
      </div>

      <Tabs
        value={kind}
        onValueChange={(value) => setKind(value as typeof kind)}
        className="flex min-h-0 flex-1 flex-col gap-4"
      >
        <div className="overflow-x-auto overflow-y-hidden">
          <TabsList>
            <TabsTrigger value="all">
              {t.all}
              <span className="ml-1 tabular-nums text-muted-foreground">{assets.length}</span>
            </TabsTrigger>
            {KINDS.map((item) => (
              <TabsTrigger key={item} value={item}>
                {t.kinds[item]}
                <span className="ml-1 tabular-nums text-muted-foreground">{counts[item]}</span>
              </TabsTrigger>
            ))}
          </TabsList>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <div className="relative max-w-sm flex-1">
            <Search className="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              className="h-8 pl-8"
              placeholder={t.search}
              value={search}
              onChange={(event) => setSearch(event.target.value)}
            />
          </div>
          <select
            value={status}
            onChange={(event) => setStatus(event.target.value as typeof status)}
            className="h-8 rounded-md border border-input bg-background px-3 text-sm"
          >
            <option value="all">{t.all}</option>
            <option value="active">{t.active}</option>
            <option value="archived">{t.archived}</option>
          </select>
        </div>
        <Card className="flex min-h-0 flex-1 flex-col overflow-hidden py-0">
          <div className="min-h-0 flex-1 overflow-auto">
            <Table>
              <TableHeader className="sticky top-0 z-10 bg-card">
                <TableRow>
                  <TableHead>{t.label}</TableHead>
                  <TableHead>{t.identifier}</TableHead>
                  <TableHead className="w-36">{t.kind}</TableHead>
                  <TableHead className="w-28">{t.status}</TableHead>
                  <TableHead className="w-40">{t.updated}</TableHead>
                  <TableHead className="w-24 text-right">{t.actions}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {loading ? (
                  <TableRow>
                    <TableCell colSpan={6} className="py-12 text-center">
                      <BlueLoading label={t.loading} />
                    </TableCell>
                  </TableRow>
                ) : null}
                {!loading && visibleAssets.length === 0 ? (
                  <TableRow>
                    <TableCell colSpan={6} className="py-12 text-center text-sm text-muted-foreground">
                      {t.empty}
                    </TableCell>
                  </TableRow>
                ) : null}
                {visibleAssets.map((asset) => (
                  <TableRow key={asset.id} className="cursor-pointer" onClick={() => void selectAsset(asset.id)}>
                    <TableCell className="font-medium">{asset.label || "—"}</TableCell>
                    <TableCell className="font-mono text-xs">{asset.identifier}</TableCell>
                    <TableCell>
                      <Badge variant="outline">{t.kinds[asset.kind]}</Badge>
                    </TableCell>
                    <TableCell>
                      <Badge variant={asset.status === "active" ? "secondary" : "outline"}>{t[asset.status]}</Badge>
                    </TableCell>
                    <TableCell className="text-xs text-muted-foreground">
                      {blueDate(asset.updated_at, locale)}
                    </TableCell>
                    <TableCell className="text-right">
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={(event) => {
                          event.stopPropagation();
                          void selectAsset(asset.id);
                        }}
                      >
                        {t.view}
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        </Card>
      </Tabs>

      <Sheet
        open={selected !== null || detailLoading}
        onOpenChange={(open) => {
          if (!open) {
            setSelected(null);
            setActivity(null);
          }
        }}
      >
        <SheetContent className="w-full! max-w-none! overflow-y-auto p-0 sm:w-[46rem]! sm:max-w-[46rem]!">
          {detailLoading && !selected ? <BlueLoading label={t.loading} /> : null}
          {selected ? (
            <>
              <SheetHeader className="border-b p-6">
                <div className="flex items-start justify-between gap-3">
                  <div>
                    <SheetTitle>{selected.label || selected.identifier}</SheetTitle>
                    <SheetDescription>
                      #{selected.id} · {selected.identifier}
                    </SheetDescription>
                  </div>
                  <Badge variant={selected.status === "active" ? "secondary" : "outline"}>{t[selected.status]}</Badge>
                </div>
              </SheetHeader>
              <div className="space-y-5 p-6">
                <dl className="grid grid-cols-[7rem_1fr] gap-2 text-sm">
                  <dt className="text-muted-foreground">{t.kind}</dt>
                  <dd>{t.kinds[selected.kind]}</dd>
                  <dt className="text-muted-foreground">{t.notes}</dt>
                  <dd className="whitespace-pre-wrap break-words">{selected.notes || "—"}</dd>
                  <dt className="text-muted-foreground">{t.updated}</dt>
                  <dd>{blueDate(selected.updated_at, locale)}</dd>
                </dl>
                <div className="flex gap-2">
                  <Button size="sm" variant="outline" onClick={() => openForm(selected)}>
                    {t.edit}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={changingStatus}
                    onClick={() => void changeStatus(selected)}
                  >
                    <Archive className="size-4" />
                    {selected.status === "active" ? t.archive : t.restore}
                  </Button>
                </div>
                <BlueAssetAgentPanel asset={selected} locale={locale} />
                <BlueAssetCollectionPanel asset={selected} locale={locale} />
                <BlueAssetPcapPanel asset={selected} locale={locale} />
                <BlueAssetSuggestionPanel asset={selected} locale={locale} />
                <BlueAssetValidationPanel asset={selected} locale={locale} />
                <Activity history={activity} t={t} />
              </div>
            </>
          ) : null}
        </SheetContent>
      </Sheet>

      <Dialog open={formOpen} onOpenChange={setFormOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{editing ? t.edit : t.add}</DialogTitle>
            <DialogDescription>{t.description}</DialogDescription>
          </DialogHeader>
          <form className="space-y-4" onSubmit={(event) => void saveAsset(event)}>
            <div className="space-y-1.5">
              <Label htmlFor="blue-kind">{t.kind}</Label>
              <select
                id="blue-kind"
                value={form.kind}
                onChange={(event) => setForm({ ...form, kind: event.target.value as BlueAssetKind })}
                className="h-9 w-full rounded-md border border-input bg-background px-3 text-sm"
              >
                {KINDS.map((item) => (
                  <option key={item} value={item}>
                    {t.kinds[item]}
                  </option>
                ))}
              </select>
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="blue-identifier">{t.identifier}</Label>
              <Input
                id="blue-identifier"
                required
                value={form.identifier}
                onChange={(event) => setForm({ ...form, identifier: event.target.value })}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="blue-label">{t.label}</Label>
              <Input
                id="blue-label"
                required
                value={form.label}
                onChange={(event) => setForm({ ...form, label: event.target.value })}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="blue-notes">{t.notes}</Label>
              <Textarea
                id="blue-notes"
                value={form.notes}
                onChange={(event) => setForm({ ...form, notes: event.target.value })}
              />
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setFormOpen(false)}>
                {t.cancel}
              </Button>
              <Button type="submit" disabled={saving}>
                {saving ? t.saving : t.save}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function Activity({ history, t }: { history: BlueAssetActivity | null; t: (typeof copy)[keyof typeof copy] }) {
  if (!history) return null;
  const empty = history.cases.length + history.events.length + history.actions.length === 0;
  return (
    <div className="space-y-3 border-t pt-4">
      <h2 className="font-semibold">{t.activity}</h2>
      {empty ? <p className="text-sm text-muted-foreground">{t.noActivity}</p> : null}
      {history.cases.map((item) => (
        <Link
          key={`case-${item.id}`}
          href={`/blue/cases/detail?id=${item.id}`}
          className="block text-sm text-primary hover:underline"
        >
          {t.cases} #{item.id} · {item.title}
        </Link>
      ))}
      {history.events.map((item) => (
        <Link
          key={`event-${item.id}`}
          href={`/blue/events?event=${item.id}`}
          className="block text-sm text-primary hover:underline"
        >
          {t.events} #{item.id} · {item.event_type}
        </Link>
      ))}
      {history.actions.map((item) => (
        <Link key={`action-${item.id}`} href="/blue/actions" className="block text-sm text-primary hover:underline">
          {t.responseActions} #{item.id} · {item.kind}
        </Link>
      ))}
    </div>
  );
}
