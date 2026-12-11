/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

export type ReconciliationPeriodType =
  | 'today'
  | 'week'
  | 'month'
  | 'year'
  | 'custom'

export type ReconciliationUpstreamType = 'new-api' | 'sub2api' | 'unknown'

export type ReconciliationStatus = 'exact' | 'estimated' | 'unavailable'

export interface ReconciliationPeriod {
  type: ReconciliationPeriodType
  start: number
  end: number
  timezone: string
}

export interface ReconciliationSummary {
  local_cost: number
  upstream_cost: number
  diff: number
  anomaly_channels: number
  channel_count: number
}

export interface ReconciliationChannel {
  channel_id: number
  channel_name: string
  channel_type: number
  upstream_type: ReconciliationUpstreamType
  local_cost: number
  upstream_cost: number | null
  diff: number | null
  upstream_balance: number | null
  status: ReconciliationStatus
  reason: string
  anomaly: boolean
}

export interface ReconciliationOverview {
  period: ReconciliationPeriod
  summary: ReconciliationSummary
  channels: ReconciliationChannel[]
  generated_at: number
}

export interface ReconciliationDailyPoint {
  date: string
  local_cost: number
  upstream_cost: number | null
  diff: number | null
}

export interface ReconciliationSnapshotInfo {
  available: boolean
  oldest_captured_at: number | null
  newest_captured_at: number | null
}

export interface ReconciliationDetail {
  channel: ReconciliationChannel
  period: ReconciliationPeriod
  daily: ReconciliationDailyPoint[]
  snapshot: ReconciliationSnapshotInfo
  note: string
}

export interface ReconciliationSnapshotCapture {
  queried: number
  succeeded: number
  failed: number
  errors: {
    channel_id: number
    channel_name: string
    error: string
  }[]
}

export interface ReconciliationQuery {
  period: ReconciliationPeriodType
  start: number
  end: number
}

interface ApiEnvelope<T> {
  success: boolean
  data: T
}

export async function getReconciliationOverview(
  params: ReconciliationQuery,
  signal?: AbortSignal
): Promise<ReconciliationOverview> {
  const res = await api.get<ApiEnvelope<ReconciliationOverview>>(
    '/api/channel/reconciliation/overview',
    {
      params: {
        period: params.period,
        start: params.start,
        end: params.end,
      },
      signal,
    }
  )
  return requireServerSuccess(res.data).data
}

export async function getReconciliationDetail(
  channelId: number,
  params: ReconciliationQuery,
  signal?: AbortSignal
): Promise<ReconciliationDetail> {
  const res = await api.get<ApiEnvelope<ReconciliationDetail>>(
    '/api/channel/reconciliation/detail',
    {
      params: {
        channel_id: channelId,
        period: params.period,
        start: params.start,
        end: params.end,
      },
      signal,
    }
  )
  return requireServerSuccess(res.data).data
}

export async function captureReconciliationSnapshot(): Promise<ReconciliationSnapshotCapture> {
  const res = await api.post<ApiEnvelope<ReconciliationSnapshotCapture>>(
    '/api/channel/reconciliation/snapshot'
  )
  return requireServerSuccess(res.data).data
}
