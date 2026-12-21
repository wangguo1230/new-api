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

import { Badge } from '@/components/ui/badge'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'

interface UnitRateBadgeProps {
  rate: number | undefined
}

/** Marks a channel whose upstream readings were divided by a unit rate. */
export function UnitRateBadge(props: UnitRateBadgeProps) {
  const { t } = useTranslation()
  const rate = props.rate ?? 1
  if (rate <= 1) return null

  return (
    <Tooltip>
      <TooltipTrigger render={<div />}>
        <Badge
          variant='outline'
          className='border-amber-500/40 bg-amber-500/10 text-amber-600 dark:text-amber-400'
        >
          ÷{rate}
        </Badge>
      </TooltipTrigger>
      <TooltipContent>
        {t('Upstream cost divided by {{rate}}', { rate })}
      </TooltipContent>
    </Tooltip>
  )
}

/** Marks a channel without a configured rate, so its readings are used as-is. */
export function MissingUnitRateBadge() {
  const { t } = useTranslation()

  return (
    <Tooltip>
      <TooltipTrigger render={<div />}>
        <Badge variant='outline' className='text-muted-foreground'>
          {t('No face value factor set')}
        </Badge>
      </TooltipTrigger>
      <TooltipContent>
        {t(
          'Upstream readings are used as-is. Set a factor when the upstream credits and bills at a multiple.'
        )}
      </TooltipContent>
    </Tooltip>
  )
}
