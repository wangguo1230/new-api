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
import { useState } from 'react'

import { useTheme } from '@/context/theme-provider'
import { DEFAULT_LOGO } from '@/lib/constants'
import { cn } from '@/lib/utils'

export interface RainBrandLogoProps {
  variant?: 'horizontal' | 'stacked' | 'mark'
  logoSrc?: string
  siteName?: string
  className?: string
  imgClassName?: string
}

function isRainOrDefaultSiteName(siteName?: string): boolean {
  const normalized = (siteName || '').trim().toLowerCase()
  return (
    !normalized ||
    normalized === 'rainai' ||
    normalized === 'rain ai' ||
    normalized === 'new api' ||
    normalized === 'newapi'
  )
}

/**
 * Renders the flat 2D official RainAI brand mark at its exact 1:1 original
 * proportions (never stretched, cropped, or enclosed in decorative borders).
 * Automatically switches "Rain" to pure white (#FFFFFF) in dark mode, and
 * falls back cleanly to the bundled RainAI mark if a remote custom logo fails.
 */
export function RainBrandLogo(props: RainBrandLogoProps) {
  const { resolvedTheme } = useTheme()
  const [failedLogoSrc, setFailedLogoSrc] = useState<string | null>(null)
  const variant = props.variant ?? 'horizontal'
  const isDark = resolvedTheme === 'dark'

  const rawLogo = (props.logoSrc || '').trim()
  const hasWorkingCustomLogo =
    Boolean(rawLogo) && rawLogo !== DEFAULT_LOGO && failedLogoSrc !== rawLogo
  const useOfficialLockup =
    !hasWorkingCustomLogo && isRainOrDefaultSiteName(props.siteName)

  if (variant === 'mark') {
    const markSrc = hasWorkingCustomLogo ? rawLogo : DEFAULT_LOGO
    return (
      <img
        src={markSrc}
        alt={props.siteName || 'RainAI'}
        onError={() => {
          if (hasWorkingCustomLogo) setFailedLogoSrc(rawLogo)
        }}
        className={cn(
          'size-full object-contain select-none',
          props.imgClassName
        )}
      />
    )
  }

  if (useOfficialLockup) {
    let lockupSrc = isDark
      ? '/rainai-horiz-dark.png'
      : '/rainai-horiz-light.png'
    if (variant === 'stacked') {
      lockupSrc = isDark
        ? '/rainai-stacked-dark.png'
        : '/rainai-stacked-light.png'
    }

    return (
      <img
        src={lockupSrc}
        alt={props.siteName || 'RainAI'}
        className={cn(
          variant === 'stacked' ? 'h-20 w-auto' : 'h-8 w-auto sm:h-9',
          'object-contain select-none',
          props.imgClassName
        )}
      />
    )
  }

  const resolvedIconSrc = hasWorkingCustomLogo ? rawLogo : DEFAULT_LOGO
  const displayName = props.siteName || 'RainAI'

  return (
    <span
      className={cn(
        variant === 'stacked'
          ? 'inline-flex flex-col items-start gap-2.5'
          : 'inline-flex min-w-0 items-center gap-2.5',
        props.className
      )}
    >
      <img
        src={resolvedIconSrc}
        alt={displayName}
        onError={() => {
          if (hasWorkingCustomLogo) setFailedLogoSrc(rawLogo)
        }}
        className={cn(
          variant === 'stacked' ? 'h-12 w-auto' : 'h-7 w-auto',
          'shrink-0 object-contain select-none',
          props.imgClassName
        )}
      />
      <span className='truncate text-base font-bold tracking-tight'>
        {displayName}
      </span>
    </span>
  )
}
