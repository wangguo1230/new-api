import { useQuery } from '@tanstack/react-query'
import {
  Bird,
  CircleDashed,
  Clock3,
  RefreshCw,
  TriangleAlert,
  Type,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import { PelicanArtwork } from './artwork'
import {
  countTestedModels,
  latestResult,
  pelicanListResponseSchema,
  type PelicanChannel,
  type PelicanModel,
  type PelicanResult,
} from './schema'

const STATUS_TONES: Record<PelicanResult['status'], string> = {
  success:
    'bg-emerald-600/10 text-emerald-800 ring-emerald-600/25 dark:text-emerald-300',
  failed: 'bg-rose-600/10 text-rose-800 ring-rose-600/25 dark:text-rose-300',
  unsupported:
    'bg-slate-500/10 text-slate-600 ring-slate-500/25 dark:text-slate-300',
}

function usePelicanChannels() {
  return useQuery({
    queryKey: ['pelican-channels'],
    queryFn: async ({ signal }) => {
      const result = await api.get('/api/pelican', { signal })
      return pelicanListResponseSchema.parse(requireServerSuccess(result.data))
        .data
    },
    refetchInterval: 60_000,
    retry: false,
    meta: { errorToast: false },
  })
}

function formatDateTime(timestamp: number, locale: string): string {
  if (!timestamp) return '—'
  return new Intl.DateTimeFormat(locale, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  }).format(new Date(timestamp * 1000))
}

function formatDuration(durationMs: number): string {
  if (durationMs <= 0) return '—'
  if (durationMs < 1000) return `${durationMs} ms`
  return `${(durationMs / 1000).toFixed(1)} s`
}

function nextRunLabel(
  channel: PelicanChannel,
  now: number,
  t: ReturnType<typeof useTranslation>['t']
): string {
  if (channel.pelican_next_at <= 0) return t('Disabled')
  if (channel.pelican_next_at <= now) return t('Due now')
  const minutes = Math.max(1, Math.ceil((channel.pelican_next_at - now) / 60))
  return t('Next run in {{minutes}} min', { minutes })
}

function StatusPill({ status }: { status: PelicanResult['status'] }) {
  const { t } = useTranslation()
  const labels: Record<PelicanResult['status'], string> = {
    success: t('Artwork ready'),
    failed: t('No artwork'),
    unsupported: t('Not a text model'),
  }
  return (
    <span
      className={cn(
        'rounded-full px-2.5 py-0.5 text-[11px] font-semibold ring-1 ring-inset backdrop-blur-sm',
        STATUS_TONES[status]
      )}
    >
      {labels[status]}
    </span>
  )
}

function ArtworkPlaceholder({
  result,
  locale,
}: {
  result: PelicanResult | null
  locale: string
}) {
  const { t } = useTranslation()
  if (!result) {
    return (
      <div className='text-muted-foreground flex size-full flex-col items-center justify-center gap-2 px-4 text-center'>
        <CircleDashed aria-hidden className='size-6' />
        <span className='text-xs'>{t('Not tested yet')}</span>
      </div>
    )
  }
  const failed = result.status === 'failed'
  const Icon = failed ? TriangleAlert : Type
  return (
    <div className='text-muted-foreground flex size-full flex-col items-center justify-center gap-2 px-4 text-center'>
      <Icon aria-hidden className={cn('size-6', failed && 'text-rose-500/80')} />
      <span className='text-xs font-medium'>
        {failed ? t('The model returned no usable SVG') : t('This model does not answer text prompts')}
      </span>
      <span className='text-[11px]'>
        {formatDateTime(result.created_at, locale)} ·{' '}
        {formatDuration(result.duration_ms)}
      </span>
    </div>
  )
}

