import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { toIntlLocale } from '@/i18n/languages'
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import { formatDateTime, formatDuration } from './format'
import {
  pelicanHistoryClearResponseSchema,
  pelicanOverviewResponseSchema,
  type PelicanOverviewModel,
  type PelicanOverviewReason,
} from './schema'

type StatusFilter = 'all' | 'shown' | 'disabled' | 'hidden'

const STATUS_FILTERS: { value: StatusFilter; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'shown', label: 'Shown' },
  { value: 'disabled', label: 'Channel disabled' },
  { value: 'hidden', label: 'Hidden' },
]

const REASON_LABELS: Record<PelicanOverviewReason, string> = {
  visible: 'Shown on the Pelican page',
  history_only: 'History kept (not selected for Pelican, still shown)',
  pending: 'Waiting for the first test (shown as pending)',
  channel_disabled: 'Channel disabled (shown grayed on the Pelican page)',
  group_disabled: 'Group has the Pelican test off (not shown)',
  model_unavailable: 'Model is no longer on the channel (not shown)',
  no_results: 'No results (not shown)',
}

type CleanupTarget = {
  channelIds: number[]
  results: number
  channels: number
  channelName?: string
}

function errorMessage(error: unknown): string {
  if (error instanceof Error) return error.message
  return String(error)
}

function reasonVariant(
  visible: boolean,
  reason: PelicanOverviewReason
): 'secondary' | 'warning' | 'destructive' {
  if (!visible) return 'destructive'
  if (reason === 'channel_disabled') return 'warning'
  return 'secondary'
}

function matchesStatusFilter(
  model: PelicanOverviewModel,
  filter: StatusFilter
): boolean {
  if (filter === 'all') return true
  if (filter === 'disabled') return model.reason === 'channel_disabled'
  if (filter === 'hidden') return !model.visible
  return model.visible && model.reason !== 'channel_disabled'
}

function fetchOverview(signal?: AbortSignal) {
  return api.get('/api/channel/pelican/overview', { signal }).then((result) => {
    return pelicanOverviewResponseSchema.parse(
      requireServerSuccess(result.data)
    ).data
  })
}

