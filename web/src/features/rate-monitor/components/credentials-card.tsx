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
import { KeyRound, Loader2, Send } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { PasswordInput } from '@/components/password-input'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { IconBadge } from '@/components/ui/icon-badge'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  NativeSelect,
  NativeSelectOption,
} from '@/components/ui/native-select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import type { ReconciliationUnitRateChannel } from '@/features/reconciliation/api'
import { getServerErrorMessage } from '@/lib/server-error-message'

import { saveRateMonitorCredential, verifyRateMonitorChannel } from '../api'
import { RATE_MONITOR_QUERY_KEY } from '../constants'
import { useRateFormatters } from '../lib/format'
import type { RateMonitorChannel, RateMonitorVerifyResult } from '../types'
import { RateStatusBadge, RateStatusDescription } from './status-info'

interface CredentialsCardProps {
  channels: RateMonitorChannel[]
  channelOptions: ReconciliationUnitRateChannel[]
}

export function CredentialsCard(props: CredentialsCardProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { formatTime } = useRateFormatters()
  const [channelId, setChannelId] = useState('')
  const [account, setAccount] = useState('')
  const [password, setPassword] = useState('')
  const [verifyResult, setVerifyResult] =
    useState<RateMonitorVerifyResult | null>(null)

  const selectedChannelId = channelId === '' ? null : Number(channelId)
  const canSubmit = selectedChannelId != null && account.trim() !== '' && password !== ''

  const saveMutation = useMutation({
    mutationFn: () => {
      if (selectedChannelId == null) {
        throw new Error(t('Select a channel first'))
      }
      return saveRateMonitorCredential({
        channel_id: selectedChannelId,
        account: account.trim(),
        password,
      })
    },
    onSuccess: () => {
      // The saved password is never read back, so the inputs are cleared.
      setAccount('')
      setPassword('')
      setVerifyResult(null)
      toast.success(t('Upstream credential saved'))
      void queryClient.invalidateQueries({ queryKey: RATE_MONITOR_QUERY_KEY })
    },
    onError: (error) => {
      toast.error(
        getServerErrorMessage(error, t('Failed to save upstream credential'))
      )
    },
  })

  const verifyMutation = useMutation({
    mutationFn: () => {
      if (selectedChannelId == null) {
        throw new Error(t('Select a channel first'))
      }
      return verifyRateMonitorChannel(selectedChannelId)
    },
    onSuccess: (result) => {
      setVerifyResult(result)
      void queryClient.invalidateQueries({ queryKey: RATE_MONITOR_QUERY_KEY })
    },
    onError: (error) => {
      setVerifyResult(null)
      toast.error(
        getServerErrorMessage(error, t('Failed to test the upstream connection'))
      )
    },
  })

  return (
    <Card size='sm'>
      <CardContent className='space-y-4 px-4'>
        <div className='flex items-center gap-2.5'>
          <IconBadge tone='warning'>
            <KeyRound />
          </IconBadge>
          <div className='min-w-0'>
            <h2 className='text-sm font-medium'>{t('Upstream credentials')}</h2>
            <p className='text-muted-foreground text-xs'>
              {t(
                'The password is stored encrypted and is never shown again. Save it again to replace it.'
              )}
            </p>
          </div>
        </div>

        <div className='grid gap-3 sm:grid-cols-2 lg:grid-cols-3'>
          <div className='space-y-1.5'>
            <Label htmlFor='rateMonitorCredentialChannel'>{t('Channel')}</Label>
            <NativeSelect
              id='rateMonitorCredentialChannel'
              className='w-full'
              value={channelId}
              onChange={(event) => {
                setChannelId(event.target.value)
                setVerifyResult(null)
              }}
            >
              <NativeSelectOption value=''>
                {t('Select a channel')}
              </NativeSelectOption>
              {props.channelOptions.map((channel) => (
                <NativeSelectOption
                  key={channel.channel_id}
                  value={String(channel.channel_id)}
                >
                  {`${channel.channel_name} (#${channel.channel_id})`}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </div>

          <div className='space-y-1.5'>
            <Label htmlFor='rateMonitorCredentialAccount'>
              {t('Upstream account')}
            </Label>
            <Input
              id='rateMonitorCredentialAccount'
              value={account}
              autoComplete='off'
              onChange={(event) => setAccount(event.target.value)}
            />
          </div>

          <div className='space-y-1.5'>
            <Label htmlFor='rateMonitorCredentialPassword'>
              {t('Password')}
            </Label>
            <PasswordInput
              id='rateMonitorCredentialPassword'
              value={password}
              autoComplete='new-password'
              onChange={(event) => setPassword(event.target.value)}
            />
          </div>
        </div>

        <div className='flex flex-wrap justify-end gap-2'>
          <Button
            type='button'
            variant='outline'
            disabled={selectedChannelId == null || verifyMutation.isPending}
            onClick={() => verifyMutation.mutate()}
          >
            {verifyMutation.isPending ? (
              <Loader2 className='size-4 animate-spin' />
            ) : (
              <Send className='size-4' />
            )}
            {t('Test connection')}
          </Button>
          <Button
            type='button'
            disabled={!canSubmit || saveMutation.isPending}
            onClick={() => saveMutation.mutate()}
          >
            {saveMutation.isPending && (
              <Loader2 className='size-4 animate-spin' />
            )}
            {saveMutation.isPending ? t('Saving...') : t('Save credential')}
          </Button>
        </div>

        {verifyResult != null && (
          <div className='space-y-1.5 rounded-lg border px-3 py-2'>
            <div className='flex items-center gap-2'>
              <span className='text-sm font-medium'>
                {t('Connection test result')}
              </span>
              <RateStatusBadge status={verifyResult.status} />
            </div>
            <p className='text-muted-foreground text-xs'>
              <RateStatusDescription status={verifyResult.status} />
            </p>
            {verifyResult.message !== '' && (
              <p className='text-muted-foreground text-xs break-all'>
                {verifyResult.message}
              </p>
            )}
          </div>
        )}

        {props.channels.length > 0 && (
          <div className='overflow-x-auto'>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('Channel')}</TableHead>
                  <TableHead>{t('Upstream account')}</TableHead>
                  <TableHead>{t('Status')}</TableHead>
                  <TableHead>{t('Last success')}</TableHead>
                  <TableHead>{t('Last error')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {props.channels.map((channel) => (
                  <TableRow key={channel.channel_id}>
                    <TableCell>
                      <div className='font-medium'>{channel.channel_name}</div>
                      <div className='text-muted-foreground text-xs'>
                        #{channel.channel_id}
                      </div>
                    </TableCell>
                    <TableCell className='text-muted-foreground text-xs'>
                      {channel.account === '' ? '—' : channel.account}
                    </TableCell>
                    <TableCell>
                      <div className='flex flex-col items-start gap-1'>
                        <RateStatusBadge status={channel.status} />
                        {!channel.has_credential && (
                          <span className='text-muted-foreground text-xs'>
                            {t('No credential saved')}
                          </span>
                        )}
                        <span className='text-muted-foreground max-w-64 text-xs'>
                          <RateStatusDescription status={channel.status} />
                        </span>
                      </div>
                    </TableCell>
                    <TableCell className='text-muted-foreground text-xs'>
                      {formatTime(channel.last_success_at)}
                    </TableCell>
                    <TableCell className='text-muted-foreground max-w-64 text-xs break-all'>
                      {channel.last_error === '' ? '—' : channel.last_error}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </CardContent>
    </Card>
  )
}