function HistoryStrip(props: {
  model: PelicanModel
  selectedId: number | undefined
  onSelect: (id: number) => void
}) {
  const { t } = useTranslation()
  if (props.model.results.length <= 1) return null
  return (
    <div className='mt-1'>
      <p className='text-muted-foreground mb-1.5 text-[10px] font-medium tracking-wider uppercase'>
        {t('Last {{count}} runs', { count: props.model.results.length })}
      </p>
      <div className='flex gap-1.5 overflow-x-auto pb-1'>
        {props.model.results.map((result) => (
          <button
            key={result.id}
            type='button'
            title={`${formatDateTime(result.created_at, 'en')} · ${result.status}`}
            aria-label={t('View run at {{time}}', {
              time: formatDateTime(result.created_at, 'en'),
            })}
            aria-pressed={result.id === props.selectedId}
            onClick={() => props.onSelect(result.id)}
            className={cn(
              'size-10 shrink-0 overflow-hidden rounded-md border bg-white/70 ring-offset-1 transition dark:bg-slate-900',
              result.id === props.selectedId
                ? 'border-amber-600 ring-1 ring-amber-600/40'
                : 'border-slate-200 hover:border-amber-500/60 dark:border-white/10'
            )}
          >
            {result.status === 'success' ? (
              <PelicanArtwork
                resultId={result.id}
                alt=''
                className='p-0.5'
              />
            ) : (
              <span
                className={cn(
                  'flex size-full items-center justify-center text-[9px] font-semibold uppercase',
                  result.status === 'failed'
                    ? 'bg-rose-50 text-rose-600 dark:bg-rose-950/40'
                    : 'bg-slate-100 text-slate-500 dark:bg-white/5'
                )}
              >
                {result.status === 'failed' ? t('Failed') : t('N/A')}
              </span>
            )}
          </button>
        ))}
      </div>
    </div>
  )
}

function ModelPlate(props: {
  model: PelicanModel
  index: number
  channelName: string
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language) ?? 'en'
  const [selectedId, setSelectedId] = useState<number | undefined>(
    props.model.results[0]?.id
  )

  useEffect(() => {
    if (!props.model.results.some((result) => result.id === selectedId)) {
      setSelectedId(props.model.results[0]?.id)
    }
  }, [props.model.results, selectedId])

  const selected =
    props.model.results.find((result) => result.id === selectedId) ??
    latestResult(props.model)

  return (
    <article className='group flex flex-col overflow-hidden rounded-2xl border border-slate-200/80 bg-white/85 shadow-sm transition duration-300 hover:-translate-y-0.5 hover:shadow-md dark:border-white/10 dark:bg-slate-900/80'>
      <div className='relative aspect-[4/3] overflow-hidden border-b border-slate-200/70 bg-[linear-gradient(135deg,rgba(251,248,240,0.9),rgba(240,235,224,0.6))] dark:border-white/10 dark:bg-slate-950'>
        <div
          aria-hidden
          className='pointer-events-none absolute inset-0 opacity-60 [background-image:repeating-linear-gradient(45deg,rgba(120,90,40,0.05)_0,rgba(120,90,40,0.05)_1px,transparent_1px,transparent_10px)] dark:opacity-20'
        />
        <div className='absolute inset-0 flex items-center justify-center p-4'>
          {selected?.status === 'success' ? (
            <PelicanArtwork
              resultId={selected.id}
              alt={t('Animated SVG artwork for {{model}} in {{channel}}', {
                model: props.model.name,
                channel: props.channelName,
              })}
            />
          ) : (
            <ArtworkPlaceholder result={selected ?? null} locale={locale} />
          )}
        </div>
        <div className='absolute top-3 left-3'>
          {selected ? (
            <StatusPill status={selected.status} />
          ) : (
            <span className='bg-slate-500/10 text-slate-600 ring-1 ring-slate-500/25 ring-inset backdrop-blur-sm rounded-full px-2.5 py-0.5 text-[11px] font-semibold dark:text-slate-300'>
              {t('Pending')}
            </span>
          )}
        </div>
        <span className='absolute top-3 right-3 font-mono text-[10px] tracking-wider text-slate-400/80 tabular-nums'>
          {String(props.index + 1).padStart(2, '0')}
        </span>
      </div>
      <div className='flex flex-1 flex-col gap-2 p-4'>
        <h3
          className='truncate font-mono text-sm font-semibold'
          title={props.model.name}
        >
          {props.model.name}
        </h3>
        <div className='text-muted-foreground flex items-center gap-1.5 text-xs'>
          <Clock3 aria-hidden className='size-3.5' />
          <span>{formatDateTime(selected?.created_at ?? 0, locale)}</span>
          <span aria-hidden>·</span>
          <span>{formatDuration(selected?.duration_ms ?? 0)}</span>
        </div>
        <HistoryStrip
          model={props.model}
          selectedId={selected?.id}
          onSelect={setSelectedId}
        />
      </div>
    </article>
  )
}

