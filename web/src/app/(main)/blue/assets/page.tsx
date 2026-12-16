"use client";

import * as React from "react";

import Link from "next/link";

import { Archive, BuildingIcon, GlobeIcon, HardDriveIcon, Plus, RefreshCw, ServerIcon, ShieldIcon } from "lucide-react";
import { toast } from "sonner";

import { AssetDslSearch } from "@/components/asset-dsl-search";
import { ScopeTextEditor } from "@/components/scope-text-editor";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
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
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import { useActiveLocale } from "@/i18n/locale-store";
import {
  type BlueAsset,
  type BlueAssetActivity,
  type BlueAssetKind,
  type BlueCompany,
  type BlueScopeInput,
  blueAssetsApi,
} from "@/lib/blue-assets-api";
import { parseCompanyScopeText } from "@/lib/company-scope";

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
    addCompany: "Add company",
    registerAsset: "Register asset",
    companies: "Companies",
    company: "Company",
    unassigned: "Unassigned",
    companyName: "Company name",
    companyScope: "Asset scope",
    scopeDescription: "Domain, IP and CIDR rules classify defensive assets; they do not authorize testing.",
    companyDescription: "Create a defensive company and classify its domain and IP assets.",
    scopeInvalid: "Use only valid domain, IP or CIDR rules.",
    companyExists: "Company already exists.",
    companySaved: "Company saved.",
    companyDeleted: "Company deleted; linked assets remain.",
    editScope: "Edit scope",
    appendScope: "Add scope",
    deleteCompany: "Delete company",
    companyCount: "Assets",
    noScope: "No scope rules",
    selectPage: "Select page",
    archiveSelected: "Archive selected",
    restoreSelected: "Restore selected",
    pageSize: "Rows per page",
    previous: "Previous",
    next: "Next",
    page: "Page",
    of: "of",
    noCompanies: "No companies yet.",
    confirmArchive: "Archive the selected assets?",
    confirmDeleteCompany: "Delete this company? Its assets and investigation links will remain.",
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
    addCompany: "기업 추가",
    registerAsset: "자산 등록",
    companies: "기업",
    company: "기업",
    unassigned: "미지정",
    companyName: "기업 이름",
    companyScope: "자산 범위",
    scopeDescription: "도메인·IP·CIDR 규칙으로 방어 자산을 분류합니다. 공격 허가 범위가 아닙니다.",
    companyDescription: "방어 대상 기업을 만들고 도메인·IP 자산을 분류합니다.",
    scopeInvalid: "유효한 도메인·IP·CIDR만 입력하세요.",
    companyExists: "이미 등록된 기업입니다.",
    companySaved: "기업을 저장했습니다.",
    companyDeleted: "기업을 삭제했습니다. 자산과 조사 연결은 유지됩니다.",
    editScope: "범위 편집",
    appendScope: "범위 추가",
    deleteCompany: "기업 삭제",
    companyCount: "자산 수",
    noScope: "범위 규칙 없음",
    selectPage: "현재 페이지 선택",
    archiveSelected: "선택 자산 보관",
    restoreSelected: "선택 자산 복원",
    pageSize: "페이지 크기",
    previous: "이전",
    next: "다음",
    page: "페이지",
    of: "/",
    noCompanies: "등록된 기업이 없습니다.",
    confirmArchive: "선택한 자산을 보관할까요?",
    confirmDeleteCompany: "기업을 삭제할까요? 자산과 조사 기록의 연결은 유지됩니다.",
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
    addCompany: "添加企业",
    registerAsset: "登记资产",
    companies: "企业",
    company: "企业",
    unassigned: "未分配",
    companyName: "企业名称",
    companyScope: "资产范围",
    scopeDescription: "域名、IP 和 CIDR 规则仅用于防御资产分类，不授予测试权限。",
    companyDescription: "创建防御企业并分类域名和 IP 资产。",
    scopeInvalid: "仅输入有效的域名、IP 或 CIDR。",
    companyExists: "企业已存在。",
    companySaved: "企业已保存。",
    companyDeleted: "企业已删除；资产及调查关联保留。",
    editScope: "编辑范围",
    appendScope: "追加范围",
    deleteCompany: "删除企业",
    companyCount: "资产数",
    noScope: "无范围规则",
    selectPage: "选择当前页",
    archiveSelected: "归档所选资产",
    restoreSelected: "恢复所选资产",
    pageSize: "每页行数",
    previous: "上一页",
    next: "下一页",
    page: "页",
    of: "/",
    noCompanies: "尚无企业。",
    confirmArchive: "归档所选资产？",
    confirmDeleteCompany: "删除此企业？资产及调查关联将保留。",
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
    addCompany: "Añadir empresa",
    registerAsset: "Registrar activo",
    companies: "Empresas",
    company: "Empresa",
    unassigned: "Sin asignar",
    companyName: "Nombre de empresa",
    companyScope: "Ámbito de activos",
    scopeDescription: "Las reglas de dominio, IP y CIDR clasifican activos defensivos; no autorizan pruebas.",
    companyDescription: "Cree una empresa defensiva y clasifique sus dominios e IP.",
    scopeInvalid: "Use solo dominios, IP o CIDR válidos.",
    companyExists: "La empresa ya existe.",
    companySaved: "Empresa guardada.",
    companyDeleted: "Empresa eliminada; se conservan los activos y vínculos de investigación.",
    editScope: "Editar ámbito",
    appendScope: "Añadir ámbito",
    deleteCompany: "Eliminar empresa",
    companyCount: "Activos",
    noScope: "Sin reglas de ámbito",
    selectPage: "Seleccionar página",
    archiveSelected: "Archivar seleccionados",
    restoreSelected: "Restaurar seleccionados",
    pageSize: "Filas por página",
    previous: "Anterior",
    next: "Siguiente",
    page: "Página",
    of: "/",
    noCompanies: "Aún no hay empresas.",
    confirmArchive: "¿Archivar los activos seleccionados?",
    confirmDeleteCompany: "¿Eliminar esta empresa? Se conservarán los activos y vínculos de investigación.",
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

