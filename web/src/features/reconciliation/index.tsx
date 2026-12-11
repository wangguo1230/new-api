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
import dayjs from 'dayjs'
import { Loader2, RefreshCw, Scale } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Bar,
  BarChart,
  CartesianGrid,
  Legend,
  ResponsiveContainer,
  Tooltip as RechartsTooltip,
  XAxis,
  YAxis,
} from 'recharts'
import { toast } from 'sonner'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { toIntlLocale } from '@/i18n/languages'
import { translateServerText } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import {
  captureReconciliationSnapshot,
  getReconciliationDetail,
  getReconciliationOverview,
  type ReconciliationChannel,
  type ReconciliationDailyPoint,
  type ReconciliationDetail,
  type ReconciliationPeriodType,
} from './api'
import { buildReconciliationRange } from './period'

const PERIOD_OPTIONS: ReconciliationPeriodType[] = [
  'today',
  'week',
  'month',
  'year',
  'custom',
]

const PERIOD_LABELS: Record<ReconciliationPeriodType, string> = {
  today: 'Today',
  week: 'This week',
  month: 'This month',
  year: 'This year',
  custom: 'Custom range',
}

const QUERY_ROOT_KEY = ['channel-reconciliation'] as const

function useAmountFormatter() {
  const { i18n } = useTranslation()

  return useMemo(() => {
    const formatter = new Intl.NumberFormat(
      toIntlLocale(i18n.resolvedLanguage ?? i18n.language),
      {
        style: 'currency',
        currency: 'USD',
        currencyDisplay: 'narrowSymbol',
        minimumFractionDigits: 4,
        maximumFractionDigits: 4,
      }
    )
    return (value: number | null | undefined): string =>
      value == null ? '—' : formatter.format(value)
  }, [i18n.resolvedLanguage, i18n.language])
}

function getDiffClassName(value: number | null | undefined): string {
  if (value == null || value === 0) return 'text-muted-foreground'
  return value > 0
    ? 'text-emerald-600 dark:text-emerald-400'
    : 'text-destructive'
}

function formatSnapshotTimestamp(value: number): string {
  return dayjs.unix(value).format('YYYY-MM-DD HH:mm')
}

interface PeriodSelectorProps {
  type: ReconciliationPeriodType
  customStart: string
  customEnd: string
  invalid: boolean
  onTypeChange: (type: ReconciliationPeriodType) => void
  onCustomStartChange: (value: string) => void
  onCustomEndChange: (value: string) => void
}

function PeriodSelector(props: PeriodSelectorProps) {
  const { t } = useTranslation()
  const today = dayjs().format('YYYY-MM-DD')

  return (
    <div className='space-y-2'>
      <div className='flex flex-wrap items-center gap-2'>
        <div className='bg-muted inline-flex rounded-full p-1'>
          {PERIOD_OPTIONS.map((option) => (
            <Button
              key={option}
              type='button'
              variant='ghost'
              size='xs'
              aria-pressed={props.type === option}
              className={cn(
                'rounded-full px-2.5 text-xs',
                props.type === option
                  ? 'bg-background text-foreground shadow-sm hover:bg-background'
                  : 'text-muted-foreground'
              )}
              onClick={() => props.onTypeChange(option)}
            >
              {t(PERIOD_LABELS[option])}
            </Button>
          ))}
        </div>

        {props.type === 'custom' && (
          <div className='flex flex-wrap items-center gap-1.5'>
            <Input
              type='date'
              aria-label={t('Start date')}
              className='h-8 w-auto'
              value={props.customStart}
              max={props.customEnd || today}
              onChange={(event) =>
                props.onCustomStartChange(event.target.value)
              }
            />
            <span className='text-muted-foreground text-xs'>–</span>
            <Input
              type='date'
              aria-label={t('End date')}
              className='h-8 w-auto'
              value={props.customEnd}
              min={props.customStart || undefined}
              max={today}
              onChange={(event) => props.onCustomEndChange(event.target.value)}
            />
          </div>
        )}
      </div>

      {props.invalid && (
        <p className='text-destructive text-xs'>
          {t('End date must be on or after the start date')}
        </p>
      )}
    </div>
  )
}

interface SummaryCardsProps {
  localCost: number
  upstreamCost: number
  diff: number
  anomalyChannels: number
}