export function PelicanResultsPanel() {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language) ?? 'en'
  const [cleanup, setCleanup] = useState<CleanupTarget | null>(null)
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all')
  const query = useQuery({
    queryKey: ['pelican-overview'],
    queryFn: ({ signal }) => fetchOverview(signal),
    refetchInterval: 60_000,
    retry: false,
    meta: { errorToast: false },
  })

  const clearMutation = useMutation({
    mutationFn: async (target: CleanupTarget) => {
      const result = await api.post('/api/channel/pelican/history/clear', {
        channel_ids: target.channelIds,
      })
      return pelicanHistoryClearResponseSchema.parse(
        requireServerSuccess(result.data)
      ).data
    },
    onSuccess: (data) => {
      toast.success(
        t('Cleared {{count}} test results', { count: data.deleted })
      )
      setCleanup(null)
      void queryClient.invalidateQueries({ queryKey: ['pelican-overview'] })
      void queryClient.invalidateQueries({ queryKey: ['pelican-config'] })
      void queryClient.invalidateQueries({ queryKey: ['pelican-groups'] })
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  if (query.isPending) {
    return <LoadingState message={t('Loading test results...')} />
  }
  if (query.isError) {
    return (
      <ErrorState
        title={t('Could not load the Pelican test results')}
        onRetry={() => void query.refetch()}
      />
    )
  }

  const summary = query.data.summary
  const statusLabels = {
    success: t('Artwork ready'),
    failed: t('No artwork'),
    unsupported: t('Not a text model'),
  }
  const clearDisabledDisabled =
    summary.disabled_channel_results === 0 || clearMutation.isPending

  let confirmDescription = ''
  if (cleanup) {
    if (cleanup.channelName) {
      confirmDescription = t(
        'This deletes {{results}} test results from channel {{channel}}. It cannot be undone.',
        { results: cleanup.results, channel: cleanup.channelName }
      )
    } else {
      confirmDescription = t(
        'This deletes {{results}} test results from {{channels}} disabled channels. It cannot be undone.',
        { results: cleanup.results, channels: cleanup.channels }
      )
    }
  }

  const filteredGroups = query.data.groups
    .map((group) => {
      const channels = group.channels
        .map((channel) => {
          const models = channel.models.filter((model) =>
            matchesStatusFilter(model, statusFilter)
          )
          return { ...channel, models }
        })
        .filter(
          (channel) => statusFilter === 'all' || channel.models.length > 0
        )
      return { ...group, channels }
    })
    .filter((group) => statusFilter === 'all' || group.channels.length > 0)

  return (
    <div className='space-y-5'>
      <div className='grid gap-3 sm:grid-cols-2 lg:grid-cols-4'>
        <Card className='gap-2 py-4'>
          <CardHeader className='px-4'>
            <CardDescription>{t('Pelican groups')}</CardDescription>
            <CardTitle className='text-2xl'>
              {t('{{enabled}} / {{total}} enabled', {
                enabled: summary.enabled_groups,
                total: summary.groups,
              })}
            </CardTitle>
          </CardHeader>
        </Card>
        <Card className='gap-2 py-4'>
          <CardHeader className='px-4'>
            <CardDescription>{t('Channels')}</CardDescription>
            <CardTitle className='text-2xl tabular-nums'>
              {summary.channels}
            </CardTitle>
            <p className='text-muted-foreground text-xs'>
              {t('{{enabled}} enabled · {{disabled}} disabled', {
                enabled: summary.enabled_channels,
                disabled: summary.disabled_channels,
              })}
            </p>
          </CardHeader>
        </Card>
        <Card className='gap-2 py-4'>
          <CardHeader className='px-4'>
            <CardDescription>{t('Test results')}</CardDescription>
            <CardTitle className='text-2xl tabular-nums'>
              {summary.results}
            </CardTitle>
          </CardHeader>
        </Card>
        <Card className='gap-2 py-4'>
          <CardHeader className='px-4'>
            <CardDescription>{t('Disabled channel results')}</CardDescription>
            <CardTitle className='text-2xl tabular-nums'>
              {summary.disabled_channel_results}
            </CardTitle>
          </CardHeader>
        </Card>
      </div>

      <div className='flex flex-wrap items-center justify-between gap-3'>
        <p className='text-muted-foreground text-xs'>
          {t(
            'This view explains why each model is shown or hidden on the Pelican page.'
          )}
        </p>
        <Button
          size='sm'
          variant='destructive'
          disabled={clearDisabledDisabled}
          onClick={() =>
            setCleanup({
              channelIds: [],
              results: summary.disabled_channel_results,
              channels: summary.disabled_channels,
            })
          }
        >
          <Trash2 aria-hidden className='size-4' />
          {t('Clear disabled channel history')}
        </Button>
      </div>

      <div className='flex flex-wrap items-center gap-2'>
        <span className='text-muted-foreground text-xs font-medium'>
          {t('Status')}
        </span>
        {STATUS_FILTERS.map((filter) => (
          <Button
            key={filter.value}
            type='button'
            size='sm'
            variant={statusFilter === filter.value ? 'default' : 'outline'}
            aria-pressed={statusFilter === filter.value}
            onClick={() => setStatusFilter(filter.value)}
          >
            {t(filter.label)}
          </Button>
        ))}
      </div>

      {query.data.groups.length === 0 && (
        <p className='text-muted-foreground rounded-xl border border-dashed border-slate-300/70 px-4 py-8 text-center text-sm dark:border-white/10'>
          {t('No Pelican groups yet.')}
        </p>
      )}
      {query.data.groups.length > 0 && filteredGroups.length === 0 && (
        <p className='text-muted-foreground rounded-xl border border-dashed border-slate-300/70 px-4 py-8 text-center text-sm dark:border-white/10'>
          {t('No results match the current filter.')}
        </p>
      )}
      {query.data.groups.length > 0 &&
        filteredGroups.map((group) => (
          <Card key={group.group}>
            <CardHeader className='flex flex-row flex-wrap items-start justify-between gap-2 space-y-0'>
              <div>
                <CardTitle className='flex items-center gap-2 text-base'>
                  <span className='truncate'>{group.group}</span>
                  <Badge variant={group.enabled ? 'secondary' : 'outline'}>
                    {group.enabled ? t('On') : t('Off')}
                  </Badge>
                  {group.running && (
                    <Badge variant='warning'>{t('Testing')}</Badge>
                  )}
                </CardTitle>
                <CardDescription>
                  {t('{{count}} channels', {
                    count: group.channels.length,
                  })}
                </CardDescription>
              </div>
            </CardHeader>
            <CardContent className='space-y-3'>
              {group.channels.length === 0 ? (
                <p className='text-muted-foreground rounded-lg border border-dashed border-slate-300/70 px-3 py-4 text-center text-xs dark:border-white/10'>
                  {t(
                    'No channels with Pelican models or history in this group.'
                  )}
                </p>
              ) : (
                group.channels.map((channel) => (
                  <div
                    key={channel.id}
                    className='overflow-hidden rounded-lg border border-slate-200/70 dark:border-white/10'
                  >
                    <div className='flex flex-wrap items-center justify-between gap-2 bg-slate-50/70 px-3 py-2 dark:bg-white/5'>
                      <div className='flex min-w-0 items-center gap-2'>
                        <span className='truncate text-sm font-medium'>
                          {channel.name}
                        </span>
                        <span className='text-muted-foreground font-mono text-[10px]'>
                          #{channel.id}
                        </span>
                        {channel.removed && (
                          <Badge variant='destructive'>{t('Disabled')}</Badge>
                        )}
                      </div>
                      <div className='flex items-center gap-2'>
                        <span className='text-muted-foreground text-[11px]'>
                          {t('{{count}} results', {
                            count: channel.result_count,
                          })}
                        </span>
                        {channel.removed && channel.result_count > 0 && (
                          <Button
                            size='sm'
                            variant='outline'
                            disabled={clearMutation.isPending}
                            onClick={() =>
                              setCleanup({
                                channelIds: [channel.id],
                                results: channel.result_count,
                                channels: 1,
                                channelName: channel.name,
                              })
                            }
                          >
                            <Trash2 aria-hidden className='size-3.5' />
                            {t('Clear history')}
                          </Button>
                        )}
                      </div>
                    </div>
                    <div className='divide-y divide-slate-200/70 dark:divide-white/10'>
                      {channel.models.map((model) => (
                        <div
                          key={model.name}
                          className='flex flex-wrap items-center justify-between gap-2 px-3 py-2'
                        >
                          <div className='min-w-0'>
                            <p className='truncate font-mono text-xs font-medium'>
                              {model.name}
                            </p>
                            <p className='text-muted-foreground text-[11px]'>
                              {model.latest
                                ? `${formatDateTime(model.latest.created_at, locale)} · ${statusLabels[model.latest.status]} · ${formatDuration(model.latest.duration_ms)}`
                                : t('No result yet')}
                            </p>
                          </div>
                          <div className='flex flex-wrap items-center gap-2'>
                            <span className='text-muted-foreground text-[11px]'>
                              {t('{{count}} results', {
                                count: model.result_count,
                              })}
                            </span>
                            <Badge
                              variant={reasonVariant(
                                model.visible,
                                model.reason
                              )}
                            >
                              {t(REASON_LABELS[model.reason])}
                            </Badge>
                          </div>
                        </div>
                      ))}
                    </div>
                  </div>
                ))
              )}
            </CardContent>
          </Card>
        ))}

      <ConfirmDialog
        open={cleanup !== null}
        onOpenChange={(open) => {
          if (!open) setCleanup(null)
        }}
        title={t('Clear disabled channel history?')}
        desc={confirmDescription}
        confirmText={t('Clear history')}
        destructive
        isLoading={clearMutation.isPending}
        handleConfirm={() => {
          if (cleanup) clearMutation.mutate(cleanup)
        }}
      />
    </div>
  )
}
