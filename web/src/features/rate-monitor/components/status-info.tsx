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

import type { RateMonitorStatus } from '../types'

interface RateStatusProps {
  status: RateMonitorStatus
}

/** Short state of one channel's upstream account. */
export function RateStatusBadge(props: RateStatusProps) {
  const { t } = useTranslation()

  if (props.status === 'ok') {
    return (
      <Badge
        variant='outline'
        className='border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
      >
        {t('Authorized')}
      </Badge>
    )
  }
  if (props.status === 'need_reauth') {
    return <Badge variant='warning'>{t('Reauthorization required')}</Badge>
  }
  if (props.status === 'no_permission') {
    return (
      <Badge variant='destructive'>{t('No permission to read group rates')}</Badge>
    )
  }
  return <Badge variant='secondary'>{t('Monitoring disabled')}</Badge>
}

/** What the state means and what the operator can do about it. */
export function RateStatusDescription(props: RateStatusProps) {
  const { t } = useTranslation()

  if (props.status === 'ok') {
    return t('The upstream account can read the group rates of this channel.')
  }
  if (props.status === 'need_reauth') {
    return t(
      'The stored login expired or the password changed. Save the upstream account and password again.'
    )
  }
  if (props.status === 'no_permission') {
    return t(
      'The account signs in but cannot read group rates. Ask the upstream to grant that permission.'
    )
  }
  return t('This channel is not collected until monitoring is enabled for it.')
}