function SummaryCards(props: SummaryCardsProps) {
  const { t } = useTranslation()
  const formatAmount = useAmountFormatter()
  const diffClassName = getDiffClassName(props.diff)

  const items = [
    {
      label: t('Local cost'),
      value: formatAmount(props.localCost),
      className: '',
    },
    {
      label: t('Upstream cost'),
      value: formatAmount(props.upstreamCost),
      className: '',
    },
    {
      label: t('Difference'),
      value: formatAmount(props.diff),
      className: diffClassName,
    },
    {
      label: t('Anomaly channels'),
      value: String(props.anomalyChannels),
      className:
        props.anomalyChannels > 0
          ? 'text-destructive'
          : 'text-muted-foreground',
    },
  ]

  return (
    <div className='grid gap-3 sm:grid-cols-2 xl:grid-cols-4'>
      {items.map((item) => (
        <Card key={item.label} size='sm'>
          <CardContent className='px-4'>
            <div className='text-muted-foreground text-xs'>{item.label}</div>
            <div
              className={cn(
                'mt-1 text-lg font-semibold tabular-nums',
                item.className
              )}
            >
              {item.value}
            </div>
          </CardContent>
        </Card>
      ))}
    </div>
  )
}

interface StatusBadgeProps {
  channel: ReconciliationChannel
}

function StatusBadge(props: StatusBadgeProps) {
  const { t } = useTranslation()

  if (props.channel.status === 'exact') {
    return (
      <Badge
        variant='outline'
        className='border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
      >
        {t('Exact')}
      </Badge>
    )
  }

  if (props.channel.status === 'estimated') {
    return <Badge variant='warning'>{t('Estimated')}</Badge>
  }

  return (
    <TooltipProvider delay={100}>
      <Tooltip>
        <TooltipTrigger render={<div />}>
          <Badge variant='destructive'>{t('Unavailable')}</Badge>
        </TooltipTrigger>
        <TooltipContent>
          {props.channel.reason
            ? translateServerText(t, props.channel.reason)
            : t('Unavailable')}
        </TooltipContent>
      </Tooltip>
    </TooltipProvider>
  )
}

interface ChannelsTableProps {
  channels: ReconciliationChannel[]
  selectedChannelId: number | null
  onSelect: (channelId: number) => void
}

