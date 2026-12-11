import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Bird, Play, RefreshCw, Save } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { toIntlLocale } from '@/i18n/languages'
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import {
  PELICAN_DEFAULT_INTERVAL,
  PELICAN_MAX_INTERVAL,
  PELICAN_MIN_INTERVAL,
  pelicanListResponseSchema,
  type PelicanChannel,
} from './schema'

async function fetchPelicanConfig(signal?: AbortSignal) {
  const result = await api.get('/api/channel/pelican', { signal })
  return pelicanListResponseSchema.parse(requireServerSuccess(result.data)).data
}

async function savePelicanConfig(
  channelId: number,
  enabled: boolean,
  intervalMinutes: number
) {
  await api.put(`/api/channel/pelican/${channelId}`, {
    pelican_enabled: enabled,
    pelican_interval_minutes: intervalMinutes,
  })
}

async function runPelicanTest(channelId: number) {
  await api.post(`/api/channel/pelican/${channelId}/run`)
}

function lastTestedAt(channel: PelicanChannel): number {
  let latest = 0
  for (const model of channel.models) {
    for (const result of model.results) {
      if (result.created_at > latest) latest = result.created_at
    }
  }
  return latest
}

function ChannelRow(props: { channel: PelicanChannel }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language) ?? 'en'
  const queryClient = useQueryClient()
  const [enabled, setEnabled] = useState(props.channel.pelican_enabled)
  const [interval, setIntervalMinutes] = useState(
    props.channel.pelican_interval_minutes || PELICAN_DEFAULT_INTERVAL
  )

  useEffect(() => {
    setEnabled(props.channel.pelican_enabled)
    setIntervalMinutes(
      props.channel.pelican_interval_minutes || PELICAN_DEFAULT_INTERVAL
    )
  }, [props.channel.pelican_enabled, props.channel.pelican_interval_minutes])

  const saveMutation = useMutation({
    mutationFn: () => savePelicanConfig(props.channel.id, enabled, interval),
    onSuccess: () => {
      toast.success(t('Settings saved'))
      void queryClient.invalidateQueries({ queryKey: ['pelican-config'] })
      void queryClient.invalidateQueries({ queryKey: ['pelican-channels'] })
    },
    onError: () => toast.error(t('Settings could not be saved')),
  })

  const runMutation = useMutation({
    mutationFn: () => runPelicanTest(props.channel.id),
    onSuccess: () => {
      toast.success(t('Test started'))
      window.setTimeout(() => {
        void queryClient.invalidateQueries({ queryKey: ['pelican-config'] })
        void queryClient.invalidateQueries({ queryKey: ['pelican-channels'] })
      }, 3000)
    },
    onError: () => toast.error(t('Test could not start')),
  })

  const testedAt = lastTestedAt(props.channel)
  const intervalValid =
    interval >= PELICAN_MIN_INTERVAL && interval <= PELICAN_MAX_INTERVAL
  const dirty =
    enabled !== props.channel.pelican_enabled ||
    interval !== (props.channel.pelican_interval_minutes || PELICAN_DEFAULT_INTERVAL)

  return (
    <article
      className={cn(
        'grid items-center gap-4 rounded-xl border bg-white/85 p-4 transition sm:grid-cols-[minmax(0,1fr)_auto_auto_auto] lg:grid-cols-[minmax(0,1.4fr)_auto_auto_auto_auto] dark:bg-slate-900/70',
        enabled
          ? 'border-amber-700/25 dark:border-amber-400/20'
          : 'border-slate-200/80 dark:border-white/10'
      )}
    >
      <div className='min-w-0'>
        <div className='flex items-center gap-2'>
          <h2 className='truncate text-sm font-semibold'>{props.channel.name}</h2>
          <span className='text-muted-foreground font-mono text-[11px]'>
            #{props.channel.id}
          </span>
        </div>
        <p className='text-muted-foreground mt-1 text-xs'>
          {t('{{count}} models', { count: props.channel.models.length })}
          {' · '}
          {testedAt > 0
            ? t('Last tested {{time}}', {
                time: new Intl.DateTimeFormat(locale, {
                  month: 'short',
                  day: 'numeric',
                  hour: '2-digit',
                  minute: '2-digit',
                }).format(new Date(testedAt * 1000)),
              })
            : t('Never tested')}
        </p>
      </div>

      <div className='flex items-center gap-2'>
        <Switch
          id={`pelican-enabled-${props.channel.id}`}
          checked={enabled}
          onCheckedChange={(value) => setEnabled(Boolean(value))}
        />
        <Label
          htmlFor={`pelican-enabled-${props.channel.id}`}
          className='cursor-pointer text-xs font-medium whitespace-nowrap'
        >
          {t('Show & test')}
        </Label>
      </div>

      <div className='flex items-center gap-2'>
        <Input
          aria-label={t('Test interval in minutes')}
          className='w-24'
          type='number'
          min={PELICAN_MIN_INTERVAL}
          max={PELICAN_MAX_INTERVAL}
          value={Number.isFinite(interval) ? interval : ''}
          onChange={(event) => setIntervalMinutes(Number(event.target.value))}
          aria-invalid={!intervalValid}
        />
        <span className='text-muted-foreground text-xs whitespace-nowrap'>
          {t('minutes')}
        </span>
      </div>

      <Button
        variant='outline'
        size='sm'
        disabled={!props.channel.pelican_enabled || runMutation.isPending}
        onClick={() => runMutation.mutate()}
        title={t('Run one test now')}
      >
        {runMutation.isPending ? (
          <RefreshCw aria-hidden className='size-4 animate-spin' />
        ) : (
          <Play aria-hidden className='size-4' />
        )}
        {t('Run now')}
      </Button>

      <Button
        size='sm'
        disabled={!dirty || !intervalValid || saveMutation.isPending}
        onClick={() => saveMutation.mutate()}
      >
        <Save aria-hidden className='size-4' />
        {t('Save')}
      </Button>
    </article>
  )
}

