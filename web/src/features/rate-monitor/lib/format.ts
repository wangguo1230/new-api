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
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'
import { formatCurrencyFromUSD } from '@/lib/currency'
import { formatPercent, formatTimestampToDate } from '@/lib/format'

export interface RateFormatters {
  formatMultiplier: (value: number) => string
  formatAmount: (value: number | null | undefined) => string
  formatDelta: (value: number) => string
  formatTime: (value: number | null | undefined) => string
}

/** Minimum alert change of one channel; an empty input means 0 (any change). */
export function parseChannelMinChange(value: string): number | null {
  const trimmed = value.trim()
  if (trimmed === '') return 0
  const parsed = Number(trimmed)
  if (!Number.isFinite(parsed) || parsed < 0) return null
  return parsed
}

/**
 * A rate keeps up to six decimals so a small upstream price change stays
 * visible; `formatNumber` caps at two decimals and would hide it.
 */
export function useRateFormatters(): RateFormatters {
  const { i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage ?? i18n.language)

  return useMemo(() => {
    const multiplier = new Intl.NumberFormat(locale, {
      maximumFractionDigits: 6,
    })
    return {
      formatMultiplier: (value: number) => multiplier.format(value),
      formatAmount: (value: number | null | undefined) =>
        formatCurrencyFromUSD(value, {
          digitsLarge: 2,
          digitsSmall: 4,
          abbreviate: false,
          locale,
        }),
      formatDelta: (value: number) =>
        `${value > 0 ? '+' : ''}${formatPercent(value)}`,
      formatTime: (value: number | null | undefined) =>
        formatTimestampToDate(value ?? undefined),
    }
  }, [locale])
}
