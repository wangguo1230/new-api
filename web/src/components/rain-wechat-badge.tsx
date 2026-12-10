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
import { MessageSquareText } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { cn } from '@/lib/utils'

export const RAINAI_BUSINESS_WECHAT = 'RainAI9988'

export interface RainWechatBadgeProps {
  variant?: 'pill' | 'card' | 'inline'
  className?: string
}

/**
 * Reusable flat 2D frosted badge displaying RainAI's official Business WeChat
 * with one-click clipboard copy via the shared CopyButton primitive.
 */
export function RainWechatBadge(props: RainWechatBadgeProps) {
  const { t } = useTranslation()
  const variant = props.variant ?? 'pill'

  if (variant === 'card') {
    return (
      <div
        className={cn(
          'rain-glass-pill flex flex-wrap items-center justify-between gap-3 rounded-2xl px-4 py-3',
          props.className
        )}
      >
        <div className='flex items-center gap-2.5'>
          <span
            aria-hidden='true'
            className='flex size-8 shrink-0 items-center justify-center rounded-xl bg-[#2864e8]/10 text-[#2864e8] dark:bg-[#30d3be]/15 dark:text-[#30d3be]'
          >
            <MessageSquareText className='size-4' />
          </span>
          <div className='flex flex-col'>
            <span className='text-muted-foreground text-xs'>
              {t('Business WeChat')}
            </span>
            <code className='text-foreground font-mono text-sm font-bold tracking-tight select-all'>
              {RAINAI_BUSINESS_WECHAT}
            </code>
          </div>
        </div>
        <CopyButton
          value={RAINAI_BUSINESS_WECHAT}
          variant='ghost'
          size='sm'
          tooltip={t('Copy WeChat')}
          successTooltip={t('Copied!')}
          className='rain-btn-fluid h-8 rounded-full px-3.5 text-xs font-semibold'
          iconClassName='size-3.5 text-white'
        >
          <span>{t('Copy WeChat')}</span>
        </CopyButton>
      </div>
    )
  }

  if (variant === 'inline') {
    return (
      <span
        className={cn(
          'text-muted-foreground inline-flex items-center gap-1.5 text-xs',
          props.className
        )}
      >
        <span>{t('Business WeChat')}:</span>
        <code className='text-foreground font-mono font-semibold select-all'>
          {RAINAI_BUSINESS_WECHAT}
        </code>
        <CopyButton
          value={RAINAI_BUSINESS_WECHAT}
          tooltip={t('Copy WeChat')}
          successTooltip={t('Copied!')}
          className='size-6'
          iconClassName='size-3'
        />
      </span>
    )
  }

  return (
    <div
      className={cn(
        'rain-glass-pill inline-flex items-center gap-2 rounded-full py-1 pr-1.5 pl-3 text-xs',
        props.className
      )}
    >
      <span className='text-muted-foreground'>{t('Business WeChat')}:</span>
      <code className='text-foreground font-mono font-semibold select-all'>
        {RAINAI_BUSINESS_WECHAT}
      </code>
      <CopyButton
        value={RAINAI_BUSINESS_WECHAT}
        tooltip={t('Copy WeChat')}
        successTooltip={t('Copied!')}
        className='size-6 rounded-full'
        iconClassName='size-3'
      />
    </div>
  )
}
