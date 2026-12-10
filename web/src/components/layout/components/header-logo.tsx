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

import { DEFAULT_LOGO } from '@/lib/constants'
import { cn } from '@/lib/utils'

interface HeaderLogoProps {
  src: string
  alt?: string
  loading: boolean
  logoLoaded: boolean
  className?: string
}

/**
 * Flat 2D header logo with graceful fallback to the bundled RainAI mark
 * whenever a configured external logo URL fails to load.
 */
export function HeaderLogo(props: HeaderLogoProps) {
  const [failedSrc, setFailedSrc] = useState<string | null>(null)
  const rawSrc = (props.src || '').trim()
  const resolvedSrc = rawSrc && failedSrc !== rawSrc ? rawSrc : DEFAULT_LOGO

  return (
    <img
      src={resolvedSrc}
      alt={props.alt ?? 'RainAI'}
      onError={() => {
        if (rawSrc && rawSrc !== DEFAULT_LOGO) {
          setFailedSrc(rawSrc)
        }
      }}
      className={cn(
        'h-7 w-7 object-contain transition-opacity duration-200 select-none',
        !props.loading && (props.logoLoaded || resolvedSrc === DEFAULT_LOGO)
          ? 'opacity-100'
          : 'opacity-0',
        props.className
      )}
    />
  )
}
