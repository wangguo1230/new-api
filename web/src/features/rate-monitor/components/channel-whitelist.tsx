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
import { Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Switch } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import type { ReconciliationUnitRateChannel } from '@/features/reconciliation/api'

import { parseChannelMinChange } from '../lib/format'
import type { RateMonitorPlatform } from '../types'

/** One editable row of the monitored channel list. */
export interface ChannelDraft {
  channelId: number
  channelName: string
  platform: RateMonitorPlatform
  baseUrl: string
  account: string
  enabled: boolean
  minChangePercent: string
}

interface ChannelWhitelistProps {
  drafts: ChannelDraft[]
  channelOptions: ReconciliationUnitRateChannel[]
  onChange: (drafts: ChannelDraft[]) => void
}

const PLATFORM_VALUES: RateMonitorPlatform[] = ['sub2api', 'new-api']

export function ChannelWhitelist(props: ChannelWhitelistProps) {
  const { t } = useTranslation()

  const usedChannelIds = new Set(props.drafts.map((item) => item.channelId))
  const addableChannels = props.channelOptions.filter(
    (channel) => !usedChannelIds.has(channel.channel_id)
  )

  const addChannel = () => {
    const [first] = addableChannels
    if (first == null) return
    props.onChange([
      ...props.drafts,
      {
        channelId: first.channel_id,
        channelName: first.channel_name,
        platform: 'sub2api',
        baseUrl: first.base_url,
        account: '',
        enabled: true,
        minChangePercent: '0',
      },
    ])
  }

  const updateDraft = (channelId: number, patch: Partial<ChannelDraft>) => {
    props.onChange(
      props.drafts.map((item) =>
        item.channelId === channelId ? { ...item, ...patch } : item
      )
    )
  }

  const replaceChannel = (channelId: number, nextChannelId: number) => {
    const option = props.channelOptions.find(
      (channel) => channel.channel_id === nextChannelId
    )
    if (option == null) return
    props.onChange(
      props.drafts.map((item) =>
        item.channelId === channelId
          ? {
              ...item,
              channelId: option.channel_id,
              channelName: option.channel_name,
              baseUrl: option.base_url,
            }
          : item
      )
    )
  }

  const removeChannel = (channelId: number) => {
    props.onChange(props.drafts.filter((item) => item.channelId !== channelId))
  }

  return (
    <div className='space-y-2'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <Label>{t('Monitored channels')}</Label>
        <Button
          type='button'
          size='sm'
          variant='outline'
          onClick={addChannel}
          disabled={addableChannels.length === 0}
        >
          <Plus className='size-4' />
          {t('Add channel')}
        </Button>
      </div>

      {props.drafts.length === 0 ? (
        <p className='text-muted-foreground text-xs'>
          {t('No channel is monitored yet.')}
        </p>
      ) : (
        <div className='overflow-x-auto'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('Channel')}</TableHead>
                <TableHead>{t('Upstream platform')}</TableHead>
                <TableHead>{t('Upstream URL')}</TableHead>
                <TableHead>{t('Upstream account')}</TableHead>
                <TableHead>{t('Minimum change (%)')}</TableHead>
                <TableHead>{t('Enabled')}</TableHead>
                <TableHead />
              </TableRow>
            </TableHeader>
            <TableBody>
              {props.drafts.map((draft) => (
                <TableRow key={draft.channelId}>
                  <TableCell>
                    <NativeSelect
                      size='sm'
                      className='max-w-56'
                      value={String(draft.channelId)}
                      aria-label={t('Channel')}
                      onChange={(event) =>
                        replaceChannel(
                          draft.channelId,
                          Number(event.target.value)
                        )
                      }
                    >
                      <NativeSelectOption value={String(draft.channelId)}>
                        {`${draft.channelName} (#${draft.channelId})`}
                      </NativeSelectOption>
                      {addableChannels.map((channel) => (
                        <NativeSelectOption
                          key={channel.channel_id}
                          value={String(channel.channel_id)}
                        >
                          {`${channel.channel_name} (#${channel.channel_id})`}
                        </NativeSelectOption>
                      ))}
                    </NativeSelect>
                  </TableCell>
                  <TableCell>
                    <NativeSelect
                      size='sm'
                      value={draft.platform}
                      aria-label={t('Upstream platform')}
                      onChange={(event) =>
                        updateDraft(draft.channelId, {
                          platform: event.target.value as RateMonitorPlatform,
                        })
                      }
                    >
                      {PLATFORM_VALUES.map((platform) => (
                        <NativeSelectOption key={platform} value={platform}>
                          {platform === 'sub2api' ? t('Sub2API') : t('New API')}
                        </NativeSelectOption>
                      ))}
                    </NativeSelect>
                  </TableCell>
                  <TableCell>
                    <Input
                      className='h-8 w-56'
                      value={draft.baseUrl}
                      aria-label={t('Upstream URL')}
                      placeholder='https://upstream.example.com'
                      onChange={(event) =>
                        updateDraft(draft.channelId, {
                          baseUrl: event.target.value,
                        })
                      }
                    />
                  </TableCell>
                  <TableCell>
                    <Input
                      className='h-8 w-40'
                      value={draft.account}
                      aria-label={t('Upstream account')}
                      autoComplete='off'
                      onChange={(event) =>
                        updateDraft(draft.channelId, {
                          account: event.target.value,
                        })
                      }
                    />
                  </TableCell>
                  <TableCell>
                    <Input
                      className='h-8 w-28'
                      type='number'
                      min={0}
                      step='any'
                      placeholder='0'
                      value={draft.minChangePercent}
                      aria-label={`${t('Minimum change (%)')} - ${draft.channelName}`}
                      aria-invalid={
                        parseChannelMinChange(draft.minChangePercent) == null
                      }
                      onChange={(event) =>
                        updateDraft(draft.channelId, {
                          minChangePercent: event.target.value,
                        })
                      }
                    />
                    {parseChannelMinChange(draft.minChangePercent) == null && (
                      <p className='text-destructive mt-1 text-xs'>
                        {t('Enter a number that is not negative')}
                      </p>
                    )}
                  </TableCell>
                  <TableCell>
                    <Switch
                      checked={draft.enabled}
                      aria-label={t('Enabled')}
                      onCheckedChange={(checked) =>
                        updateDraft(draft.channelId, { enabled: checked })
                      }
                    />
                  </TableCell>
                  <TableCell>
                    <Button
                      type='button'
                      size='icon-sm'
                      variant='ghost'
                      aria-label={t('Remove')}
                      onClick={() => removeChannel(draft.channelId)}
                    >
                      <Trash2 className='size-4' />
                    </Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}
    </div>
  )
}
