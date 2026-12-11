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
import dayjs, { type Dayjs } from 'dayjs'

import type { ReconciliationPeriodType } from './api'

export interface ReconciliationRange {
  start: number
  end: number
}

/**
 * Build a second-based range for the requested period. Every preset starts at
 * the beginning of its calendar window and ends at the current time; custom
 * ranges start at the selected day's 00:00 and end at its 23:59:59.
 *
 * Returns null when the custom dates are missing, invalid or reversed.
 */
export function buildReconciliationRange(
  type: ReconciliationPeriodType,
  customStart?: string,
  customEnd?: string
): ReconciliationRange | null {
  const now = dayjs()
  let start: Dayjs
  let end: Dayjs = now

  switch (type) {
    case 'today':
      start = now.startOf('day')
      break
    case 'week':
      // Monday-based week without relying on the isoWeek plugin.
      start = now.startOf('day').subtract((now.day() + 6) % 7, 'day')
      break
    case 'month':
      start = now.startOf('month')
      break
    case 'year':
      start = now.startOf('year')
      break
    case 'custom': {
      if (!customStart || !customEnd) return null
      const startDate = dayjs(customStart).startOf('day')
      const endDate = dayjs(customEnd).endOf('day')
      if (!startDate.isValid() || !endDate.isValid()) return null
      if (endDate.valueOf() < startDate.valueOf()) return null
      start = startDate
      end = endDate
      break
    }
  }

  const startSeconds = start.unix()
  const endSeconds = Math.min(end.unix(), now.unix())
  if (endSeconds < startSeconds) return null

  return { start: startSeconds, end: endSeconds }
}
