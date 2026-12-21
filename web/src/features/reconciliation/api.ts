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

export type ReconciliationUpstreamType = 'new-api' | 'sub2api' | 'unknown'

export type ReconciliationStatus = 'exact' | 'estimated' | 'unavailable'

export interface ReconciliationDailyChannel {
  channel_id: number
  channel_name: string
  channel_type: number
  upstream_type: ReconciliationUpstreamType
  local_cost: number
  upstream_cost: number | null
  profit: number | null
  upstream_balance: number | null
  /** Rate the upstream readings were divided by; 1 means no adjustment. */
  upstream_unit_rate: number
  status: ReconciliationStatus
  reason: string
  balance_low?: boolean
  duplicate_key?: boolean
  duplicate_key_group?: number[]
}

export interface ReconciliationDailySummary {
  local_cost: number
  covered_local_cost: number
  upstream_cost: number
  profit: number
  covered_channels: number
  channel_count: number
  loss_channels: number
  unavailable_channels: number
}

export interface ReconciliationDaily {
  date: string
  is_today: boolean
  timezone: string
  finalized_at: number | null
  summary: ReconciliationDailySummary
  channels: ReconciliationDailyChannel[]
  note: string
  generated_at: number
}

export interface ReconciliationHistoryPoint {
  date: string
  local_cost: number
  upstream_cost: number
  profit: number
  covered_channels: number
  channel_count: number
  finalized: boolean
}

export interface ReconciliationHistorySummary {
  local_cost: number
  upstream_cost: number
  profit: number
  days: number
}

export interface ReconciliationHistory {
  start_date: string
  end_date: string
  days: number
  summary: ReconciliationHistorySummary
  points: ReconciliationHistoryPoint[]
  note: string
  generated_at: number
}

export interface ReconciliationRangeChannel extends ReconciliationDailyChannel {
  covered_days: number
  total_days: number
  exact_days: number
  estimated_days: number
  unavailable_days: number
  key_rotation_count: number
  adjusted: boolean
}

export interface ReconciliationDuplicateKeyGroup {
  channel_ids: number[]
  channel_names: string[]
}

export interface ReconciliationRange {
  start_date: string
  end_date: string
  days: number
  summary: ReconciliationDailySummary
  channels: ReconciliationRangeChannel[]
  duplicate_key_groups: ReconciliationDuplicateKeyGroup[]
  note: string
  generated_at: number
}

export interface ReconciliationCoverage {
  start_date: string
  end_date: string
  total_days: number
  existing_dates: string[]
  completed_dates: string[]
  missing_dates: string[]
}

export interface ReconciliationDifferenceRow {
  date: string
  channel_id: number
  channel_name: string
  upstream_type: ReconciliationUpstreamType
  local_cost: number
  upstream_cost: number | null
  profit: number | null
  status: ReconciliationStatus
  reason: string
  reason_category: string
  note: string
  manual_upstream_cost: number | null
  handled_at: number | null
  upstream_unit_rate: number
  duplicate_key?: boolean
  duplicate_key_group?: number[]
}

export interface ReconciliationDifferences {
  start_date: string
  end_date: string
  threshold: number
  rows: ReconciliationDifferenceRow[]
  pending: number
  generated_at: number
}

export interface ReconciliationDifferenceUpdate {
  date: string
  channel_id: number
  reason_category?: string
  note?: string
  manual_upstream_cost?: number | null
  clear_manual_cost?: boolean
  handled?: boolean | null
}

export interface ReconciliationTaskStatus {
  interval_minutes: number
  last_run_at: number | null
  last_finished_at: number | null
  last_status: string
  last_error: string
  next_run_at: number | null
  recent_failures: number
  running: boolean
}

export type ReconciliationBreakdownDimension = 'model' | 'user' | 'group'

export interface ReconciliationBreakdownRow {
  key: string
  label: string
  local_cost: number
  upstream_cost: number
  profit: number
  share: number
}

export interface ReconciliationBreakdown {
  start_date: string
  end_date: string
  dimension: ReconciliationBreakdownDimension
  channel_id: number
  rows: ReconciliationBreakdownRow[]
  unallocated_upstream: number
  note: string
  generated_at: number
}

export interface ReconciliationKeyHistoryEntry {
  fingerprint: string
  key_masked: string
  first_seen_at: number
  last_seen_at: number
  current: boolean
}

export interface ReconciliationUnitRate {
  channel_id: number
  channel_name: string
  rate: number
}

export interface ReconciliationUnitRateChannel {
  channel_id: number
  channel_name: string
  base_url: string
}

interface ApiEnvelope<T> {
  success: boolean
  data: T
}

export async function getReconciliationDaily(
  date: string,
  signal?: AbortSignal
): Promise<ReconciliationDaily> {
  const res = await api.get<ApiEnvelope<ReconciliationDaily>>(
    '/api/channel/reconciliation/daily',
    { params: { date }, signal }
  )
  return requireServerSuccess(res.data).data
}

