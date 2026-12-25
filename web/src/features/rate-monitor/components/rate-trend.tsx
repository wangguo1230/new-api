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
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import {
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip as RechartsTooltip,
  XAxis,
  YAxis,
} from 'recharts'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent } from '@/components/ui/card'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

import { getRateMonitorHistory } from '../api'
import { RATE_MONITOR_QUERY_KEY } from '../constants'
import { useRateFormatters } from '../lib/format'
import type { RateTrendSelection } from '../types'

interface RateTrendProps {
  selection: RateTrendSelection | null
}

export function RateTrend(props: RateTrendProps) {
  const { t } = useTranslation()
  const { formatMultiplier, formatTime } = useRateFormatters()
  const selection = props.selection

  const historyQuery = useQuery({
    queryKey: [
      ...RATE_MONITOR_QUERY_KEY,
      'history',
      selection?.channelId,
      selection?.groupId,
    ],
    enabled: selection != null,
    retry: false,
    meta: { errorToast: false },
    queryFn: ({ signal }) =>
      getRateMonitorHistory(
        selection?.channelId as number,
        selection?.groupId as string,
        signal
      ),
  })

  const points = useMemo(
    () =>
      (historyQuery.data ?? []).map((point) => ({
        ...point,
        label: formatTime(point.created_at),
      })),
    [historyQuery.data, formatTime]
  )

  return (
    <Card size='sm'>
      <CardContent className='space-y-3 px-4'>
        <div>
          <h2 className='text-sm font-medium'>{t('Rate trend')}</h2>
          <p className='text-muted-foreground text-xs'>
            {selection == null
              ? t('Pick a change in the list to see the rate history of its group.')
              : `${selection.channelName} · ${selection.groupName}`}
          </p>
        </div>

        {selection == null && <EmptyState title={t('No group selected')} bordered />}

        {selection != null && historyQuery.isPending && <LoadingState />}

        {selection != null && historyQuery.isError && (
          <ErrorState
            title={t('Could not load rate history')}
            onRetry={() => void historyQuery.refetch()}
          />
        )}

        {selection != null && historyQuery.isSuccess && points.length === 0 && (
          <EmptyState title={t('No rate history')} bordered />
        )}

        {selection != null && historyQuery.isSuccess && points.length > 0 && (
          <>
            <div className='h-64 w-full'>
              <ResponsiveContainer width='100%' height='100%'>
                <LineChart
                  data={points}
                  margin={{ top: 8, right: 8, left: 0, bottom: 0 }}
                >
                  <CartesianGrid
                    strokeDasharray='3 3'
                    stroke='var(--border)'
                    vertical={false}
                  />
                  <XAxis
                    dataKey='label'
                    tick={{ fontSize: 11, fill: 'var(--muted-foreground)' }}
                    tickLine={false}
                    axisLine={{ stroke: 'var(--border)' }}
                    interval='preserveStartEnd'
                    minTickGap={16}
                  />
                  <YAxis
                    width={64}
                    tick={{ fontSize: 11, fill: 'var(--muted-foreground)' }}
                    tickLine={false}
                    axisLine={false}
                    domain={['auto', 'auto']}
                    tickFormatter={(value: number) => formatMultiplier(value)}
                  />
                  <RechartsTooltip
                    contentStyle={{
                      backgroundColor: 'var(--card)',
                      border: '1px solid var(--border)',
                      borderRadius: 8,
                      fontSize: 12,
                    }}
                    formatter={(value) =>
                      typeof value === 'number' || typeof value === 'string'
                        ? formatMultiplier(Number(value))
                        : '—'
                    }
                  />
                  <Line
                    type='stepAfter'
                    dataKey='multiplier'
                    name={t('Upstream group rate')}
                    stroke='var(--chart-1)'
                    strokeWidth={2}
                    dot={{ r: 3 }}
                    isAnimationActive={false}
                  />
                </LineChart>
              </ResponsiveContainer>
            </div>

            <div className='overflow-x-auto'>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('Observed at')}</TableHead>
                    <TableHead className='text-right'>
                      {t('Upstream group rate')}
                    </TableHead>
                    <TableHead>{t('Status')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {points.map((point) => (
                    <TableRow
                      key={`${point.multiplier}-${point.deleted}-${point.created_at}`}
                    >
                      <TableCell className='text-xs'>{point.label}</TableCell>
                      <TableCell className='text-right tabular-nums'>
                        {formatMultiplier(point.multiplier)}
                      </TableCell>
                      <TableCell>
                        {point.deleted ? (
                          <Badge variant='secondary'>{t('Group removed')}</Badge>
                        ) : (
                          <Badge variant='outline'>{t('Active')}</Badge>
                        )}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          </>
        )}
      </CardContent>
    </Card>
  )
}
