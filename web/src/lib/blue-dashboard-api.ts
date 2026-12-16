import { blueRequest } from "@/lib/blue-api";

export interface BlueDashboardStats {
  task_count: number;
  active_task_count: number;
  blocked_task_count: number;
  completed_task_count: number;
  asset_count: number;
  traffic_count: number;
  online_packet_agents: number;
  confirmed_case_count: number;
  critical_case_count: number;
  high_case_count: number;
  medium_case_count: number;
  low_case_count: number;
  info_case_count: number;
}

export interface BlueTokenBucket {
  profile_name: string;
  calls: number;
  input: number;
  output: number;
  cache_read: number;
  cache_write: number;
}

export interface BlueTokenDay extends BlueTokenBucket {
  date: string;
}

export interface BlueTokenUsage {
  by_profile: BlueTokenBucket[];
  daily: BlueTokenDay[];
}

export const blueDashboardApi = {
  stats: () => blueRequest<BlueDashboardStats>("/dashboard/stats"),
  tokens: (source: "usage" | "records") =>
    blueRequest<BlueTokenUsage>(`/dashboard/tokens?source=${source}`),
};