type AssetForm = { kind: BlueAssetKind; identifier: string; label: string; notes: string; companyId: string };
const blankForm: AssetForm = { kind: "host", identifier: "", label: "", notes: "", companyId: "" };

export default function BlueAssetsPage() {
  const locale = useActiveLocale();
  const t = copy[locale] ?? copy.en;
  const [assets, setAssets] = React.useState<BlueAsset[]>([]);
  const [companies, setCompanies] = React.useState<BlueCompany[]>([]);
  const [counts, setCounts] = React.useState<Record<string, number>>({});
  const [total, setTotal] = React.useState(0);
  const [loading, setLoading] = React.useState(true);
  const [search, setSearch] = React.useState("");
  const [query, setQuery] = React.useState("");
  const [searchError, setSearchError] = React.useState("");
  const [status, setStatus] = React.useState<"all" | "active" | "archived">("all");
  const [tab, setTab] = React.useState<"company" | "all" | BlueAssetKind>("company");
  const [page, setPage] = React.useState(0);
  const [size, setSize] = React.useState(50);
  const [selectedIds, setSelectedIds] = React.useState<Set<number>>(new Set());
  const [companyOpen, setCompanyOpen] = React.useState(false);
  const [companyName, setCompanyName] = React.useState("");
  const [scopeText, setScopeText] = React.useState("");
  const [companySaving, setCompanySaving] = React.useState(false);
  const [scopeTarget, setScopeTarget] = React.useState<BlueCompany | null>(null);
  const [scopeAppend, setScopeAppend] = React.useState(false);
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
    const filters = { dsl: query, status: status === "all" ? undefined : status };
    Promise.all([
      blueAssetsApi.list({
        ...filters,
        kind: tab === "company" || tab === "all" ? undefined : tab,
        limit: size,
        offset: page * size,
      }),
      blueAssetsApi.counts(filters),
      blueAssetsApi.companies(),
    ])
      .then(([items, meta, companyItems]) => {
        if (!active) return;
        setAssets(items);
        setCounts(meta.counts);
        setTotal(meta.total);
        setCompanies(companyItems);
        setSearchError("");
      })
      .catch((cause: unknown) => {
        const message = cause instanceof Error ? cause.message : t.failed;
        if (query) {
          setSearchError(message);
          setAssets([]);
          setCounts({});
          setTotal(0);
        } else toast.error(message);
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [query, status, tab, page, size, reload, t.failed]);

  const visibleAssets = assets;
  const tabTotal = tab === "all" ? total : tab === "company" ? companies.length : (counts[tab] ?? 0);
  const parsedScope = React.useMemo(() => parseCompanyScopeText(scopeText), [scopeText]);
  const invalidBlueScope =
    parsedScope.errors.length > 0 || parsedScope.rules.some((rule) => !["domain", "ip", "cidr"].includes(rule.kind));
  const scopeInputs: BlueScopeInput[] = parsedScope.rules.map((rule) => ({ kind: rule.kind, value: rule.value }));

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

  function openForm(asset?: BlueAsset, companyID?: number) {
    setEditing(asset ?? null);
    setForm(
      asset
        ? {
            kind: asset.kind,
            identifier: asset.identifier,
            label: asset.label,
            notes: asset.notes,
            companyId: asset.company_id ? String(asset.company_id) : "",
          }
        : { ...blankForm, companyId: companyID ? String(companyID) : "" },
    );
    setFormOpen(true);
  }

  async function saveAsset(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!form.identifier.trim() || !form.label.trim()) return;
    setSaving(true);
    try {
      const payload = {
        kind: form.kind,
        identifier: form.identifier.trim(),
        label: form.label.trim(),
        notes: form.notes.trim(),
      };
      const asset = editing
        ? await blueAssetsApi.patch(editing.id, {
            ...payload,
            ...(form.companyId !== String(editing.company_id ?? "")
              ? form.companyId
                ? { company_id: Number(form.companyId) }
                : { unassign_company: true }
              : {}),
          })
        : await blueAssetsApi.create({ ...payload, ...(form.companyId ? { company_id: Number(form.companyId) } : {}) });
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

  async function saveCompany() {
    if (!companyName.trim() || invalidBlueScope) return;
    setCompanySaving(true);
    try {
      await blueAssetsApi.createCompany(companyName.trim(), scopeInputs);
      setCompanyOpen(false);
      setCompanyName("");
      setScopeText("");
      setReload((value) => value + 1);
      toast.success(t.companySaved);
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : t.failed);
    } finally {
      setCompanySaving(false);
    }
  }

  async function saveCompanyScope() {
    if (!scopeTarget || invalidBlueScope) return;
    setCompanySaving(true);
    try {
      if (scopeAppend) await blueAssetsApi.appendCompanyScope(scopeTarget.id, scopeInputs);
      else await blueAssetsApi.replaceCompanyScope(scopeTarget.id, scopeInputs);
      setScopeTarget(null);
      setScopeText("");
      setReload((value) => value + 1);
      toast.success(t.companySaved);
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : t.failed);
    } finally {
      setCompanySaving(false);
    }
  }

  async function deleteCompany(company: BlueCompany) {
    if (!window.confirm(t.confirmDeleteCompany)) return;
    try {
      await blueAssetsApi.deleteCompany(company.id);
      setReload((value) => value + 1);
      toast.success(t.companyDeleted);
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : t.failed);
    }
  }

  async function archiveSelected() {
    if (!window.confirm(status === "archived" ? t.restoreSelected + "?" : t.confirmArchive)) return;
    try {
      await Promise.all(
        Array.from(selectedIds).map((id) =>
          blueAssetsApi.patch(id, { status: status === "archived" ? "active" : "archived" }),
        ),
      );
      setSelectedIds(new Set());
      setReload((value) => value + 1);
      toast.success(t.saved);
    } catch (cause) {
      toast.error(cause instanceof Error ? cause.message : t.failed);
    }
  }

  return (
    <div className="flex h-[calc(100vh-6rem)] min-h-0 flex-col gap-4">
      <div className="flex items-center justify-between gap-4">
        <h1 className="text-xl font-semibold tracking-tight">{t.title}</h1>
        <div className="flex items-center gap-3">
          <span className="text-sm text-muted-foreground">
            {t.total} <span className="tabular-nums">{total}</span>
          </span>
          {selectedIds.size > 0 && (
            <Button size="sm" variant="outline" onClick={() => void archiveSelected()}>
              <Archive className="size-4" />
              {status === "archived" ? t.restoreSelected : t.archiveSelected} ({selectedIds.size})
            </Button>
          )}
          <Button variant="outline" size="sm" onClick={() => setReload((value) => value + 1)} disabled={loading}>
            <RefreshCw className={loading ? "size-4 animate-spin" : "size-4"} />
            {t.refresh}
          </Button>
          <Button size="sm" onClick={() => setCompanyOpen(true)}>
            <BuildingIcon className="size-4" />
            {t.addCompany}
          </Button>
        </div>
      </div>

      <Tabs
        value={tab}
        onValueChange={(value) => {
          setTab(value as typeof tab);
          setPage(0);
          setSelectedIds(new Set());
        }}
        className="flex min-h-0 flex-1 flex-col gap-4"
      >
        <div className="overflow-x-auto overflow-y-hidden">
          <TabsList>
            <TabsTrigger value="company">
              <BuildingIcon className="size-3.5" />
              {t.companies}
              <span className="ml-1 tabular-nums text-muted-foreground">{companies.length}</span>
            </TabsTrigger>
            <TabsTrigger value="all">
              <ShieldIcon className="size-3.5" />
              {t.all}
              <span className="ml-1 tabular-nums text-muted-foreground">{total}</span>
            </TabsTrigger>
            {KINDS.map((item) => (
              <TabsTrigger key={item} value={item}>
                {item === "domain" ? (
                  <GlobeIcon className="size-3.5" />
                ) : item === "ip" ? (
                  <HardDriveIcon className="size-3.5" />
                ) : (
                  <ServerIcon className="size-3.5" />
                )}
                {t.kinds[item]}
                <span className="ml-1 tabular-nums text-muted-foreground">{counts[item] ?? 0}</span>
              </TabsTrigger>
            ))}
          </TabsList>
        </div>
        {tab === "company" ? (
          <div className="flex min-h-0 flex-1 flex-col gap-2">
            <div className="flex justify-end">
              <Button variant="outline" size="sm" onClick={() => openForm()}>
                <Plus className="size-4" />
                {t.registerAsset}
              </Button>
            </div>
            <Card className="flex min-h-0 flex-1 flex-col overflow-hidden py-0">
              <div className="min-h-0 flex-1 overflow-auto">
                <Table>
                  <TableHeader className="sticky top-0 z-10 bg-card">
                    <TableRow>
                      <TableHead>{t.companyName}</TableHead>
                      <TableHead className="w-24 text-right">{t.companyCount}</TableHead>
                      <TableHead>{t.companyScope}</TableHead>
                      <TableHead className="w-64 text-right">{t.actions}</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {companies.map((company) => (
                      <TableRow key={company.id}>
                        <TableCell>
                          <div className="flex items-center gap-2">
                            <Avatar className="size-7 shrink-0">
                              <AvatarFallback className="text-xs">
                                {(company.name.trim()[0] ?? "?").toUpperCase()}
                              </AvatarFallback>
                            </Avatar>
                            <span className="font-medium">{company.name}</span>
                          </div>
                        </TableCell>
                        <TableCell className="text-right tabular-nums">{company.asset_count}</TableCell>
                        <TableCell>
                          <div className="flex flex-wrap gap-1">
                            {company.scope.length ? (
                              company.scope.map((rule) => (
                                <Badge key={rule.id} variant="secondary" className="font-mono text-[11px]">
                                  {rule.raw}
                                </Badge>
                              ))
                            ) : (
                              <span className="text-xs text-muted-foreground">{t.noScope}</span>
                            )}
                          </div>
                        </TableCell>
                        <TableCell className="text-right">
                          <div className="flex justify-end gap-1">
                            <Button variant="ghost" size="sm" onClick={() => openForm(undefined, company.id)}>
                              {t.registerAsset}
                            </Button>
                            <Button
                              variant="outline"
                              size="sm"
                              className="h-7"
                              onClick={() => {
                                setScopeTarget(company);
                                setScopeAppend(false);
                                setScopeText(company.scope.map((rule) => rule.raw).join("\n"));
                              }}
                            >
                              {t.editScope}
                            </Button>
                            <Button
                              variant="outline"
                              size="sm"
                              className="h-7"
                              onClick={() => {
                                setScopeTarget(company);
                                setScopeAppend(true);
                                setScopeText("");
                              }}
                            >
                              {t.appendScope}
                            </Button>
                            <Button variant="ghost" size="sm" onClick={() => void deleteCompany(company)}>
                              {t.deleteCompany}
                            </Button>
                          </div>
                        </TableCell>
                      </TableRow>
                    ))}
                    {!companies.length && (
                      <TableRow>
                        <TableCell colSpan={4} className="py-10 text-center text-muted-foreground">
                          {t.noCompanies}
                        </TableCell>
                      </TableRow>
                    )}
                  </TableBody>
                </Table>
              </div>
            </Card>
          </div>
        ) : null}
        {tab !== "company" && (
          <div className="flex flex-wrap items-center gap-2">
            <div className="max-w-lg flex-1">
              <AssetDslSearch
                query={search}
                onChange={(value) => {
                  setSearch(value);
                  setPage(0);
                  setSelectedIds(new Set());
                }}
                loading={loading}
                error={searchError}
                count={tabTotal}
                mode="blue"
                placeholder={t.search}
                fieldDescriptions={{
                  kind: t.kind,
                  identifier: t.identifier,
                  label: t.label,
                  notes: t.notes,
                  status: t.status,
                  company: t.company,
                  company_id: t.company,
                }}
              />
            </div>
            <select
              value={status}
              onChange={(event) => {
                setStatus(event.target.value as typeof status);
                setPage(0);
                setSelectedIds(new Set());
              }}
              className="h-8 rounded-md border border-input bg-background px-3 text-sm"
            >
              <option value="all">{t.all}</option>
              <option value="active">{t.active}</option>
              <option value="archived">{t.archived}</option>
            </select>
            <Button variant="outline" size="sm" onClick={() => openForm()}>
              <Plus className="size-4" />
              {t.registerAsset}
            </Button>
          </div>
        )}
        {tab !== "company" && (
          <Card className="flex min-h-0 flex-1 flex-col overflow-hidden py-0">
            <div className="min-h-0 flex-1 overflow-auto">
              <Table>
                <TableHeader className="sticky top-0 z-10 bg-card">
                  <TableRow>
                    <TableHead className="w-10">
                      <input
                        type="checkbox"
                        aria-label={t.selectPage}
                        checked={visibleAssets.length > 0 && visibleAssets.every((asset) => selectedIds.has(asset.id))}
                        onChange={(event) =>
                          setSelectedIds(
                            event.target.checked ? new Set(visibleAssets.map((asset) => asset.id)) : new Set(),
                          )
                        }
                      />
                    </TableHead>
                    <TableHead>{t.label}</TableHead>
                    <TableHead>{t.identifier}</TableHead>
                    <TableHead>{t.company}</TableHead>
                    <TableHead className="w-36">{t.kind}</TableHead>
                    <TableHead className="w-28">{t.status}</TableHead>
                    <TableHead className="w-40">{t.updated}</TableHead>
                    <TableHead className="w-24 text-right">{t.actions}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {loading ? (
                    <TableRow>
                      <TableCell colSpan={8} className="py-12 text-center">
                        <BlueLoading label={t.loading} />
                      </TableCell>
                    </TableRow>
                  ) : null}
                  {!loading && visibleAssets.length === 0 ? (
                    <TableRow>
                      <TableCell colSpan={8} className="py-12 text-center text-sm text-muted-foreground">
                        {t.empty}
                      </TableCell>
                    </TableRow>
                  ) : null}
                  {visibleAssets.map((asset) => (
                    <TableRow key={asset.id} className="cursor-pointer" onClick={() => void selectAsset(asset.id)}>
                      <TableCell onClick={(event) => event.stopPropagation()}>
                        <input
                          type="checkbox"
                          aria-label={`${t.selectPage}: ${asset.label}`}
                          checked={selectedIds.has(asset.id)}
                          onChange={(event) =>
                            setSelectedIds((previous) => {
                              const next = new Set(previous);
                              if (event.target.checked) next.add(asset.id);
                              else next.delete(asset.id);
                              return next;
                            })
                          }
                        />
                      </TableCell>
                      <TableCell className="font-medium">{asset.label || "—"}</TableCell>
                      <TableCell className="font-mono text-xs">{asset.identifier}</TableCell>
                      <TableCell>
                        {companies.find((company) => company.id === asset.company_id)?.name ?? t.unassigned}
                      </TableCell>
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
        )}
        {tab !== "company" && (
          <div className="flex flex-wrap items-center justify-end gap-2 text-sm">
            <span>
              {t.page} {page + 1} {t.of} {Math.max(1, Math.ceil(tabTotal / size))}
            </span>
            <label>
              {t.pageSize}
              <select
                className="ml-2 rounded border bg-background px-2 py-1"
                value={size}
                onChange={(event) => {
                  setSize(Number(event.target.value));
                  setPage(0);
                  setSelectedIds(new Set());
                }}
              >
                <option value={25}>25</option>
                <option value={50}>50</option>
                <option value={100}>100</option>
                <option value={200}>200</option>
              </select>
            </label>
            <Button
              variant="outline"
              size="sm"
              disabled={page === 0}
              onClick={() => {
                setPage((value) => value - 1);
                setSelectedIds(new Set());
              }}
            >
              {t.previous}
            </Button>
            <Button
              variant="outline"
              size="sm"
              disabled={(page + 1) * size >= tabTotal}
              onClick={() => {
                setPage((value) => value + 1);
                setSelectedIds(new Set());
              }}
            >
              {t.next}
            </Button>
          </div>
        )}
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

      <Sheet open={companyOpen} onOpenChange={setCompanyOpen}>
        <SheetContent className="w-full! max-w-none! gap-0 p-0 sm:w-[520px]! sm:max-w-[520px]!">
          <SheetHeader className="border-b p-6">
            <SheetTitle>{t.addCompany}</SheetTitle>
            <SheetDescription>{t.companyDescription}</SheetDescription>
          </SheetHeader>
          <div className="flex-1 space-y-5 overflow-y-auto p-6">
            <div className="space-y-2">
              <Label htmlFor="blue-company-name">{t.companyName}</Label>
              <Input
                id="blue-company-name"
                value={companyName}
                onChange={(event) => setCompanyName(event.target.value)}
              />
            </div>
            <ScopeTextEditor
              id="blue-company-scope"
              value={scopeText}
              onValueChange={setScopeText}
              parsed={parsedScope}
              label={t.companyScope}
              description={t.scopeDescription}
            />
            {invalidBlueScope && <p className="text-sm text-destructive">{t.scopeInvalid}</p>}
          </div>
          <SheetFooter className="flex-row justify-end gap-2 border-t p-4">
            <Button variant="outline" onClick={() => setCompanyOpen(false)}>
              {t.cancel}
            </Button>
            <Button
              onClick={() => void saveCompany()}
              disabled={companySaving || !companyName.trim() || invalidBlueScope}
            >
              {companySaving ? t.saving : t.save}
            </Button>
          </SheetFooter>
        </SheetContent>
      </Sheet>

      <Dialog
        open={scopeTarget !== null}
        onOpenChange={(open) => {
          if (!open) setScopeTarget(null);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{scopeAppend ? t.appendScope : t.editScope}</DialogTitle>
            <DialogDescription>{t.scopeDescription}</DialogDescription>
          </DialogHeader>
          <ScopeTextEditor
            id="blue-edit-company-scope"
            value={scopeText}
            onValueChange={setScopeText}
            parsed={parsedScope}
            label={t.companyScope}
            description={t.scopeDescription}
          />
          {invalidBlueScope && <p className="text-sm text-destructive">{t.scopeInvalid}</p>}
          <DialogFooter>
            <Button variant="outline" onClick={() => setScopeTarget(null)}>
              {t.cancel}
            </Button>
            <Button onClick={() => void saveCompanyScope()} disabled={companySaving || invalidBlueScope}>
              {companySaving ? t.saving : t.save}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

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
            <div className="space-y-1.5">
              <Label htmlFor="blue-asset-company">{t.company}</Label>
              <select
                id="blue-asset-company"
                className="h-9 w-full rounded-md border border-input bg-background px-3 text-sm"
                value={form.companyId}
                onChange={(event) => setForm({ ...form, companyId: event.target.value })}
              >
                <option value="">{t.unassigned}</option>
                {companies.map((company) => (
                  <option key={company.id} value={company.id}>
                    {company.name}
                  </option>
                ))}
              </select>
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