export async function getReconciliationHistory(
  startDate: string,
  endDate: string,
  signal?: AbortSignal
): Promise<ReconciliationHistory> {
  const res = await api.get<ApiEnvelope<ReconciliationHistory>>(
    '/api/channel/reconciliation/history',
    { params: { start_date: startDate, end_date: endDate }, signal }
  )
  return requireServerSuccess(res.data).data
}

export async function getReconciliationRange(
  startDate: string,
  endDate: string,
  signal?: AbortSignal
): Promise<ReconciliationRange> {
  const res = await api.get<ApiEnvelope<ReconciliationRange>>(
    '/api/channel/reconciliation/range',
    { params: { start_date: startDate, end_date: endDate }, signal }
  )
  return requireServerSuccess(res.data).data
}

export async function getReconciliationCoverage(
  startDate: string,
  endDate: string,
  signal?: AbortSignal
): Promise<ReconciliationCoverage> {
  const res = await api.get<ApiEnvelope<ReconciliationCoverage>>(
    '/api/channel/reconciliation/coverage',
    { params: { start_date: startDate, end_date: endDate }, signal }
  )
  return requireServerSuccess(res.data).data
}

export async function refreshReconciliationRange(
  startDate: string,
  endDate: string
): Promise<ReconciliationRange> {
  const res = await api.post<ApiEnvelope<ReconciliationRange>>(
    '/api/channel/reconciliation/range/refresh',
    null,
    { params: { start_date: startDate, end_date: endDate } }
  )
  return requireServerSuccess(res.data).data
}

export async function getReconciliationDifferences(
  startDate: string,
  endDate: string,
  threshold: number,
  signal?: AbortSignal
): Promise<ReconciliationDifferences> {
  const res = await api.get<ApiEnvelope<ReconciliationDifferences>>(
    '/api/channel/reconciliation/differences',
    {
      params: { start_date: startDate, end_date: endDate, threshold },
      signal,
    }
  )
  return requireServerSuccess(res.data).data
}

export async function updateReconciliationDifference(
  payload: ReconciliationDifferenceUpdate
): Promise<ReconciliationDifferenceRow> {
  const res = await api.post<ApiEnvelope<ReconciliationDifferenceRow>>(
    '/api/channel/reconciliation/differences',
    payload
  )
  return requireServerSuccess(res.data).data
}

export async function getReconciliationTaskStatus(): Promise<ReconciliationTaskStatus> {
  const res = await api.get<ApiEnvelope<ReconciliationTaskStatus>>(
    '/api/channel/reconciliation/status'
  )
  return requireServerSuccess(res.data).data
}

export async function getReconciliationBreakdown(
  startDate: string,
  endDate: string,
  dimension: ReconciliationBreakdownDimension,
  channelId: number,
  signal?: AbortSignal
): Promise<ReconciliationBreakdown> {
  const res = await api.get<ApiEnvelope<ReconciliationBreakdown>>(
    '/api/channel/reconciliation/breakdown',
    {
      params: {
        start_date: startDate,
        end_date: endDate,
        dimension,
        channel_id: channelId,
      },
      signal,
    }
  )
  return requireServerSuccess(res.data).data
}

export async function getReconciliationKeyHistory(
  channelId: number,
  signal?: AbortSignal
): Promise<ReconciliationKeyHistoryEntry[]> {
  const res = await api.get<ApiEnvelope<ReconciliationKeyHistoryEntry[]>>(
    '/api/channel/reconciliation/keys',
    { params: { channel_id: channelId }, signal }
  )
  return requireServerSuccess(res.data).data
}

export async function downloadReconciliationCsv(
  startDate: string,
  endDate: string
): Promise<Blob> {
  const res = await api.get<Blob>('/api/channel/reconciliation/export', {
    params: { start_date: startDate, end_date: endDate },
    responseType: 'blob',
  })
  return res.data
}

export async function getReconciliationUnitRates(
  signal?: AbortSignal
): Promise<ReconciliationUnitRate[]> {
  const res = await api.get<ApiEnvelope<ReconciliationUnitRate[]>>(
    '/api/channel/reconciliation/unit-rates',
    { signal }
  )
  return requireServerSuccess(res.data).data
}

export async function saveReconciliationUnitRates(
  rates: ReconciliationUnitRate[]
): Promise<ReconciliationUnitRate[]> {
  const res = await api.put<ApiEnvelope<ReconciliationUnitRate[]>>(
    '/api/channel/reconciliation/unit-rates',
    { rates }
  )
  return requireServerSuccess(res.data).data
}

export async function getReconciliationUnitRateChannels(
  signal?: AbortSignal
): Promise<ReconciliationUnitRateChannel[]> {
  const res = await api.get<ApiEnvelope<ReconciliationUnitRateChannel[]>>(
    '/api/channel/reconciliation/unit-rate-channels',
    { signal }
  )
  return requireServerSuccess(res.data).data
}
