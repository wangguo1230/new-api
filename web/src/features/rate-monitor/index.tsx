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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Loader2, RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { getReconciliationUnitRateChannels } from '@/features/reconciliation/api'
import { getServerErrorMessage } from '@/lib/server-error-message'

import { getRateMonitorSettings, refreshRateMonitor } from './api'
import { ChangesPanel } from './components/changes-panel'
import { CredentialsCard } from './components/credentials-card'
import { NotifyCard } from './components/notify-card'
import { RateTrend } from './components/rate-trend'
import { SettingsCard } from './components/settings-card'
import { RATE_MONITOR_QUERY_KEY } from './constants'
import type { RateTrendSelection } from './types'

export function RateMonitorPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [selection, setSelection] = useState<RateTrendSelection | null>(null)

  const settingsQuery = useQuery({
    queryKey: [...RATE_MONITOR_QUERY_KEY, 'settings'],
    retry: false,
    meta: { errorToast: false },
    queryFn: ({ signal }) => getRateMonitorSettings(signal),
  })

  const channelOptionsQuery = useQuery({
    queryKey: [...RATE_MONITOR_QUERY_KEY, 'unit-rate-channels'],
    retry: false,
    meta: { errorToast: false },
    queryFn: ({ signal }) => getReconciliationUnitRateChannels(signal),
  })

  const refreshMutation = useMutation({
    mutationFn: () => refreshRateMonitor(),
    onSuccess: () => {
      toast.success(t('Rate collection finished'))
      void queryClient.invalidateQueries({ queryKey: RATE_MONITOR_QUERY_KEY })
    },
    onError: (error) => {
      toast.error(
        getServerErrorMessage(error, t('Failed to collect upstream rates'))
      )
    },
  })

  const settings = settingsQuery.data
  const channelOptions = channelOptionsQuery.data ?? []

  return (
    <section className='min-h-full py-4'>
      <header className='mb-4 flex flex-wrap items-start justify-between gap-3'>
        <div>
          <h1 className='text-xl font-semibold tracking-tight'>
            {t('Upstream group rate monitor')}
          </h1>
          <p className='text-muted-foreground mt-1 text-sm'>
            {t(
              'Watch the upstream group rate of the monitored channels, record every change and estimate the daily cost impact.'
            )}
          </p>
          <p className='text-muted-foreground/80 text-xs'>
            {t(
              'This monitors the upstream group rate, which is not the upstream face value factor used in channel reconciliation.'
            )}
          </p>
        </div>
        <Button
          type='button'
          onClick={() => refreshMutation.mutate()}
          disabled={refreshMutation.isPending}
        >
          {refreshMutation.isPending ? (
            <Loader2 className='size-4 animate-spin' />
          ) : (
            <RefreshCw className='size-4' />
          )}
          {refreshMutation.isPending ? t('Refreshing') : t('Refresh now')}
        </Button>
      </header>

      <div className='space-y-4'>
        {settingsQuery.isPending && <LoadingState />}

        {settingsQuery.isError && (
          <ErrorState
            title={t('Could not load rate monitor settings')}
            onRetry={() => void settingsQuery.refetch()}
          />
        )}

        {settings != null && (
          <>
            <SettingsCard settings={settings} channelOptions={channelOptions} />
            <CredentialsCard
              channels={settings.channels}
              channelOptions={channelOptions}
            />
          </>
        )}

        <NotifyCard />

        <ChangesPanel
          channels={settings?.channels ?? []}
          selection={selection}
          onSelect={setSelection}
        />

        <RateTrend selection={selection} />
      </div>
    </section>
  )
}