function ChannelSection(props: { channel: PelicanChannel; index: number }) {
  const { t } = useTranslation()
  const now = Math.floor(Date.now() / 1000)
  const tested = countTestedModels(props.channel)
  return (
    <section className='mb-10 last:mb-0'>
      <div className='mb-4 flex items-end gap-4 border-b border-dashed border-slate-300/70 pb-3 dark:border-white/10'>
        <span
          aria-hidden
          className='font-serif text-4xl leading-none text-amber-800/25 tabular-nums dark:text-amber-400/25'
        >
          {String(props.index + 1).padStart(2, '0')}
        </span>
        <div className='min-w-0 flex-1'>
          <h2 className='truncate text-lg font-semibold tracking-tight'>
            {props.channel.name}
          </h2>
          <p className='text-muted-foreground mt-0.5 text-xs'>
            {t('{{tested}} of {{total}} models tested', {
              tested,
              total: props.channel.models.length,
            })}
            {' · '}
            {nextRunLabel(props.channel, now, t)}
          </p>
        </div>
      </div>
      <div className='grid gap-5 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4'>
        {props.channel.models.map((model, index) => (
          <ModelPlate
            key={model.name}
            model={model}
            index={index}
            channelName={props.channel.name}
          />
        ))}
      </div>
    </section>
  )
}

export function PelicanPage() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language) ?? 'en'
  const query = usePelicanChannels()

  const updatedAt = query.dataUpdatedAt
    ? formatDateTime(Math.floor(query.dataUpdatedAt / 1000), locale)
    : '—'

  let content
  if (query.isPending) {
    content = <LoadingState message={t('Loading artwork...')} />
  } else if (query.isError) {
    content = (
      <ErrorState
        title={t('Could not load the artwork wall')}
        onRetry={() => void query.refetch()}
      />
    )
  } else if (query.data.length === 0) {
    content = (
      <EmptyState
        icon={Bird}
        title={t('No channel is showing artwork yet')}
        description={t(
          'An administrator can turn on Pelican Test for a channel in Pelican Test Settings.'
        )}
      />
    )
  } else {
    content = query.data.map((channel, index) => (
      <ChannelSection key={channel.id} channel={channel} index={index} />
    ))
  }

  return (
    <div className='mx-auto w-full max-w-[1500px] py-6 sm:py-8'>
      <header className='mb-8 flex flex-col gap-4 border-b border-amber-900/10 pb-6 sm:flex-row sm:items-end sm:justify-between dark:border-white/10'>
        <div>
          <p className='text-[11px] font-semibold tracking-[0.3em] text-amber-700/80 uppercase dark:text-amber-400/80'>
            {t('Model atelier')}
          </p>
          <h1 className='font-serif mt-2 text-3xl font-semibold tracking-tight sm:text-4xl'>
            {t('Pelican Test')}
          </h1>
          <p className='text-muted-foreground mt-2 max-w-2xl text-sm leading-relaxed'>
            {t('Every channel answers the same drawing prompt: a pelican riding a bicycle, as a self-contained animated SVG. Artwork is shown as generated, without a score.')}
          </p>
        </div>
        <div className='flex items-center gap-3 self-start sm:self-auto'>
          <span className='text-muted-foreground hidden text-xs sm:inline'>
            {t('Updated {{time}}', { time: updatedAt })}
          </span>
          <Button
            variant='outline'
            size='sm'
            onClick={() => void query.refetch()}
            disabled={query.isFetching}
          >
            <RefreshCw
              aria-hidden
              className={cn('size-4', query.isFetching && 'animate-spin')}
            />
            {t('Refresh')}
          </Button>
        </div>
      </header>

      {content}

      <footer className='text-muted-foreground mt-10 border-t border-slate-200/70 pt-4 text-xs dark:border-white/10'>
        {t('Artwork is generated by each model. A channel with no readable SVG is reported without retrying elsewhere.')}
      </footer>
    </div>
  )
}
