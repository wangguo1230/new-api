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
import { Check, Loader2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { EmptyState } from '@/components/empty-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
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
import { getServerErrorMessage } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import {
  getReconciliationBreakdown,
  getReconciliationDifferences,
  getReconciliationKeyHistory,
  getReconciliationUnitRates,
  updateReconciliationDifference,
  type ReconciliationBreakdownDimension,
  type ReconciliationDifferenceRow,
  type ReconciliationDifferences,
  type ReconciliationKeyHistoryEntry,
  type ReconciliationTaskStatus,
} from '../api'
import { MissingUnitRateBadge, UnitRateBadge } from './unit-rate-badges'

const QUERY_ROOT_KEY = ['channel-reconciliation'] as const

const DIFFERENCE_CATEGORIES = [
  'shared_key',
  'key_rotated',
  'price_diff',
  'unit_rate',
  'upstream_error',
  'other',
] as const

function formatTimestamp(value: number | null | undefined): string {
  return value == null ? '—' : dayjs.unix(value).format('YYYY-MM-DD HH:mm')
}

function profitClassName(value: number | null | undefined): string {
  if (value == null || value === 0) return 'text-muted-foreground'
  return value > 0
    ? 'text-destructive'
    : 'text-emerald-600 dark:text-emerald-400'
}

function formatUsd(value: number | null | undefined): string {
  if (value == null) return '—'
  const sign = value < 0 ? '-' : ''
  return `${sign}$${Math.abs(value).toFixed(4)}`
}

interface TaskStatusBarProps {
  status: ReconciliationTaskStatus | undefined
  isLoading: boolean
}

export function TaskStatusBar(props: TaskStatusBarProps) {
  const { t } = useTranslation()

  if (props.isLoading || props.status == null) return null

  const status = props.status
  const failed = status.last_status === 'failed'

  return (
    <div
      className={cn(
        'flex flex-wrap items-center gap-x-4 gap-y-1 rounded-lg border px-4 py-2 text-xs',
        failed
          ? 'border-destructive/40 bg-destructive/10'
          : 'border-border bg-muted/30'
      )}
    >
      <span className='font-medium'>{t('Snapshot task')}</span>
      <span className='text-muted-foreground'>
        {t('Every {{minutes}} minutes', {
          minutes: status.interval_minutes,
        })}
      </span>
      <span>
        {t('Last run')}: <span className='tabular-nums'>{formatTimestamp(status.last_run_at)}</span>
        {status.last_status ? ` (${t(status.last_status)})` : ''}
      </span>
      <span>
        {t('Next run')}: <span className='tabular-nums'>{formatTimestamp(status.next_run_at)}</span>
      </span>
      {status.recent_failures > 0 && (
        <span className='text-destructive'>
          {t('{{failureCount}} recent failures', {
            failureCount: status.recent_failures,
          })}
        </span>
      )}
      {failed && status.last_error && (
        <span
          className='text-destructive truncate'
          title={status.last_error}
        >
          {status.last_error}
        </span>
      )}
    </div>
  )
}

interface DifferenceRowEditorProps {
  row: ReconciliationDifferenceRow
  /** Channels that already have a configured rate; undefined while unknown. */
  configuredRateChannelIds: Set<number> | undefined
}

function DifferenceRowEditor(props: DifferenceRowEditorProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [category, setCategory] = useState(props.row.reason_category)
  const [note, setNote] = useState(props.row.note)
  const [manualCost, setManualCost] = useState(
    props.row.manual_upstream_cost == null
      ? ''
      : String(props.row.manual_upstream_cost)
  )
  const [handled, setHandled] = useState(props.row.handled_at != null)

  const mutation = useMutation({
    mutationFn: () => {
      const trimmed = manualCost.trim()
      return updateReconciliationDifference({
        date: props.row.date,
        channel_id: props.row.channel_id,
        reason_category: category,
        note,
        manual_upstream_cost: trimmed === '' ? null : Number(trimmed),
        clear_manual_cost: trimmed === '',
        handled,
      })
    },
    onSuccess: () => {
      toast.success(t('Difference saved'))
      void queryClient.invalidateQueries({ queryKey: QUERY_ROOT_KEY })
    },
    onError: (error) => {
      toast.error(getServerErrorMessage(error, t('Failed to save')))
    },
  })

  return (
    <TableRow className={cn(props.row.handled_at != null && 'opacity-60')}>
      <TableCell className='tabular-nums'>{props.row.date}</TableCell>
      <TableCell>
        <div className='flex flex-wrap items-center gap-1.5'>
          <span className='font-medium'>{props.row.channel_name}</span>
          {props.row.duplicate_key && (
            <Badge variant='secondary'>{t('Shared key')}</Badge>
          )}
          <UnitRateBadge rate={props.row.upstream_unit_rate} />
          {props.configuredRateChannelIds != null &&
            !props.configuredRateChannelIds.has(props.row.channel_id) && (
              <MissingUnitRateBadge />
            )}
        </div>
        <div className='text-muted-foreground text-xs'>
          #{props.row.channel_id}
        </div>
      </TableCell>
      <TableCell className='text-right tabular-nums'>
        {formatUsd(props.row.local_cost)}
      </TableCell>
      <TableCell
        className={cn(
          'text-right tabular-nums',
          props.row.upstream_unit_rate > 1 &&
            'font-medium text-amber-600 dark:text-amber-400'
        )}
      >
        {formatUsd(props.row.upstream_cost)}
      </TableCell>
      <TableCell
        className={cn(
          'text-right font-medium tabular-nums',
          profitClassName(props.row.profit)
        )}
      >
        {formatUsd(props.row.profit)}
      </TableCell>
      <TableCell>
        <NativeSelect
          size='sm'
          value={category}
          aria-label={t('Reason category')}
          onChange={(event) => setCategory(event.target.value)}
        >
          <NativeSelectOption value=''>—</NativeSelectOption>
          {DIFFERENCE_CATEGORIES.map((item) => (
            <NativeSelectOption key={item} value={item}>
              {t(
                {
                  shared_key: 'Shared key',
                  key_rotated: 'Key rotated',
                  price_diff: 'Price difference',
                  unit_rate: 'Upstream face value factor',
                  upstream_error: 'Upstream error',
                  other: 'Other',
                }[item]
              )}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </TableCell>
      <TableCell>
        <Input
          className='h-8 w-40'
          value={note}
          placeholder={t('Note')}
          aria-label={t('Note')}
          onChange={(event) => setNote(event.target.value)}
        />
      </TableCell>
      <TableCell>
        <Input
          className='h-8 w-28'
          value={manualCost}
          inputMode='decimal'
          placeholder={t('Manual upstream cost')}
          aria-label={t('Manual upstream cost')}
          onChange={(event) => setManualCost(event.target.value)}
        />
      </TableCell>
      <TableCell>
        <label className='flex items-center gap-1.5 text-xs'>
          <Checkbox
            checked={handled}
            onCheckedChange={(value) => setHandled(Boolean(value))}
          />
          {t('Handled')}
        </label>
      </TableCell>
      <TableCell>
        <Button
          type='button'
          size='sm'
          variant='outline'
          disabled={mutation.isPending}
          onClick={() => mutation.mutate()}
        >
          {mutation.isPending ? (
            <Loader2 className='size-3.5 animate-spin' />
          ) : (
            <Check className='size-3.5' />
          )}
          {t('Save')}
        </Button>
      </TableCell>
    </TableRow>
  )
}

interface DifferencesPanelProps {
  startDate: string
  endDate: string
}

export function DifferencesPanel(props: DifferencesPanelProps) {
  const { t } = useTranslation()

  const query = useQuery({
    queryKey: [...QUERY_ROOT_KEY, 'differences', props.startDate, props.endDate],
    retry: false,
    meta: { errorToast: false },
    queryFn: ({ signal }) =>
      getReconciliationDifferences(props.startDate, props.endDate, 0.01, signal),
  })

  const unitRatesQuery = useQuery({
    queryKey: [...QUERY_ROOT_KEY, 'unit-rates'],
    retry: false,
    meta: { errorToast: false },
    queryFn: ({ signal }) => getReconciliationUnitRates(signal),
  })

  const configuredRateChannelIds =
    unitRatesQuery.data == null
      ? undefined
      : new Set(unitRatesQuery.data.map((item) => item.channel_id))

  const view: ReconciliationDifferences | undefined = query.data

  return (
    <Card size='sm'>
      <CardContent className='space-y-3 px-4'>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <div>
            <h2 className='text-sm font-medium'>{t('Difference handling')}</h2>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Rows with a profit difference larger than 0.01 USD, waiting for a decision.'
              )}
            </p>
          </div>
          {view != null && (
            <Badge variant={view.pending > 0 ? 'warning' : 'outline'}>
              {t('{{pendingCount}} pending', { pendingCount: view.pending })}
            </Badge>
          )}
        </div>

        {query.isPending && <Loader2 className='size-4 animate-spin' />}
        {view != null && view.rows.length === 0 && (
          <EmptyState title={t('No differences')} bordered />
        )}
        {view != null && view.rows.length > 0 && (
          <div className='overflow-x-auto'>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('Date')}</TableHead>
                  <TableHead>{t('Channel')}</TableHead>
                  <TableHead className='text-right'>{t('Local cost')}</TableHead>
                  <TableHead className='text-right'>
                    {t('Upstream cost')}
                  </TableHead>
                  <TableHead className='text-right'>
                    {t('Channel profit')}
                  </TableHead>
                  <TableHead>{t('Reason category')}</TableHead>
                  <TableHead>{t('Note')}</TableHead>
                  <TableHead>{t('Manual upstream cost')}</TableHead>
                  <TableHead>{t('Handled')}</TableHead>
                  <TableHead />
                </TableRow>
              </TableHeader>
              <TableBody>
                {view.rows.map((row) => (
                  <DifferenceRowEditor
                    key={`${row.date}-${row.channel_id}`}
                    row={row}
                    configuredRateChannelIds={configuredRateChannelIds}
                  />
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </CardContent>
    </Card>
  )
}

interface BreakdownPanelProps {
  startDate: string
  endDate: string
}

export function BreakdownPanel(props: BreakdownPanelProps) {
  const { t } = useTranslation()
  const [dimension, setDimension] =
    useState<ReconciliationBreakdownDimension>('model')

  const query = useQuery({
    queryKey: [
      ...QUERY_ROOT_KEY,
      'breakdown',
      props.startDate,
      props.endDate,
      dimension,
    ],
    retry: false,
    meta: { errorToast: false },
    queryFn: ({ signal }) =>
      getReconciliationBreakdown(
        props.startDate,
        props.endDate,
        dimension,
        0,
        signal
      ),
  })

  const dimensions: Array<{
    value: ReconciliationBreakdownDimension
    label: string
  }> = [
    { value: 'model', label: t('By model') },
    { value: 'user', label: t('By user') },
    { value: 'group', label: t('By group') },
  ]

  return (
    <Card size='sm'>
      <CardContent className='space-y-3 px-4'>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <div>
            <h2 className='text-sm font-medium'>{t('Dimension breakdown')}</h2>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Upstream cost is allocated by each dimension share of local usage.'
              )}
            </p>
          </div>
          <div className='flex items-center gap-1'>
            {dimensions.map((item) => (
              <Button
                key={item.value}
                type='button'
                size='sm'
                variant={dimension === item.value ? 'default' : 'outline'}
                onClick={() => setDimension(item.value)}
              >
                {item.label}
              </Button>
            ))}
          </div>
        </div>

        {query.isPending && <Loader2 className='size-4 animate-spin' />}
        {query.data != null && query.data.rows.length === 0 && (
          <EmptyState title={t('No data')} bordered />
        )}
        {query.data != null && query.data.rows.length > 0 && (
          <>
            <div className='overflow-x-auto'>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('Name')}</TableHead>
                    <TableHead className='text-right'>
                      {t('Local cost')}
                    </TableHead>
                    <TableHead className='text-right'>
                      {t('Allocated upstream cost')}
                    </TableHead>
                    <TableHead className='text-right'>
                      {t('Channel profit')}
                    </TableHead>
                    <TableHead className='text-right'>{t('Share')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {query.data.rows.map((row) => (
                    <TableRow key={row.key}>
                      <TableCell className='font-medium'>{row.label}</TableCell>
                      <TableCell className='text-right tabular-nums'>
                        {formatUsd(row.local_cost)}
                      </TableCell>
                      <TableCell className='text-right tabular-nums'>
                        {formatUsd(row.upstream_cost)}
                      </TableCell>
                      <TableCell
                        className={cn(
                          'text-right font-medium tabular-nums',
                          profitClassName(row.profit)
                        )}
                      >
                        {formatUsd(row.profit)}
                      </TableCell>
                      <TableCell className='text-right tabular-nums'>
                        {(row.share * 100).toFixed(1)}%
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
            {query.data.unallocated_upstream > 0 && (
              <p className='text-muted-foreground text-xs'>
                {t('Unallocated upstream cost')}:{' '}
                {formatUsd(query.data.unallocated_upstream)}
              </p>
            )}
          </>
        )}
      </CardContent>
    </Card>
  )
}

interface KeyHistoryDialogProps {
  channelId: number | null
  onOpenChange: (open: boolean) => void
}

export function KeyHistoryDialog(props: KeyHistoryDialogProps) {
  const { t } = useTranslation()
  const open = props.channelId != null

  const query = useQuery({
    queryKey: [...QUERY_ROOT_KEY, 'keys', props.channelId],
    enabled: open,
    retry: false,
    meta: { errorToast: false },
    queryFn: ({ signal }) =>
      getReconciliationKeyHistory(props.channelId as number, signal),
  })

  const entries: ReconciliationKeyHistoryEntry[] = query.data ?? []

  return (
    <Dialog open={open} onOpenChange={props.onOpenChange}>
      <DialogContent className='sm:max-w-lg'>
        <DialogHeader>
          <DialogTitle>{t('Upstream key history')}</DialogTitle>
          <DialogDescription>
            {t(
              'Every upstream key this channel has used. A rotated key keeps its usage trail.'
            )}
          </DialogDescription>
        </DialogHeader>
        {entries.length === 0 ? (
          <p className='text-muted-foreground text-sm'>{t('No data')}</p>
        ) : (
          <div className='overflow-x-auto'>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('Key')}</TableHead>
                  <TableHead>{t('First seen')}</TableHead>
                  <TableHead>{t('Last seen')}</TableHead>
                  <TableHead />
                </TableRow>
              </TableHeader>
              <TableBody>
                {entries.map((entry) => (
                  <TableRow key={entry.fingerprint}>
                    <TableCell className='font-mono text-xs'>
                      {entry.key_masked}
                    </TableCell>
                    <TableCell className='tabular-nums'>
                      {formatTimestamp(entry.first_seen_at)}
                    </TableCell>
                    <TableCell className='tabular-nums'>
                      {formatTimestamp(entry.last_seen_at)}
                    </TableCell>
                    <TableCell>
                      {entry.current && <Badge>{t('Current')}</Badge>}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}
