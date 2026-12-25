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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2, Settings2 } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { IconBadge } from '@/components/ui/icon-badge'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import type { ReconciliationUnitRateChannel } from '@/features/reconciliation/api'
import { getServerErrorMessage } from '@/lib/server-error-message'

import { saveRateMonitorSettings } from '../api'
import { RATE_MONITOR_QUERY_KEY } from '../constants'
import { parseChannelMinChange } from '../lib/format'
import type { RateMonitorSettings } from '../types'
import { ChannelWhitelist, type ChannelDraft } from './channel-whitelist'

interface SettingsCardProps {
  settings: RateMonitorSettings
  channelOptions: ReconciliationUnitRateChannel[]
}

function toDrafts(settings: RateMonitorSettings): ChannelDraft[] {
  return settings.channels.map((channel) => ({
    channelId: channel.channel_id,
    channelName: channel.channel_name,
    platform: channel.platform,
    baseUrl: channel.base_url,
    account: channel.account,
    enabled: channel.enabled,
    minChangePercent: String(channel.min_change_percent ?? 0),
  }))
}

/** A whole number inside the accepted range, or null when unusable. */
function parseBoundedInt(
  value: string,
  min: number,
  max: number
): number | null {
  const trimmed = value.trim()
  if (trimmed === '') return null
  const parsed = Number(trimmed)
  if (!Number.isInteger(parsed) || parsed < min || parsed > max) return null
  return parsed
}

export function SettingsCard(props: SettingsCardProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const initialized = useRef(false)

  const [enabled, setEnabled] = useState(props.settings.enabled)
  const [intervalInput, setIntervalInput] = useState(
    String(props.settings.interval_minutes)
  )
  const [windowInput, setWindowInput] = useState(
    String(props.settings.window_days)
  )
  const [alertEnabled, setAlertEnabled] = useState(props.settings.alert.enabled)
  const [cooldownInput, setCooldownInput] = useState(
    String(props.settings.alert.cooldown_minutes)
  )
  const [drafts, setDrafts] = useState<ChannelDraft[]>(() =>
    toDrafts(props.settings)
  )

  // Built once, so a background refetch cannot discard edits in progress.
  useEffect(() => {
    if (initialized.current) return
    initialized.current = true
    setEnabled(props.settings.enabled)
    setIntervalInput(String(props.settings.interval_minutes))
    setWindowInput(String(props.settings.window_days))
    setAlertEnabled(props.settings.alert.enabled)
    setCooldownInput(String(props.settings.alert.cooldown_minutes))
    setDrafts(toDrafts(props.settings))
  }, [props.settings])

  const intervalMinutes = parseBoundedInt(intervalInput, 1, 1440)
  const windowDays = parseBoundedInt(windowInput, 1, 90)
  const cooldownMinutes = parseBoundedInt(cooldownInput, 1, 10080)

  const saveMutation = useMutation({
    mutationFn: () => {
      if (
        intervalMinutes == null ||
        windowDays == null ||
        cooldownMinutes == null ||
        drafts.some(
          (draft) => parseChannelMinChange(draft.minChangePercent) == null
        )
      ) {
        throw new Error(t('Fix the highlighted values before saving'))
      }
      return saveRateMonitorSettings({
        enabled,
        interval_minutes: intervalMinutes,
        window_days: windowDays,
        channels: drafts.map((draft) => ({
          channel_id: draft.channelId,
          platform: draft.platform,
          base_url: draft.baseUrl.trim(),
          account: draft.account.trim(),
          enabled: draft.enabled,
          min_change_percent:
            parseChannelMinChange(draft.minChangePercent) ?? 0,
        })),
        alert: {
          enabled: alertEnabled,
          cooldown_minutes: cooldownMinutes,
        },
      })
    },
    onSuccess: () => {
      toast.success(t('Rate monitor settings saved'))
      void queryClient.invalidateQueries({ queryKey: RATE_MONITOR_QUERY_KEY })
    },
    onError: (error) => {
      toast.error(
        getServerErrorMessage(error, t('Failed to save rate monitor settings'))
      )
    },
  })

  return (
    <Card size='sm'>
      <CardContent className='space-y-4 px-4'>
        <div className='flex flex-wrap items-start justify-between gap-3'>
          <div className='flex min-w-0 items-center gap-2.5'>
            <IconBadge tone='primary'>
              <Settings2 />
            </IconBadge>
            <div className='min-w-0'>
              <h2 className='text-sm font-medium'>{t('Monitor settings')}</h2>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Collect the upstream group rate of the monitored channels on a schedule.'
                )}
              </p>
            </div>
          </div>
          <div className='flex items-center gap-2'>
            <Label htmlFor='rateMonitorEnabled' className='text-xs'>
              {t('Enable monitoring')}
            </Label>
            <Switch
              id='rateMonitorEnabled'
              checked={enabled}
              onCheckedChange={setEnabled}
            />
          </div>
        </div>

        <div className='grid gap-3 sm:grid-cols-2 lg:grid-cols-3'>
          <div className='space-y-1.5'>
            <Label htmlFor='rateMonitorInterval'>
              {t('Collection interval (minutes)')}
            </Label>
            <Input
              id='rateMonitorInterval'
              type='number'
              min={1}
              max={1440}
              value={intervalInput}
              aria-invalid={intervalMinutes == null}
              onChange={(event) => setIntervalInput(event.target.value)}
            />
            {intervalMinutes == null && (
              <p className='text-destructive text-xs'>
                {t('Enter a whole number between 1 and 1440')}
              </p>
            )}
          </div>

          <div className='space-y-1.5'>
            <Label htmlFor='rateMonitorWindow'>
              {t('Statistics window (days)')}
            </Label>
            <Input
              id='rateMonitorWindow'
              type='number'
              min={1}
              max={90}
              value={windowInput}
              aria-invalid={windowDays == null}
              onChange={(event) => setWindowInput(event.target.value)}
            />
            {windowDays == null && (
              <p className='text-destructive text-xs'>
                {t('Enter a whole number between 1 and 90')}
              </p>
            )}
          </div>

          <div className='space-y-1.5'>
            <Label htmlFor='rateMonitorCooldown'>
              {t('Alert cooldown (minutes)')}
            </Label>
            <Input
              id='rateMonitorCooldown'
              type='number'
              min={1}
              max={10080}
              value={cooldownInput}
              aria-invalid={cooldownMinutes == null}
              onChange={(event) => setCooldownInput(event.target.value)}
            />
            {cooldownMinutes == null && (
              <p className='text-destructive text-xs'>
                {t('Enter a whole number between 1 and 10080')}
              </p>
            )}
          </div>
        </div>

        <div className='flex items-center gap-2'>
          <Switch
            id='rateMonitorAlertEnabled'
            checked={alertEnabled}
            onCheckedChange={setAlertEnabled}
          />
          <Label htmlFor='rateMonitorAlertEnabled' className='text-xs'>
            {t('Send an alert when an upstream group rate changes')}
          </Label>
        </div>

        <ChannelWhitelist
          drafts={drafts}
          channelOptions={props.channelOptions}
          onChange={setDrafts}
        />

        <div className='flex justify-end'>
          <Button
            type='button'
            onClick={() => saveMutation.mutate()}
            disabled={saveMutation.isPending}
          >
            {saveMutation.isPending && (
              <Loader2 className='size-4 animate-spin' />
            )}
            {saveMutation.isPending ? t('Saving...') : t('Save')}
          </Button>
        </div>
      </CardContent>
    </Card>
  )
}
