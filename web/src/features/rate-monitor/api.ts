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

import type {
  RateMonitorChanges,
  RateMonitorChangesQuery,
  RateMonitorChannel,
  RateMonitorCredentialUpdate,
  RateMonitorHistoryPoint,
  RateMonitorSettings,
  RateMonitorSettingsUpdate,
  RateMonitorVerifyResult,
} from './types'

interface ApiEnvelope<T> {
  success: boolean
  data: T
}

const SETTINGS_PATH = '/api/channel/rate-monitor/settings'

export async function getRateMonitorSettings(
  signal?: AbortSignal
): Promise<RateMonitorSettings> {
  const res = await api.get<ApiEnvelope<RateMonitorSettings>>(SETTINGS_PATH, {
    signal,
  })
  return requireServerSuccess(res.data).data
}

export async function saveRateMonitorSettings(
  payload: RateMonitorSettingsUpdate
): Promise<void> {
  const res = await api.put(SETTINGS_PATH, payload)
  requireServerSuccess(res.data)
}

/** Stores the upstream account of one channel; the password is never echoed. */
export async function saveRateMonitorCredential(
  payload: RateMonitorCredentialUpdate
): Promise<void> {
  const res = await api.post('/api/channel/rate-monitor/credentials', payload)
  requireServerSuccess(res.data)
}

export async function verifyRateMonitorChannel(
  channelId: number
): Promise<RateMonitorVerifyResult> {
  const res = await api.post<ApiEnvelope<RateMonitorVerifyResult>>(
    '/api/channel/rate-monitor/verify',
    { channel_id: channelId }
  )
  return requireServerSuccess(res.data).data
}

export async function refreshRateMonitor(): Promise<RateMonitorChannel[]> {
  const res = await api.post<ApiEnvelope<{ channels: RateMonitorChannel[] }>>(
    '/api/channel/rate-monitor/refresh'
  )
  return requireServerSuccess(res.data).data.channels
}

export async function getRateMonitorChanges(
  query: RateMonitorChangesQuery,
  signal?: AbortSignal
): Promise<RateMonitorChanges> {
  const res = await api.get<ApiEnvelope<RateMonitorChanges>>(
    '/api/channel/rate-monitor/changes',
    {
      params: {
        start_date: query.startDate,
        end_date: query.endDate,
        channel_id: query.channelId ?? undefined,
        page: query.page,
        page_size: query.pageSize,
      },
      signal,
    }
  )
  return requireServerSuccess(res.data).data
}

export async function getRateMonitorHistory(
  channelId: number,
  groupId: string,
  signal?: AbortSignal
): Promise<RateMonitorHistoryPoint[]> {
  const res = await api.get<
    ApiEnvelope<{ items: RateMonitorHistoryPoint[] }>
  >('/api/channel/rate-monitor/history', {
    params: { channel_id: channelId, group_id: groupId },
    signal,
  })
  return requireServerSuccess(res.data).data.items
}
