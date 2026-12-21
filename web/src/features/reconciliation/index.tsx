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
import { AlertTriangle, Download, KeyRound, Loader2, RefreshCw, Settings2 } from 'lucide-react'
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
import { ConfirmDialog } from '@/components/confirm-dialog'
import { toIntlLocale } from '@/i18n/languages'
import {
  getServerErrorMessage,
  translateServerText,
} from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import {
  downloadReconciliationCsv,
  getReconciliationCoverage,
  getReconciliationHistory,
  getReconciliationRange,
  getReconciliationTaskStatus,
  getReconciliationUnitRates,
  refreshReconciliationRange,
  type ReconciliationDailyChannel,
  type ReconciliationDailySummary,
  type ReconciliationDuplicateKeyGroup,
  type ReconciliationHistory,
  type ReconciliationHistoryPoint,
  type ReconciliationRangeChannel,
} from './api'
import {
  BreakdownPanel,
  DifferencesPanel,
  KeyHistoryDialog,
  TaskStatusBar,
} from './components/reconcile-panels'
import {
  MissingUnitRateBadge,
  UnitRateBadge,
} from './components/unit-rate-badges'
import { UnitRateDialog } from './components/unit-rate-dialog'
import { localToUpstreamRatio } from './lib/unit-ratio'

const QUERY_ROOT_KEY = ['channel-reconciliation'] as const

const LEDGER_NOTE =
  'Totals include only channels with known upstream cost. Profit = local cost - upstream cost.'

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

function getProfitClassName(value: number | null | undefined): string {
  if (value == null || value === 0) return 'text-muted-foreground'
  // Chinese ledger convention: profit in red, loss in green.
  return value > 0
    ? 'text-destructive'
    : 'text-emerald-600 dark:text-emerald-400'
}

function upstreamTypeLabel(
  t: (key: string) => string,
  type: string
): string {
  if (type === 'new-api') return 'New API'
  if (type === 'sub2api') return 'Sub2API'
  return t('Unknown')
}

