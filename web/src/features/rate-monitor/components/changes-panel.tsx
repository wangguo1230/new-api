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
import { useQuery } from '@tanstack/react-query'
import dayjs from 'dayjs'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { DataTablePagination, useDataTable } from '@/components/data-table'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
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
import { cn } from '@/lib/utils'

import { getRateMonitorChanges } from '../api'
import { RATE_MONITOR_QUERY_KEY } from '../constants'
import { useRateFormatters } from '../lib/format'
import type { RateMonitorChannel, RateTrendSelection } from '../types'

const DATE_FORMAT = 'YYYY-MM-DD'
const EMPTY_ITEMS: never[] = []

interface ChangesPanelProps {
  channels: RateMonitorChannel[]
  selection: RateTrendSelection | null
  onSelect: (selection: RateTrendSelection) => void
}

export function ChangesPanel(props: ChangesPanelProps) {
  const { t } = useTranslation()
  const { formatAmount, formatDelta, formatMultiplier, formatTime } =
    useRateFormatters()
  const today = dayjs().format(DATE_FORMAT)
  const [startDate, setStartDate] = useState(() =>
    dayjs().subtract(30, 'day').format(DATE_FORMAT)
  )
  const [endDate, setEndDate] = useState(today)
  const [channelId, setChannelId] = useState('')
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })

  const rangeInvalid = startDate > endDate
  const selectedChannelId = channelId === '' ? null : Number(channelId)

  const changesQuery = useQuery({
    queryKey: [
      ...RATE_MONITOR_QUERY_KEY,
      'changes',
      startDate,
      endDate,
      channelId,
      pagination.pageIndex,
      pagination.pageSize,
    ],
    enabled: !rangeInvalid,
    retry: false,
    meta: { errorToast: false },
    queryFn: ({ signal }) =>
      getRateMonitorChanges(
        {
          startDate,
          endDate,
          channelId: selectedChannelId,
          page: pagination.pageIndex + 1,
          pageSize: pagination.pageSize,
        },
        signal
      ),
  })

  const items = changesQuery.data?.items ?? EMPTY_ITEMS
  const { table } = useDataTable({
    data: items,
    columns: [],
    totalCount: changesQuery.data?.total ?? 0,
    manualPagination: true,
    pagination,
    onPaginationChange: setPagination,
    columnVisibilityStorageKey: false,
    columnSizingStorageKey: false,
  })

  return (
    <Card size='sm'>
      <CardContent className='space-y-3 px-4'>
        <div className='flex flex-wrap items-end justify-between gap-3'>
          <div>
            <h2 className='text-sm font-medium'>{t('Rate changes')}</h2>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Every detected change of an upstream group rate. New or removed groups are not price changes.'
              )}
            </p>
          </div>
          <div className='flex flex-wrap items-center gap-2'>
            <NativeSelect
              size='sm'
              value={channelId}
              aria-label={t('Channel')}
              onChange={(event) => {
                setChannelId(event.target.value)
                setPagination((previous) => ({ ...previous, pageIndex: 0 }))
              }}
            >
              <NativeSelectOption value=''>
                {t('All channels')}
              </NativeSelectOption>
              {props.channels.map((channel) => (
                <NativeSelectOption
                  key={channel.channel_id}
                  value={String(channel.channel_id)}
                >
                  {`${channel.channel_name} (#${channel.channel_id})`}
                </NativeSelectOption>
              ))}
            </NativeSelect>
            <Input
              type='date'
              aria-label={t('Start date')}
              className='h-8 w-auto'
              value={startDate}
              max={endDate || today}
              onChange={(event) => {
                setStartDate(event.target.value)
                setPagination((previous) => ({ ...previous, pageIndex: 0 }))
              }}
            />
            <span className='text-muted-foreground text-xs'>–</span>
            <Input
              type='date'
              aria-label={t('End date')}
              className='h-8 w-auto'
              value={endDate}
              min={startDate || undefined}
              max={today}
              onChange={(event) => {
                setEndDate(event.target.value)
                setPagination((previous) => ({ ...previous, pageIndex: 0 }))
              }}
            />
          </div>
        </div>

        {rangeInvalid && (
          <p className='text-destructive text-xs'>
            {t('End date must be on or after the start date')}
          </p>
        )}

        {changesQuery.isPending && !rangeInvalid && <LoadingState />}

        {changesQuery.isError && !rangeInvalid && (
          <ErrorState
            title={t('Could not load rate changes')}
            onRetry={() => void changesQuery.refetch()}
          />
        )}

        {changesQuery.isSuccess && items.length === 0 && (
          <EmptyState title={t('No rate changes')} bordered />
        )}

        {changesQuery.isSuccess && items.length > 0 && (
          <>
            <div className='overflow-x-auto'>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('Detected at')}</TableHead>
                    <TableHead>{t('Channel')}</TableHead>
                    <TableHead>{t('Group')}</TableHead>
                    <TableHead className='text-right'>
                      {t('Old rate → new rate')}
                    </TableHead>
                    <TableHead className='text-right'>{t('Change')}</TableHead>
                    <TableHead className='text-right'>
                      {t('Daily impact')}
                    </TableHead>
                    <TableHead>{t('Notified')}</TableHead>
                    <TableHead />
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {items.map((item) => {
                    const selected =
                      props.selection?.channelId === item.channel_id &&
                      props.selection?.groupId === item.group_id
                    return (
                      <TableRow
                        key={item.id}
                        className={cn(selected && 'bg-muted/50')}
                      >
                        <TableCell className='text-xs'>
                          {formatTime(item.detected_at)}
                        </TableCell>
                        <TableCell>
                          <div className='font-medium'>
                            {item.channel_name}
                          </div>
                          <div className='text-muted-foreground text-xs'>
                            #{item.channel_id}
                          </div>
                        </TableCell>
                        <TableCell>
                          <div className='font-medium'>{item.group_name}</div>
                          <div className='text-muted-foreground text-xs'>
                            {item.group_id}
                          </div>
                        </TableCell>
                        <TableCell className='text-right tabular-nums'>
                          {`${formatMultiplier(item.old_multiplier)} → ${formatMultiplier(item.new_multiplier)}`}
                        </TableCell>
                        <TableCell
                          className={cn(
                            'text-right font-medium tabular-nums',
                            item.delta_percent > 0
                              ? 'text-destructive'
                              : 'text-emerald-600 dark:text-emerald-400'
                          )}
                        >
                          {formatDelta(item.delta_percent)}
                        </TableCell>
                        <TableCell className='text-right tabular-nums'>
                          {item.daily_impact == null ? (
                            <span className='text-muted-foreground text-xs'>
                              {t('Cannot estimate')}
                            </span>
                          ) : (
                            <span
                              title={t('Average daily cost: {{amount}}', {
                                amount: formatAmount(item.avg_daily_cost),
                              })}
                            >
                              {formatAmount(item.daily_impact)}
                            </span>
                          )}
                        </TableCell>
                        <TableCell>
                          {item.notified ? (
                            <Badge variant='outline'>{t('Yes')}</Badge>
                          ) : (
                            <Badge variant='secondary'>{t('No')}</Badge>
                          )}
                        </TableCell>
                        <TableCell>
                          <Button
                            type='button'
                            size='sm'
                            variant='ghost'
                            onClick={() =>
                              props.onSelect({
                                channelId: item.channel_id,
                                channelName: item.channel_name,
                                groupId: item.group_id,
                                groupName: item.group_name,
                              })
                            }
                          >
                            {t('View trend')}
                          </Button>
                        </TableCell>
                      </TableRow>
                    )
                  })}
                </TableBody>
              </Table>
            </div>
            <DataTablePagination table={table} compact />
          </>
        )}
      </CardContent>
    </Card>
  )
}
