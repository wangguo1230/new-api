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

/** Outcome of the latest login or read of one channel's upstream account. */
export type RateMonitorStatus =
  | 'ok'
  | 'need_reauth'
  | 'no_permission'
  | 'disabled'

/** Upstream product of a monitored channel. */
export type RateMonitorPlatform = 'sub2api' | 'new-api'

/** One monitored channel with the state of its stored upstream account. */
export interface RateMonitorChannel {
  channel_id: number
  channel_name: string
  platform: RateMonitorPlatform
  base_url: string
  account: string
  enabled: boolean
  min_change_percent: number
  has_credential: boolean
  status: RateMonitorStatus
  last_success_at: number | null
  last_error: string
}

/** Site-wide alert rules of the monitor. */
export interface RateMonitorAlertSetting {
  enabled: boolean
  cooldown_minutes: number
}

export interface RateMonitorSettings {
  enabled: boolean
  interval_minutes: number
  window_days: number
  channels: RateMonitorChannel[]
  alert: RateMonitorAlertSetting
}

/** A channel entry as sent back on save; the password is never part of it. */
export interface RateMonitorChannelUpdate {
  channel_id: number
  platform: RateMonitorPlatform
  base_url: string
  account: string
  enabled: boolean
  min_change_percent: number
}

export interface RateMonitorSettingsUpdate {
  enabled: boolean
  interval_minutes: number
  window_days: number
  channels: RateMonitorChannelUpdate[]
  alert: RateMonitorAlertSetting
}

export interface RateMonitorCredentialUpdate {
  channel_id: number
  account: string
  password: string
}

/** One detected change of an upstream group multiplier. */
export interface RateMonitorChange {
  id: number
  channel_id: number
  channel_name: string
  group_id: string
  group_name: string
  old_multiplier: number
  new_multiplier: number
  delta_percent: number
  detected_at: number
  avg_daily_cost: number | null
  daily_impact: number | null
  notified: boolean
}

export interface RateMonitorChanges {
  items: RateMonitorChange[]
  total: number
}

/** One observed multiplier of a group; a deleted row marks a vanished group. */
export interface RateMonitorHistoryPoint {
  multiplier: number
  created_at: number
  deleted: boolean
}

export interface RateMonitorVerifyResult {
  status: RateMonitorStatus
  message: string
}

export interface RateMonitorChangesQuery {
  startDate: string
  endDate: string
  channelId: number | null
  page: number
  pageSize: number
}

/** The channel and group whose multiplier history is shown in the trend. */
export interface RateTrendSelection {
  channelId: number
  channelName: string
  groupId: string
  groupName: string
}
