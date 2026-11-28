/**
 * User-facing Channel Monitor API endpoints
 * Read-only views for end users to inspect channel availability/status.
 */

import { apiClient } from './client'
import type { Provider, MonitorStatus } from './admin/channelMonitor'

export type { Provider, MonitorStatus } from './admin/channelMonitor'

export interface UserMonitorExtraModel {
  model: string
  status: MonitorStatus
  latency_ms: number | null
  availability_7d?: number
}

export interface MonitorTimelinePoint {
  status: MonitorStatus
  latency_ms: number | null
  ping_latency_ms: number | null
  checked_at: string
}

export interface UserMonitorView {
  id: number
  name: string
  provider: Provider
  group_name: string
  primary_model: string
  primary_status: MonitorStatus
  primary_latency_ms: number | null
  primary_ping_latency_ms: number | null
  availability_7d: number
  traffic_metrics?: Partial<Record<'7d' | '15d' | '30d', {
    avg_first_token_ms: number | null
    cache_read_pct: number | null
  }>> | null
  extra_models: UserMonitorExtraModel[]
  timeline: MonitorTimelinePoint[]
}

export interface UserMonitorListResponse {
  items: UserMonitorView[]
}

export interface UserMonitorModelDetail {
  model: string
  latest_status: MonitorStatus
  latest_latency_ms: number | null
  availability_7d: number
  availability_15d: number
  availability_30d: number
  avg_latency_7d_ms: number | null
}

export interface UserMonitorDetail {
  id: number
  name: string
  provider: Provider
  group_name: string
  models: UserMonitorModelDetail[]
}

/**
 * List all monitor views available to the current user.
 */
export async function list(options?: { signal?: AbortSignal }): Promise<UserMonitorListResponse> {
  const { data } = await apiClient.get<UserMonitorListResponse>('/channel-monitors', {
    signal: options?.signal,
  })
  return data
}

/**
 * Get detailed status (multi-window availability + latency) for a single monitor.
 */
export async function status(id: number): Promise<UserMonitorDetail> {
  const { data } = await apiClient.get<UserMonitorDetail>(`/channel-monitors/${id}/status`)
  return data
}

export type GroupMonitorStatus = 'operational' | 'partial' | 'failed' | 'unknown' | 'unmonitored'

export interface GroupMonitorProbe {
  checked_at: string
  status: MonitorStatus
}

export interface UserGroupMonitorView {
  group_id: number
  name: string
  platform: import('@/types').GroupPlatform
  subscription_type: import('@/types').SubscriptionType
  rate_multiplier: number
  user_rate_multiplier: number | null
  peak_rate_enabled: boolean
  peak_start: string
  peak_end: string
  peak_rate_multiplier: number
  status: GroupMonitorStatus
  timeline: (GroupMonitorProbe | { start_at: string; end_at: string; status: GroupMonitorStatus })[]
  probe_metrics?: Partial<Record<'7d' | '15d' | '30d', { avg_first_token_ms: number | null }>> | null
  cache_read_pct_24h?: number | null
  monitors: { monitor_id: number; name: string; traffic_channel_id: number }[]
  traffic_metrics: UserMonitorView['traffic_metrics']
}

export interface UserGroupMonitorListResponse {
  as_of: string
  bucket_seconds: number
  items: UserGroupMonitorView[]
}

export async function listGroups(options?: { signal?: AbortSignal }): Promise<UserGroupMonitorListResponse> {
  const { data } = await apiClient.get<UserGroupMonitorListResponse>('/channel-monitors/groups', {
    signal: options?.signal,
  })
  return data
}

export async function groupMonitorStatus(groupId: number, monitorId: number): Promise<UserMonitorDetail> {
  const { data } = await apiClient.get<UserMonitorDetail>(`/channel-monitors/groups/${groupId}/monitors/${monitorId}/status`)
  return data
}

export const channelMonitorUserAPI = {
  list,
  status,
  listGroups,
  groupMonitorStatus,
}

export default channelMonitorUserAPI