function ChannelsTable(props: ChannelsTableProps) {
  const { t } = useTranslation()
  const formatAmount = useAmountFormatter()

  if (props.channels.length === 0) {
    return <EmptyState title={t('No data')} bordered />
  }

  return (
    <div className='overflow-x-auto'>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('Channel')}</TableHead>
            <TableHead>{t('Upstream type')}</TableHead>
            <TableHead className='text-right'>{t('Local cost')}</TableHead>
            <TableHead className='text-right'>{t('Upstream cost')}</TableHead>
            <TableHead className='text-right'>{t('Difference')}</TableHead>
            <TableHead className='text-right'>
              {t('Upstream balance')}
            </TableHead>
            <TableHead>{t('Status')}</TableHead>
            <TableHead className='text-right'>{t('Actions')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {props.channels.map((channel) => {
            const selected = channel.channel_id === props.selectedChannelId
            return (
              <TableRow
                key={channel.channel_id}
                className={cn(
                  channel.anomaly && 'bg-destructive/5 hover:bg-destructive/10',
                  selected && 'bg-muted/50 hover:bg-muted/60'
                )}
              >
                <TableCell>
                  <div className='font-medium'>{channel.channel_name}</div>
                  <div className='text-muted-foreground text-xs'>
                    #{channel.channel_id}
                  </div>
                </TableCell>
                <TableCell className='text-muted-foreground text-xs'>
                  {channel.upstream_type === 'unknown'
                    ? t('Unknown')
                    : channel.upstream_type}
                </TableCell>
                <TableCell className='text-right tabular-nums'>
                  {formatAmount(channel.local_cost)}
                </TableCell>
                <TableCell className='text-right tabular-nums'>
                  {formatAmount(channel.upstream_cost)}
                </TableCell>
                <TableCell
                  className={cn(
                    'text-right font-medium tabular-nums',
                    getDiffClassName(channel.diff)
                  )}
                >
                  {formatAmount(channel.diff)}
                </TableCell>
                <TableCell className='text-right tabular-nums'>
                  {formatAmount(channel.upstream_balance)}
                </TableCell>
                <TableCell>
                  <StatusBadge channel={channel} />
                </TableCell>
                <TableCell className='text-right'>
                  <Button
                    type='button'
                    variant='ghost'
                    size='xs'
                    onClick={() => props.onSelect(channel.channel_id)}
                  >
                    {t('View details')}
                  </Button>
                </TableCell>
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
    </div>
  )
}

interface DailyChartProps {
  daily: ReconciliationDailyPoint[]
}

function DailyChart(props: DailyChartProps) {
  const { t } = useTranslation()
  const formatAmount = useAmountFormatter()

  return (
    <div className='h-64 w-full'>
      <ResponsiveContainer width='100%' height='100%'>
        <BarChart
          data={props.daily}
          margin={{ top: 8, right: 8, left: 0, bottom: 0 }}
        >
          <CartesianGrid
            strokeDasharray='3 3'
            stroke='var(--border)'
            vertical={false}
          />
          <XAxis
            dataKey='date'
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
            tickFormatter={(value: number) => Number(value).toFixed(2)}
          />
          <RechartsTooltip
            cursor={{ fill: 'var(--muted)' }}
            contentStyle={{
              backgroundColor: 'var(--card)',
              border: '1px solid var(--border)',
              borderRadius: 8,
              fontSize: 12,
            }}
            formatter={(value) =>
              typeof value === 'number' || typeof value === 'string'
                ? formatAmount(Number(value))
                : '—'
            }
          />
          <Legend wrapperStyle={{ fontSize: 12 }} />
          <Bar
            dataKey='local_cost'
            name={t('Local')}
            fill='var(--chart-1)'
            maxBarSize={22}
          />
          <Bar
            dataKey='upstream_cost'
            name={t('Upstream')}
            fill='var(--chart-2)'
            maxBarSize={22}
          />
        </BarChart>
      </ResponsiveContainer>
    </div>
  )
}

interface DailyTableProps {
  daily: ReconciliationDailyPoint[]
}

function DailyTable(props: DailyTableProps) {
  const { t } = useTranslation()
  const formatAmount = useAmountFormatter()

  if (props.daily.length === 0) {
    return <EmptyState title={t('No data')} bordered />
  }

  return (
    <div className='overflow-x-auto'>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('Date')}</TableHead>
            <TableHead className='text-right'>{t('Local')}</TableHead>
            <TableHead className='text-right'>{t('Upstream')}</TableHead>
            <TableHead className='text-right'>{t('Difference')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {props.daily.map((point) => (
            <TableRow key={point.date}>
              <TableCell className='tabular-nums'>{point.date}</TableCell>
              <TableCell className='text-right tabular-nums'>
                {formatAmount(point.local_cost)}
              </TableCell>
              <TableCell className='text-right tabular-nums'>
                {formatAmount(point.upstream_cost)}
              </TableCell>
              <TableCell
                className={cn(
                  'text-right font-medium tabular-nums',
                  getDiffClassName(point.diff)
                )}
              >
                {formatAmount(point.diff)}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

interface ChannelDetailProps {
  detail: ReconciliationDetail | undefined
  loading: boolean
  error: boolean
  onRetry: () => void
}

function ChannelDetail(props: ChannelDetailProps) {
  const { t } = useTranslation()

  if (props.error) {
    return (
      <ErrorState
        title={t('Could not load reconciliation')}
        onRetry={props.onRetry}
      />
    )
  }

  if (props.loading || props.detail == null) {
    return <LoadingState />
  }

  const snapshot = props.detail.snapshot
  const coverage =
    snapshot.available &&
    snapshot.oldest_captured_at != null &&
    snapshot.newest_captured_at != null
      ? `${formatSnapshotTimestamp(
          snapshot.oldest_captured_at
        )} – ${formatSnapshotTimestamp(snapshot.newest_captured_at)}`
      : t('No data')

  return (
    <div className='space-y-4'>
      <div className='flex flex-wrap items-center gap-2'>
        <h2 className='text-base font-semibold'>
          {props.detail.channel.channel_name}
        </h2>
        <StatusBadge channel={props.detail.channel} />
      </div>

      <div className='text-muted-foreground flex flex-wrap gap-x-4 gap-y-1 text-xs'>
        <span>
          {t('Snapshot coverage')}: {coverage}
        </span>
        {props.detail.note && (
          <span>{translateServerText(t, props.detail.note)}</span>
        )}
      </div>

      <div className='space-y-2'>
        <h3 className='text-sm font-medium'>{t('Daily comparison')}</h3>
        <DailyChart daily={props.detail.daily} />
        <DailyTable daily={props.detail.daily} />
      </div>
    </div>
  )
}

export function ReconciliationPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [periodType, setPeriodType] =
    useState<ReconciliationPeriodType>('today')
  const [customStart, setCustomStart] = useState(() =>
    dayjs().subtract(6, 'day').format('YYYY-MM-DD')
  )
  const [customEnd, setCustomEnd] = useState(() => dayjs().format('YYYY-MM-DD'))
  const [rangeRefreshToken, setRangeRefreshToken] = useState(0)
  const [selectedChannelId, setSelectedChannelId] = useState<number | null>(
    null
  )

  const range = useMemo(() => {
    // rangeRefreshToken intentionally rebuilds the range after a capture so the
    // window extends to the current time.
    void rangeRefreshToken
    return buildReconciliationRange(periodType, customStart, customEnd)
  }, [periodType, customStart, customEnd, rangeRefreshToken])

  const customInvalid =
    periodType === 'custom' &&
    (!customStart ||
      !customEnd ||
      dayjs(customEnd)
        .startOf('day')
        .isBefore(dayjs(customStart).startOf('day')))

  const overviewQuery = useQuery({
    queryKey: [
      ...QUERY_ROOT_KEY,
      'overview',
      periodType,
      range?.start,
      range?.end,
    ],
    enabled: range != null,
    retry: false,
    meta: { errorToast: false },
    queryFn: ({ signal }) => {
      if (range == null) {
        return Promise.reject(new Error('Invalid reconciliation range'))
      }
      return getReconciliationOverview(
        { period: periodType, start: range.start, end: range.end },
        signal
      )
    },
  })

  const detailQuery = useQuery({
    queryKey: [
      ...QUERY_ROOT_KEY,
      'detail',
      selectedChannelId,
      periodType,
      range?.start,
      range?.end,
    ],
    enabled: selectedChannelId != null && range != null,
    retry: false,
    meta: { errorToast: false },
    queryFn: ({ signal }) => {
      if (selectedChannelId == null || range == null) {
        return Promise.reject(new Error('Missing reconciliation target'))
      }
      return getReconciliationDetail(
        selectedChannelId,
        { period: periodType, start: range.start, end: range.end },
        signal
      )
    },
  })

  const captureMutation = useMutation({
    mutationFn: captureReconciliationSnapshot,
    onSuccess: (result) => {
      const message = t(
        'Snapshot captured: {{succeeded}}/{{queried}} succeeded',
        { succeeded: result.succeeded, queried: result.queried }
      )
      if (result.failed > 0) {
        toast.warning(message)
      } else {
        toast.success(message)
      }
      setRangeRefreshToken((token) => token + 1)
      void queryClient.invalidateQueries({ queryKey: QUERY_ROOT_KEY })
    },
  })

  const overview = overviewQuery.data

  return (
    <section className='min-h-full py-4'>
      <header className='mb-4 flex flex-wrap items-start justify-between gap-3'>
        <div>
          <h1 className='text-xl font-semibold tracking-tight'>
            {t('Channel reconciliation')}
          </h1>
          <p className='text-muted-foreground mt-1 text-sm'>
            {t(
              'Compare local consumption with upstream usage for each channel.'
            )}
          </p>
          <p className='text-muted-foreground/80 text-xs'>
            {t('Amounts are in USD')}
          </p>
        </div>
        <Button
          type='button'
          onClick={() => captureMutation.mutate()}
          disabled={captureMutation.isPending}
        >
          {captureMutation.isPending ? (
            <Loader2 className='size-4 animate-spin' />
          ) : (
            <RefreshCw className='size-4' />
          )}
          {captureMutation.isPending ? t('Capturing') : t('Refresh now')}
        </Button>
      </header>

      <div className='space-y-4'>
        <PeriodSelector
          type={periodType}
          customStart={customStart}
          customEnd={customEnd}
          invalid={customInvalid}
          onTypeChange={setPeriodType}
          onCustomStartChange={setCustomStart}
          onCustomEndChange={setCustomEnd}
        />

        {overviewQuery.isPending && range != null && <LoadingState />}

        {overviewQuery.isError && (
          <ErrorState
            title={t('Could not load reconciliation')}
            onRetry={() => void overviewQuery.refetch()}
          />
        )}

        {overview != null && (
          <div className='space-y-4'>
            <SummaryCards
              localCost={overview.summary.local_cost}
              upstreamCost={overview.summary.upstream_cost}
              diff={overview.summary.diff}
              anomalyChannels={overview.summary.anomaly_channels}
            />

            <Card size='sm'>
              <CardContent className='px-0'>
                <ChannelsTable
                  channels={overview.channels}
                  selectedChannelId={selectedChannelId}
                  onSelect={setSelectedChannelId}
                />
              </CardContent>
            </Card>

            <Card size='sm'>
              <CardContent className='px-4'>
                {selectedChannelId == null ? (
                  <EmptyState
                    icon={Scale}
                    title={t('Select a channel to view daily comparison')}
                  />
                ) : (
                  <ChannelDetail
                    detail={detailQuery.data}
                    loading={detailQuery.isPending}
                    error={detailQuery.isError}
                    onRetry={() => void detailQuery.refetch()}
                  />
                )}
              </CardContent>
            </Card>
          </div>
        )}
      </div>
    </section>
  )
}