export function PelicanConfigPage() {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: ['pelican-config'],
    queryFn: ({ signal }) => fetchPelicanConfig(signal),
    retry: false,
    meta: { errorToast: false },
  })

  const enabledCount = query.data?.filter((channel) => channel.pelican_enabled).length ?? 0

  let content
  if (query.isPending) {
    content = <LoadingState message={t('Loading channels...')} />
  } else if (query.isError) {
    content = (
      <ErrorState
        title={t('Could not load channel settings')}
        onRetry={() => void query.refetch()}
      />
    )
  } else if (query.data.length === 0) {
    content = (
      <EmptyState
        icon={Bird}
        title={t('No channels yet')}
        description={t('Create a channel first, then enable Pelican Test here.')}
      />
    )
  } else {
    content = (
      <div className='flex flex-col gap-3'>
        {query.data.map((channel) => (
          <ChannelRow key={channel.id} channel={channel} />
        ))}
      </div>
    )
  }

  return (
    <div className='mx-auto w-full max-w-[1200px] py-6 sm:py-8'>
      <header className='mb-6 flex flex-col gap-4 border-b border-amber-900/10 pb-5 sm:flex-row sm:items-end sm:justify-between dark:border-white/10'>
        <div>
          <p className='text-[11px] font-semibold tracking-[0.3em] text-amber-700/80 uppercase dark:text-amber-400/80'>
            {t('Model atelier')}
          </p>
          <h1 className='font-serif mt-2 text-2xl font-semibold tracking-tight sm:text-3xl'>
            {t('Pelican Test Settings')}
          </h1>
          <p className='text-muted-foreground mt-2 max-w-2xl text-sm leading-relaxed'>
            {t('Turn a channel on to show its models on the Pelican Test page and test them on a schedule. Off by default; every run calls each text model of the channel and may incur upstream usage.')}
          </p>
        </div>
        <Button
          variant='outline'
          size='sm'
          onClick={() => void query.refetch()}
          disabled={query.isFetching}
          className='self-start sm:self-auto'
        >
          <RefreshCw
            aria-hidden
            className={cn('size-4', query.isFetching && 'animate-spin')}
          />
          {t('Refresh')}
        </Button>
      </header>

      <div className='mb-5 flex flex-wrap items-center gap-x-6 gap-y-2 rounded-lg border border-amber-700/20 bg-amber-50/60 px-4 py-3 text-xs text-amber-900 dark:border-amber-400/20 dark:bg-amber-400/5 dark:text-amber-200'>
        <span className='inline-flex items-center gap-1.5 font-medium'>
          <Bird aria-hidden className='size-3.5' />
          {t('{{count}} channels are showing artwork', { count: enabledCount })}
        </span>
        <span>{t('Turning a channel off hides its artwork immediately and stops future runs.')}</span>
      </div>

      {content}

      <footer className='text-muted-foreground mt-8 border-t border-slate-200/70 pt-4 text-xs dark:border-white/10'>
        {t('The interval is per channel, from {{min}} to {{max}} minutes. Default is {{default}} minutes.', {
          min: PELICAN_MIN_INTERVAL,
          max: PELICAN_MAX_INTERVAL,
          default: PELICAN_DEFAULT_INTERVAL,
        })}
      </footer>
    </div>
  )
}