interface StatusBadgeProps {
  channel: ReconciliationDailyChannel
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
    return (
      <TooltipProvider delay={100}>
        <Tooltip>
          <TooltipTrigger render={<div />}>
            <Badge variant='warning'>{t('Estimated')}</Badge>
          </TooltipTrigger>
          <TooltipContent>
            {props.channel.reason
              ? translateServerText(t, props.channel.reason)
              : t('Estimated')}
          </TooltipContent>
        </Tooltip>
      </TooltipProvider>
    )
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

interface SummaryCardsProps {
  summary: ReconciliationDailySummary
}

function SummaryCards(props: SummaryCardsProps) {
  const { t } = useTranslation()
  const formatAmount = useAmountFormatter()

  const items = [
    {
      label: t('Upstream cost'),
      value: formatAmount(props.summary.upstream_cost),
      className: '',
    },
    {
      label: t('Local cost'),
      value: formatAmount(props.summary.local_cost),
      className: '',
    },
    {
      label: t('Total channel profit'),
      value: formatAmount(props.summary.profit),
      className: getProfitClassName(props.summary.profit),
    },
    {
      label: t('Covered channels'),
      value: `${props.summary.covered_channels}/${props.summary.channel_count}`,
      className: 'text-muted-foreground',
    },
  ]

  return (
    <div className='space-y-2'>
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
      <p className='text-muted-foreground text-xs'>{t(LEDGER_NOTE)}</p>
    </div>
  )
}

interface ChannelsTableProps {
  channels: ReconciliationRangeChannel[]
  /** Channels that already have a configured rate; undefined while unknown. */
  configuredRateChannelIds: Set<number> | undefined
  onShowKeys: (channelId: number) => void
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
            <TableHead className='text-right'>{t('Profitability')}</TableHead>
            <TableHead className='text-right'>{t('Channel profit')}</TableHead>
            <TableHead className='text-right'>
              {t('Upstream balance')}
            </TableHead>
            <TableHead className='text-right'>{t('Covered days')}</TableHead>
            <TableHead>{t('Status')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {props.channels.map((channel) => {
            const loss = channel.profit != null && channel.profit < 0
            const profitability = localToUpstreamRatio(
              channel.local_cost,
              channel.upstream_cost
            )
            return (
              <TableRow
                key={channel.channel_id}
                className={cn(loss && 'bg-emerald-500/5 hover:bg-emerald-500/10')}
              >
                <TableCell>
                  <div className='flex flex-wrap items-center gap-1.5'>
                    <span className='font-medium'>{channel.channel_name}</span>
                    {loss && (
                      <Badge
                        variant='outline'
                        className='border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
                      >
                        {t('Loss')}
                      </Badge>
                    )}
                    {channel.balance_low && (
                      <Badge variant='destructive'>{t('Low balance')}</Badge>
                    )}
                    {channel.duplicate_key && (
                      <Tooltip>
                        <TooltipTrigger asChild>
                          <Badge variant='secondary'>{t('Shared key')}</Badge>
                        </TooltipTrigger>
                        <TooltipContent>
                          {t(
                            'Cost is counted once and split by local usage across {{channels}}',
                            {
                              channels: (channel.duplicate_key_group ?? [])
                                .map((id) => `#${id}`)
                                .join(' / '),
                            }
                          )}
                        </TooltipContent>
                      </Tooltip>
                    )}
                    <UnitRateBadge rate={channel.upstream_unit_rate} />
                    {props.configuredRateChannelIds != null &&
                      !props.configuredRateChannelIds.has(
                        channel.channel_id
                      ) && <MissingUnitRateBadge />}
                    {(channel.key_rotation_count ?? 0) > 0 && (
                      <Button
                        type='button'
                        size='sm'
                        variant='ghost'
                        className='h-6 gap-1 px-1.5 text-xs'
                        onClick={() => props.onShowKeys(channel.channel_id)}
                      >
                        <KeyRound className='size-3' />
                        {t('Key rotated')}
                      </Button>
                    )}
                  </div>
                  <div className='text-muted-foreground text-xs'>
                    #{channel.channel_id}
                  </div>
                </TableCell>
                <TableCell className='text-muted-foreground text-xs'>
                  {upstreamTypeLabel(t, channel.upstream_type)}
                </TableCell>
                <TableCell className='text-right tabular-nums'>
                  {formatAmount(channel.local_cost)}
                </TableCell>
                <TableCell
                  className={cn(
                    'text-right tabular-nums',
                    channel.upstream_unit_rate > 1 &&
                      'font-medium text-amber-600 dark:text-amber-400'
                  )}
                >
                  {formatAmount(channel.upstream_cost)}
                </TableCell>
                <TableCell className='text-right tabular-nums'>
                  <span
                    className={cn(
                      profitability != null &&
                        profitability < 1 &&
                        'text-emerald-600 dark:text-emerald-400'
                    )}
                  >
                    {profitability == null
                      ? '—'
                      : `${(profitability * 100).toFixed(2)}%`}
                  </span>
                </TableCell>
                <TableCell
                  className={cn(
                    'text-right font-medium tabular-nums',
                    getProfitClassName(channel.profit)
                  )}
                >
                  {formatAmount(channel.profit)}
                </TableCell>
                <TableCell className='text-right tabular-nums'>
                  {formatAmount(channel.upstream_balance)}
                </TableCell>
                <TableCell className='text-right tabular-nums'>
                  {`${channel.covered_days}/${channel.total_days}`}
                </TableCell>
                <TableCell>
                  <StatusBadge channel={channel} />
                </TableCell>
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
    </div>
  )
}

interface ProfitChartProps {
  points: ReconciliationHistoryPoint[]
}

function ProfitChart(props: ProfitChartProps) {
  const { t } = useTranslation()
  const formatAmount = useAmountFormatter()

  return (
    <div className='h-64 w-full'>
      <ResponsiveContainer width='100%' height='100%'>
        <BarChart
          data={props.points}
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
            dataKey='upstream_cost'
            name={t('Upstream cost')}
            fill='var(--chart-1)'
            maxBarSize={18}
          />
          <Bar
            dataKey='local_cost'
            name={t('Local cost')}
            fill='var(--chart-2)'
            maxBarSize={18}
          />
          <Bar
            dataKey='profit'
            name={t('Channel profit')}
            fill='var(--chart-3)'
            maxBarSize={18}
          />
        </BarChart>
      </ResponsiveContainer>
    </div>
  )
}

interface HistoryTableProps {
  points: ReconciliationHistoryPoint[]
}

function HistoryTable(props: HistoryTableProps) {
  const { t } = useTranslation()
  const formatAmount = useAmountFormatter()

  if (props.points.length === 0) {
    return <EmptyState title={t('No data')} bordered />
  }

  const ordered = [...props.points].reverse()

  return (
    <div className='overflow-x-auto'>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('Date')}</TableHead>
            <TableHead className='text-right'>{t('Upstream cost')}</TableHead>
            <TableHead className='text-right'>{t('Local cost')}</TableHead>
            <TableHead className='text-right'>{t('Channel profit')}</TableHead>
            <TableHead className='text-right'>
              {t('Covered channels')}
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {ordered.map((point) => (
            <TableRow key={point.date}>
              <TableCell className='tabular-nums'>
                {point.date}
                {!point.finalized && (
                  <Badge variant='outline' className='ml-2'>
                    {t('Today')}
                  </Badge>
                )}
              </TableCell>
              <TableCell className='text-right tabular-nums'>
                {formatAmount(point.upstream_cost)}
              </TableCell>
              <TableCell className='text-right tabular-nums'>
                {formatAmount(point.local_cost)}
              </TableCell>
              <TableCell
                className={cn(
                  'text-right font-medium tabular-nums',
                  getProfitClassName(point.profit)
                )}
              >
                {formatAmount(point.profit)}
              </TableCell>
              <TableCell className='text-right tabular-nums'>
                {`${point.covered_channels}/${point.channel_count}`}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

interface HistorySectionProps {
  history: ReconciliationHistory | undefined
}

function HistorySection(props: HistorySectionProps) {
  const { t } = useTranslation()

  return (
    <div className='space-y-3'>
      <div>
        <h2 className='text-sm font-medium'>{t('Profit history')}</h2>
        <p className='text-muted-foreground text-xs'>{t(LEDGER_NOTE)}</p>
      </div>

      {props.history != null && props.history.points.length > 0 && (
        <>
          <ProfitChart points={props.history.points} />
          <HistoryTable points={props.history.points} />
        </>
      )}
    </div>
  )
}

interface DuplicateKeyWarningProps {
  groups: ReconciliationDuplicateKeyGroup[]
}

function DuplicateKeyWarning(props: DuplicateKeyWarningProps) {
  const { t } = useTranslation()

  if (props.groups.length === 0) return null

  return (
    <div className='flex gap-2.5 rounded-lg border border-amber-500/40 bg-amber-500/10 px-4 py-3'>
      <AlertTriangle className='mt-0.5 size-4 shrink-0 text-amber-600 dark:text-amber-400' />
      <div className='space-y-1'>
        <p className='text-sm font-medium'>{t('Duplicate upstream keys')}</p>
        <p className='text-muted-foreground text-xs'>
          {t(
            'Channels sharing one upstream key report the same usage; the shared cost is counted once and split by local usage.'
          )}
        </p>
        <ul className='space-y-1 text-xs'>
          {props.groups.map((group) => (
            <li key={group.channel_ids.join('-')} className='tabular-nums'>
              {group.channel_names
                .map((name, index) => `${name} (#${group.channel_ids[index]})`)
                .join(' / ')}
            </li>
          ))}
        </ul>
      </div>
    </div>
  )
}

type RangePreset = 'today' | 'week' | 'month' | 'custom'

const DATE_FORMAT = 'YYYY-MM-DD'

function presetRange(preset: Exclude<RangePreset, 'custom'>): {
  start: string
  end: string
} {
  const now = dayjs()
  const end = now.format(DATE_FORMAT)
  if (preset === 'week') {
    // Week starts on Monday, matching the ledger's Asia/Shanghai day boundary.
    return {
      start: now.subtract((now.day() + 6) % 7, 'day').format(DATE_FORMAT),
      end,
    }
  }
  if (preset === 'month') {
    return { start: now.startOf('month').format(DATE_FORMAT), end }
  }
  return { start: end, end }
}

export function ReconciliationPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const today = dayjs().format(DATE_FORMAT)
  const [preset, setPreset] = useState<RangePreset>('today')
  const [startDate, setStartDate] = useState(today)
  const [endDate, setEndDate] = useState(today)

  const rangeInvalid = startDate > endDate

  const [keyChannelId, setKeyChannelId] = useState<number | null>(null)
  const [unitRateOpen, setUnitRateOpen] = useState(false)

  const taskStatusQuery = useQuery({
    queryKey: [...QUERY_ROOT_KEY, 'task-status'],
    retry: false,
    meta: { errorToast: false },
    refetchInterval: 60_000,
    queryFn: () => getReconciliationTaskStatus(),
  })

  const rangeQuery = useQuery({
    queryKey: [...QUERY_ROOT_KEY, 'range', startDate, endDate],
    enabled: !rangeInvalid,
    retry: false,
    meta: { errorToast: false },
    queryFn: ({ signal }) => getReconciliationRange(startDate, endDate, signal),
  })

  const historyQuery = useQuery({
    queryKey: [...QUERY_ROOT_KEY, 'history', startDate, endDate],
    // Wait for the range query so the ledger backfill runs once instead of
    // hitting the upstream with duplicated requests.
    enabled: !rangeInvalid && !rangeQuery.isPending,
    retry: false,
    meta: { errorToast: false },
    queryFn: ({ signal }) =>
      getReconciliationHistory(startDate, endDate, signal),
  })

  const unitRatesQuery = useQuery({
    queryKey: [...QUERY_ROOT_KEY, 'unit-rates'],
    retry: false,
    meta: { errorToast: false },
    queryFn: ({ signal }) => getReconciliationUnitRates(signal),
  })

  // Undefined while loading, so no channel is marked as missing a rate before
  // the configured list is known.
  const configuredRateChannelIds = useMemo(() => {
    if (unitRatesQuery.data == null) return undefined
    return new Set(unitRatesQuery.data.map((item) => item.channel_id))
  }, [unitRatesQuery.data])

  const [confirmExisting, setConfirmExisting] = useState(false)

  const reconcileMutation = useMutation({
    mutationFn: () => refreshReconciliationRange(startDate, endDate),
    onSuccess: () => {
      toast.success(t('Ledger refreshed'))
      void queryClient.invalidateQueries({ queryKey: QUERY_ROOT_KEY })
    },
    onError: (error) => {
      toast.error(getServerErrorMessage(error, t('Failed to reconcile')))
    },
  })

  const startReconcile = async () => {
    if (rangeInvalid) return
    try {
      const coverage = await getReconciliationCoverage(startDate, endDate)
      if (coverage.completed_dates.length > 0) {
        setConfirmExisting(true)
        return
      }
    } catch {
      // Coverage is an advisory probe; reconcile anyway when it fails.
    }
    reconcileMutation.mutate()
  }

  const exportMutation = useMutation({
    mutationFn: () => downloadReconciliationCsv(startDate, endDate),
    onSuccess: (blob) => {
      const url = URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = url
      link.download = `reconciliation-${startDate}-${endDate}.csv`
      document.body.append(link)
      link.click()
      link.remove()
      URL.revokeObjectURL(url)
    },
    onError: (error) => {
      toast.error(getServerErrorMessage(error, t('Failed to export')))
    },
  })

  const applyPreset = (next: Exclude<RangePreset, 'custom'>) => {
    const range = presetRange(next)
    setPreset(next)
    setStartDate(range.start)
    setEndDate(range.end)
  }

  const range = rangeQuery.data
  const presetButtons: Array<{
    preset: Exclude<RangePreset, 'custom'>
    label: string
  }> = [
    { preset: 'today', label: t('Today') },
    { preset: 'week', label: t('Current week') },
    { preset: 'month', label: t('Current month') },
  ]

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
        <div className='flex flex-wrap items-center gap-2'>
          <div className='flex items-center gap-1'>
            {presetButtons.map((item) => (
              <Button
                key={item.preset}
                type='button'
                size='sm'
                variant={preset === item.preset ? 'default' : 'outline'}
                onClick={() => applyPreset(item.preset)}
              >
                {item.label}
              </Button>
            ))}
          </div>
          <Input
            type='date'
            aria-label={t('Start date')}
            className='h-9 w-auto'
            value={startDate}
            max={endDate || today}
            onChange={(event) => {
              setStartDate(event.target.value)
              setPreset('custom')
            }}
          />
          <span className='text-muted-foreground text-xs'>–</span>
          <Input
            type='date'
            aria-label={t('End date')}
            className='h-9 w-auto'
            value={endDate}
            min={startDate || undefined}
            max={today}
            onChange={(event) => {
              setEndDate(event.target.value)
              setPreset('custom')
            }}
          />
          <Button
            type='button'
            onClick={() => void startReconcile()}
            disabled={rangeInvalid || reconcileMutation.isPending}
          >
            {reconcileMutation.isPending ? (
              <Loader2 className='size-4 animate-spin' />
            ) : (
              <RefreshCw className='size-4' />
            )}
            {reconcileMutation.isPending
              ? t('Reconciling')
              : t('Start reconciliation')}
          </Button>
          <Button
            type='button'
            variant='outline'
            onClick={() => exportMutation.mutate()}
            disabled={rangeInvalid || exportMutation.isPending}
          >
            {exportMutation.isPending ? (
              <Loader2 className='size-4 animate-spin' />
            ) : (
              <Download className='size-4' />
            )}
            {t('Export CSV')}
          </Button>
          <Button
            type='button'
            variant='outline'
            onClick={() => setUnitRateOpen(true)}
          >
            <Settings2 className='size-4' />
            {t('Upstream face value factor settings')}
          </Button>
        </div>
      </header>

      <div className='space-y-4'>
        <TaskStatusBar
          status={taskStatusQuery.data}
          isLoading={taskStatusQuery.isPending}
        />
        {rangeInvalid && (
          <p className='text-destructive text-xs'>
            {t('End date must be on or after the start date')}
          </p>
        )}

        {rangeQuery.isPending && !rangeInvalid && <LoadingState />}

        {rangeQuery.isError && !rangeInvalid && (
          <ErrorState
            title={t('Could not load reconciliation')}
            onRetry={() => void rangeQuery.refetch()}
          />
        )}

        {range != null && rangeQuery.isSuccess && (
          <div className='space-y-4'>
            <SummaryCards summary={range.summary} />
            <DuplicateKeyWarning groups={range.duplicate_key_groups ?? []} />
            <Card size='sm'>
              <CardContent className='px-0'>
                <ChannelsTable
                  channels={range.channels}
                  configuredRateChannelIds={configuredRateChannelIds}
                  onShowKeys={setKeyChannelId}
                />
              </CardContent>
            </Card>
            <DifferencesPanel startDate={startDate} endDate={endDate} />
            <BreakdownPanel startDate={startDate} endDate={endDate} />
          </div>
        )}

        <Card size='sm'>
          <CardContent className='px-4 space-y-3'>
            <HistorySection history={historyQuery.data} />
            {historyQuery.isPending && !rangeInvalid && <LoadingState />}
            {historyQuery.isError && !rangeInvalid && (
              <ErrorState
                title={t('Could not load reconciliation')}
                onRetry={() => void historyQuery.refetch()}
              />
            )}
          </CardContent>
        </Card>
      </div>

      <ConfirmDialog
        open={confirmExisting}
        onOpenChange={setConfirmExisting}
        title={t('Reconcile again')}
        desc={t('Ledger already exists locally. Reconcile again?')}
        confirmText={t('Start reconciliation')}
        isLoading={reconcileMutation.isPending}
        handleConfirm={() => {
          setConfirmExisting(false)
          reconcileMutation.mutate()
        }}
      />

      <KeyHistoryDialog
        channelId={keyChannelId}
        onOpenChange={(open) => {
          if (!open) setKeyChannelId(null)
        }}
      />

      <UnitRateDialog open={unitRateOpen} onOpenChange={setUnitRateOpen} />
    </section>
  )
}
