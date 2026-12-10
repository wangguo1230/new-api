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
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import type { RankingPeriod } from '../types'

const PERIODS: { id: RankingPeriod; labelKey: string }[] = [
  { id: 'today', labelKey: 'Today' },
  { id: 'week', labelKey: 'Week' },
  { id: 'month', labelKey: 'Month' },
  { id: 'year', labelKey: 'Year' },
]

type RankingsHeroProps = {
  period: RankingPeriod
  onPeriodChange: (period: RankingPeriod) => void
}

export function RankingsHero(props: RankingsHeroProps) {
  const { t } = useTranslation()

  return (
    <section className='flex flex-col justify-between gap-6 pt-4 sm:flex-row sm:items-end'>
      <div className='space-y-3'>
        <div className='rain-gateway-pill inline-flex items-center gap-2 rounded-full px-3.5 py-1 font-mono text-xs font-medium'>
          <span className='size-1.5 rounded-full bg-[#30d3be]' />
          <span>USAGE TELEMETRY</span>
        </div>
        <h1 className='text-[clamp(1.85rem,4vw,2.75rem)] leading-[1.15] font-extrabold tracking-tight'>
          {t('Rankings')}
        </h1>
        <div aria-hidden='true' className='rain-brand-bar' />
        <p className='text-muted-foreground max-w-2xl text-sm leading-relaxed'>
          {t(
            'Discover the most-used models and rising vendors on the platform, updated from live usage data.'
          )}
        </p>
      </div>

      <div
        role='tablist'
        aria-label={t('Period')}
        className='rain-glass-pill inline-flex self-start rounded-2xl p-1 sm:self-auto'
      >
        {PERIODS.map((p) => {
          const isActive = props.period === p.id
          return (
            <button
              key={p.id}
              role='tab'
              type='button'
              aria-selected={isActive}
              onClick={() => props.onPeriodChange(p.id)}
              className={cn(
                'focus-visible:ring-ring/40 rounded-xl px-4 py-1.5 text-xs font-semibold transition-all focus-visible:ring-2 focus-visible:outline-none',
                isActive
                  ? 'rain-btn-fluid'
                  : 'text-muted-foreground hover:text-foreground'
              )}
            >
              {t(p.labelKey)}
            </button>
          )
        })}
      </div>
    </section>
  )
}
