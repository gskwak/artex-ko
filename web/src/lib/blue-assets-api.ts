import { type BlueAction, type BlueCase, type BlueEvent, blueRequest } from "@/lib/blue-api";

export type BlueAssetKind = "host" | "ip" | "domain" | "service" | "application" | "other";
export type BlueAssetStatus = "active" | "archived";

export interface BlueAsset {
  id: number;
  kind: BlueAssetKind;
  identifier: string;
  label: string;
  status: BlueAssetStatus;
  notes: string;
  company_id?: number | null;
  company_source?: "explicit" | "scope";
  created_at: string;
  updated_at: string;
}

export type BlueCaseAsset = BlueAsset & { explicit_link: boolean };
export type BlueAssetEvent = BlueEvent & { asset_id?: number | null };
export type BlueAssetAction = BlueAction & { asset_id?: number | null };

export interface BlueAssetActivity {
  cases: BlueCase[];
  events: BlueAssetEvent[];
  actions: BlueAssetAction[];
  case_count?: number;
  event_count?: number;
  action_count?: number;
}

export interface BlueAssetAgent {
  id: number;
  asset_id: number;
  status: "active" | "revoked";
  online: boolean;
  hostname: string;
  os: string;
  version: string;
  interfaces: unknown[];
  last_seen_at?: string | null;
  revoked_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface BlueEnrollmentToken {
  id: number;
  asset_id: number;
  token: string;
  expires_at: string;
}

export interface BlueAgentCredential {
  agent: BlueAssetAgent;
  credential: string;
}

export interface BlueCollectionConfig {
  id: number;
  asset_id: number;
  kind: "log" | "packet";
  version: number;
  spec: Record<string, unknown>;
  created_by: "human" | "agent-draft";
  approved_at?: string | null;
  created_at: string;
}

export interface BlueSuggestion {
  id: number;
  asset_id: number;
  validation_run_id?: number | null;
  kind: "rule" | "filter";
  status: "pending" | "approved" | "rejected";
  draft: Record<string, unknown>;
  test_result: Record<string, unknown>;
  rule_id?: number;
  collection_config_id?: number;
  decision_note: string;
  created_at: string;
  decided_at?: string | null;
}

export interface BlueSuggestionRun {
  suggestions: BlueSuggestion[];
  warnings: string[];
}

export interface BluePcapFile {
  id: number;
  request_id: number;
  asset_id: number;
  case_id?: number | null;
  start_at: string;
  end_at: string;
  size: number;
  sha256: string;
  created_at: string;
}

export interface BluePcapRequest {
  id: number;
  asset_id: number;
  case_id?: number | null;
  start_at: string;
  end_at: string;
  status: "pending" | "uploaded" | "expired";
  created_at: string;
  fulfilled_at?: string | null;
}

export interface BlueValidationRun {
  id: number;
  asset_id: number;
  red_task_id: number;
  baseline_run_id?: number | null;
  start_at: string;
  end_at: string;
  total_steps: number;
  detected_steps: number;
  baseline_total_steps?: number | null;
  baseline_detected_steps?: number | null;
  created_at: string;
}

export interface BlueValidationStep {
  id: number;
  run_id: number;
  red_intent_id: number;
  title: string;
  start_at: string;
  end_at: string;
  detected: boolean;
  alert_ids: number[];
  event_ids: number[];
}

export interface BlueValidationDetail {
  run: BlueValidationRun;
  steps: BlueValidationStep[];
}

export interface CreateBlueAsset {
  kind: BlueAssetKind;
  identifier: string;
  label: string;
  notes?: string;
  company_id?: number;
}

export type UpdateBlueAsset = Partial<CreateBlueAsset> & { status?: BlueAssetStatus; unassign_company?: boolean };

export interface BlueCompanyScope {
  id: number;
  kind: "domain" | "ip" | "cidr";
  value: string;
  raw: string;
}
export interface BlueCompany {
  id: number;
  name: string;
  scope: BlueCompanyScope[];
  asset_count: number;
  created_at: string;
  updated_at: string;
}
export interface BlueAssetCounts {
  counts: Record<string, number>;
  total: number;
}
export interface BlueScopeInput {
  kind: string;
  value: string;
}

export interface BlueAssetListQuery {
  q?: string;
  dsl?: string;
  status?: BlueAssetStatus;
  limit?: number;
  offset?: number;
  kind?: BlueAssetKind;
  company_id?: number;
}

function listQuery(query?: BlueAssetListQuery): string {
  if (!query) return "";
  const params = new URLSearchParams();
  if (query.q) params.set("q", query.q);
  if (query.dsl) params.set("dsl", query.dsl);
  if (query.status) params.set("status", query.status);
  if (query.limit !== undefined) params.set("limit", String(query.limit));
  if (query.offset !== undefined) params.set("offset", String(query.offset));
  if (query.kind) params.set("kind", query.kind);
  if (query.company_id !== undefined) params.set("company_id", String(query.company_id));
  const value = params.toString();
  return value ? `?${value}` : "";
}

function json(method: "POST" | "PATCH" | "PUT", body: unknown): RequestInit {
  return { method, body: JSON.stringify(body) };
}

async function downloadPcap(id: number): Promise<void> {
  const token = typeof window === "undefined" ? null : window.localStorage.getItem("artex_token");
  const response = await fetch(`/api/blue/pcaps/${id}/download`, {
    headers: token ? { Authorization: `Bearer ${token}` } : {},
  });
  if (!response.ok) throw new Error(`PCAP download failed (${response.status})`);
  const blob = await response.blob();
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = `artex-pcap-${id}.pcap`;
  anchor.click();
  URL.revokeObjectURL(url);
}

/** Blue-owned assets are independent of Red Team task assets. */
export const blueAssetsApi = {
  list: (query?: BlueAssetListQuery) => blueRequest<BlueAsset[]>(`/assets${listQuery(query)}`),
  counts: (query?: Pick<BlueAssetListQuery, "q" | "dsl" | "status" | "company_id">) =>
    blueRequest<BlueAssetCounts>(`/assets/counts${listQuery(query)}`),
  companies: () => blueRequest<BlueCompany[]>("/companies"),
  createCompany: (name: string, scope: BlueScopeInput[]) =>
    blueRequest<BlueCompany>("/companies", json("POST", { name, scope })),
  replaceCompanyScope: (id: number, scope: BlueScopeInput[]) =>
    blueRequest<{ ok: boolean }>(`/companies/${id}/scope`, json("PUT", { scope })),
  appendCompanyScope: (id: number, scope: BlueScopeInput[]) =>
    blueRequest<{ ok: boolean }>(`/companies/${id}/scope`, json("POST", { scope })),
  deleteCompany: (id: number) => blueRequest<{ ok: boolean }>(`/companies/${id}`, { method: "DELETE" }),
  get: (id: number) => blueRequest<BlueAsset>(`/assets/${id}`),
  create: (body: CreateBlueAsset) => blueRequest<BlueAsset>("/assets", json("POST", body)),
  patch: (id: number, body: UpdateBlueAsset) => blueRequest<BlueAsset>(`/assets/${id}`, json("PATCH", body)),
  activity: (id: number) => blueRequest<BlueAssetActivity>(`/assets/${id}/activity`),
  agent: (id: number) => blueRequest<BlueAssetAgent>(`/assets/${id}/agent`),
  createEnrollmentToken: (id: number) =>
    blueRequest<BlueEnrollmentToken>(`/assets/${id}/enrollment-tokens`, json("POST", {})),
  rotateAgentCredential: (id: number) =>
    blueRequest<BlueAgentCredential>(`/assets/${id}/agent/rotate`, json("POST", {})),
  revokeAgent: (id: number) => blueRequest<void>(`/assets/${id}/agent`, { method: "DELETE" }),
  collectionConfig: (id: number, kind: "log" | "packet") =>
    blueRequest<BlueCollectionConfig>(`/assets/${id}/collection/${kind}`),
  putCollectionConfig: (id: number, kind: "log" | "packet", spec: Record<string, unknown>) =>
    blueRequest<BlueCollectionConfig>(`/assets/${id}/collection/${kind}`, json("PUT", { spec })),
  suggestions: (id: number) => blueRequest<BlueSuggestion[]>(`/assets/${id}/suggestions?limit=100`),
  generateSuggestions: (id: number, validationRunID?: number) =>
    blueRequest<BlueSuggestionRun>(
      `/assets/${id}/suggestions`,
      json("POST", { event_limit: 60, ...(validationRunID ? { validation_run_id: validationRunID } : {}) }),
    ),
  decideSuggestion: (id: number, decision: "approved" | "rejected", note = "") =>
    blueRequest<BlueSuggestion>(`/suggestions/${id}/decision`, json("POST", { decision, note })),
  pcapFiles: (id: number) => blueRequest<BluePcapFile[]>(`/assets/${id}/pcaps`),
  casePcapFiles: (id: number) => blueRequest<BluePcapFile[]>(`/cases/${id}/pcaps`),
  requestPcap: (id: number, body: { start_at: string; end_at: string; case_id?: number }) =>
    blueRequest<BluePcapRequest>(`/assets/${id}/pcap-requests`, json("POST", body)),
  downloadPcap,
  validations: (id: number) => blueRequest<BlueValidationRun[]>(`/assets/${id}/validations`),
  validation: (id: number) => blueRequest<BlueValidationDetail>(`/validations/${id}`),
  createValidation: (
    id: number,
    body: { red_task_id: number; baseline_run_id?: number; start_at?: string; end_at?: string },
  ) => blueRequest<BlueValidationDetail>(`/assets/${id}/validations`, json("POST", body)),
  caseAssets: (caseID: number) => blueRequest<BlueCaseAsset[]>(`/cases/${caseID}/assets`),
  linkCaseAsset: (caseID: number, assetID: number) =>
    blueRequest<BlueAsset>(`/cases/${caseID}/assets`, json("POST", { asset_id: assetID })),
  unlinkCaseAsset: (caseID: number, assetID: number) =>
    blueRequest<void>(`/cases/${caseID}/assets/${assetID}`, { method: "DELETE" }),
  assignEventAsset: (eventID: number, assetID: number | null) =>
    blueRequest<BlueAssetEvent>(`/events/${eventID}/asset`, json("PATCH", { asset_id: assetID })),
  proposeCaseAction: (
    caseID: number,
    body: { kind: string; target: string; rationale: string; params?: Record<string, unknown>; asset_id?: number },
  ) => blueRequest<BlueAssetAction>(`/cases/${caseID}/actions`, json("POST", body)),
};
