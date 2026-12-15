import { useQuery } from '@tanstack/react-query'
import {
  Bird,
  CircleDashed,
  Maximize2,
  RefreshCw,
  TriangleAlert,
  Type,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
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
  latestResult,
  pelicanListResponseSchema,
  type PelicanChannel,
  type PelicanGroup,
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

function usePelicanGroups() {
  return useQuery({
    queryKey: ['pelican-groups'],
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
  group: PelicanGroup,
  now: number,
  t: ReturnType<typeof useTranslation>['t']
): string {
  if (group.next_at <= 0) return t('Disabled')
  if (group.next_at <= now) return t('Due now')
  const minutes = Math.max(1, Math.ceil((group.next_at - now) / 60))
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
        {failed
          ? t('The model returned no usable SVG')
          : t('This model does not answer text prompts')}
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
  removed: boolean
  selectedId: number | undefined
  onSelect: (id: number) => void
}) {
  const { t } = useTranslation()
  if (props.model.results.length <= 1) return null
  return (
    <div className={cn('mt-1', props.removed && 'opacity-60 grayscale')}>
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

// The gray mask marks a channel that a pelican run found disabled. Its artwork
// stays readable so reviewers can compare it with the remaining channels.
function RemovedOverlay() {
  const { t } = useTranslation()
  return (
    <div className='pointer-events-none absolute inset-0 z-10 flex items-center justify-center bg-slate-500/25 dark:bg-slate-950/50'>
      <span className='rounded-md border-2 border-rose-500 bg-white/85 px-4 py-1.5 text-sm font-bold tracking-[0.2em] text-rose-600 shadow-sm dark:bg-slate-900/85 dark:text-rose-400'>
        {t('Excluded')}
      </span>
    </div>
  )
}

function ModelPlate(props: {
  model: PelicanModel
  index: number
  channel: PelicanChannel
  running: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language) ?? 'en'
  const [selectedId, setSelectedId] = useState<number | undefined>(
    props.model.results[0]?.id
  )
  const [previewOpen, setPreviewOpen] = useState(false)

  useEffect(() => {
    if (!props.model.results.some((result) => result.id === selectedId)) {
      setSelectedId(props.model.results[0]?.id)
    }
  }, [props.model.results, selectedId])

  const selected =
    props.model.results.find((result) => result.id === selectedId) ??
    latestResult(props.model)
  // The card keeps one line for the model and one line for every test fact.
  const testedAt = formatDateTime(selected?.created_at ?? 0, locale)
  const duration = formatDuration(selected?.duration_ms ?? 0)
  const meta = `${props.channel.name} · #${props.channel.id} · ${testedAt} · ${duration}`
  const artworkAlt = t('Animated SVG artwork for {{model}} in {{channel}}', {
    model: props.model.name,
    channel: props.channel.name,
  })

  return (
    <article
      className={cn(
        'group flex flex-col overflow-hidden rounded-xl border shadow-sm transition duration-300 hover:-translate-y-0.5 hover:shadow-md',
        props.channel.removed
          ? 'border-slate-300/70 bg-slate-100/70 dark:border-white/10 dark:bg-slate-900/60'
          : 'border-slate-200/80 bg-white/85 dark:border-white/10 dark:bg-slate-900/80'
      )}
    >
      <div className='relative aspect-[3/2] overflow-hidden border-b border-slate-200/70 bg-[linear-gradient(135deg,rgba(251,248,240,0.9),rgba(240,235,224,0.6))] dark:border-white/10 dark:bg-slate-950'>
        <div
          aria-hidden
          className='pointer-events-none absolute inset-0 opacity-60 [background-image:repeating-linear-gradient(45deg,rgba(120,90,40,0.05)_0,rgba(120,90,40,0.05)_1px,transparent_1px,transparent_10px)] dark:opacity-20'
        />
        <div
          className={cn(
            'absolute inset-0 flex items-center justify-center p-3',
            props.channel.removed && 'grayscale'
          )}
        >
          {selected?.status === 'success' ? (
            <button
              type='button'
              onClick={() => setPreviewOpen(true)}
              aria-label={t('Enlarge {{model}} artwork from {{channel}}', {
                model: props.model.name,
                channel: props.channel.name,
              })}
              className='size-full cursor-zoom-in p-0 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-amber-600 dark:focus-visible:outline-amber-400'
            >
              <PelicanArtwork resultId={selected.id} alt={artworkAlt} />
            </button>
          ) : (
            <ArtworkPlaceholder result={selected ?? null} locale={locale} />
          )}
        </div>
        {selected?.status === 'success' && (
          <span
            aria-hidden
            className='pointer-events-none absolute right-2.5 bottom-2.5 rounded-md bg-slate-900/45 p-1 text-white opacity-0 backdrop-blur-sm transition group-hover:opacity-100'
          >
            <Maximize2 className='size-3.5' />
          </span>
        )}
        <div className='absolute top-3 left-3'>
          {selected ? (
            <StatusPill status={selected.status} />
          ) : (
            <span
              className={cn(
                'rounded-full px-2.5 py-0.5 text-[11px] font-semibold ring-1 ring-inset backdrop-blur-sm',
                props.running
                  ? 'bg-amber-500/15 text-amber-800 ring-amber-600/30 dark:text-amber-300'
                  : 'bg-slate-500/10 text-slate-600 ring-slate-500/25 dark:text-slate-300'
              )}
            >
              {props.running ? t('Testing') : t('Pending')}
            </span>
          )}
        </div>
        <span className='absolute top-3 right-3 font-mono text-[10px] tracking-wider text-slate-400/80 tabular-nums'>
          {String(props.index + 1).padStart(2, '0')}
        </span>
        {props.channel.removed && <RemovedOverlay />}
      </div>
      <div className='flex flex-1 flex-col gap-1.5 px-2.5 py-2'>
        <div className='flex min-w-0 items-center gap-1.5'>
          <h3
            className={cn(
              'min-w-0 flex-1 truncate font-mono text-[13px] font-semibold',
              props.channel.removed && 'text-muted-foreground'
            )}
            title={props.model.name}
          >
            {props.model.name}
          </h3>
          {props.channel.removed && (
            <span className='shrink-0 rounded border border-rose-500/60 px-1 py-0.5 text-[10px] font-semibold text-rose-600 dark:text-rose-400'>
              {t('Excluded')}
            </span>
          )}
        </div>
        <div
          className='text-muted-foreground flex min-w-0 items-center gap-1 text-[11px] whitespace-nowrap'
          title={meta}
        >
          <span className='min-w-0 truncate' title={props.channel.name}>
            {props.channel.name}
          </span>
          <span aria-hidden className='shrink-0'>
            ·
          </span>
          <span className='shrink-0 font-mono'>#{props.channel.id}</span>
          <span aria-hidden className='shrink-0'>
            ·
          </span>
          <span className='shrink-0'>{testedAt}</span>
          <span aria-hidden className='shrink-0'>
            ·
          </span>
          <span className='shrink-0 tabular-nums'>{duration}</span>
        </div>
        <HistoryStrip
          model={props.model}
          removed={props.channel.removed}
          selectedId={selected?.id}
          onSelect={setSelectedId}
        />
      </div>
      {selected?.status === 'success' && (
        <Dialog
          open={previewOpen}
          onOpenChange={setPreviewOpen}
          title={<span className='font-mono'>{props.model.name}</span>}
          description={meta}
          contentClassName='sm:max-w-4xl'
          contentHeight='min(72vh, 720px)'
          bodyClassName='h-full'
        >
          <div className='flex h-full items-center justify-center rounded-lg border border-slate-200/70 bg-white/80 p-2 dark:border-white/10 dark:bg-slate-950/60'>
            <PelicanArtwork resultId={selected.id} alt={artworkAlt} />
          </div>
        </Dialog>
      )}
    </article>
  )
}

function GroupSection(props: { group: PelicanGroup; index: number }) {
  const { t } = useTranslation()
  const now = Math.floor(Date.now() / 1000)
  const excludedCount = props.group.channels.filter(
    (channel) => channel.removed
  ).length
  const plates = props.group.channels.flatMap((channel) =>
    channel.models.map((model) => ({ channel, model }))
  )
  let emptyText = ''
  if (props.group.channels.length === 0) {
    emptyText = t('No channel in this group is selected for the test yet.')
  } else if (plates.length === 0) {
    emptyText = t('No models of this channel are selected for the test yet.')
  }
  return (
    <section className='mb-6 last:mb-0'>
      <div className='mb-3 flex items-baseline gap-2.5 border-b border-dashed border-slate-300/70 pb-2 dark:border-white/10'>
        <span
          aria-hidden
          className='font-serif text-2xl leading-none text-amber-800/25 tabular-nums dark:text-amber-400/25'
        >
          {String(props.index + 1).padStart(2, '0')}
        </span>
        <div className='min-w-0 flex-1'>
          <h2 className='truncate text-base font-semibold tracking-tight'>
            {props.group.group}
          </h2>
          <p className='text-muted-foreground text-[11px]'>
            {t('{{count}} channels', { count: props.group.channels.length })}
            {' · '}
            {nextRunLabel(props.group, now, t)}
            {excludedCount > 0 && (
              <>
                {' · '}
                {t('{{count}} excluded', { count: excludedCount })}
              </>
            )}
          </p>
        </div>
        {props.group.running && (
          <span className='inline-flex shrink-0 items-center gap-1 self-center rounded-full bg-amber-500/10 px-2 py-0.5 text-[11px] font-semibold text-amber-800 ring-1 ring-amber-600/25 ring-inset dark:text-amber-300'>
            <span
              aria-hidden
              className='size-1.5 animate-pulse rounded-full bg-amber-600'
            />
            {t('Testing')}
          </span>
        )}
      </div>
      {emptyText ? (
        <p className='text-muted-foreground rounded-lg border border-dashed border-slate-300/70 px-4 py-5 text-center text-xs dark:border-white/10'>
          {emptyText}
        </p>
      ) : (
        <div className='grid gap-3.5 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4'>
          {plates.map((plate, index) => (
            <ModelPlate
              key={`${plate.channel.id}-${plate.model.name}`}
              model={plate.model}
              index={index}
              channel={plate.channel}
              running={props.group.running}
            />
          ))}
        </div>
      )}
    </section>
  )
}

export function PelicanPage() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language) ?? 'en'
  const query = usePelicanGroups()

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
        title={t('No group is showing artwork yet')}
        description={t(
          'An administrator can turn on Pelican Test for a group in Pelican Test Settings.'
        )}
      />
    )
  } else {
    content = query.data.map((group, index) => (
      <GroupSection key={group.group} group={group} index={index} />
    ))
  }

  return (
    <div className='mx-auto w-full max-w-[1500px] py-4 sm:py-5'>
      <header className='mb-4 flex flex-col gap-2 border-b border-amber-900/10 pb-3 sm:flex-row sm:items-center sm:justify-between dark:border-white/10'>
        <div className='min-w-0'>
          <h1 className='font-serif text-2xl font-semibold tracking-tight'>
            {t('Pelican Test')}
          </h1>
          <p className='text-muted-foreground mt-1 max-w-2xl text-xs leading-relaxed'>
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

      <footer className='text-muted-foreground mt-6 border-t border-slate-200/70 pt-3 text-xs dark:border-white/10'>
        {t('Artwork is generated by each model. A channel with no readable SVG is reported without retrying elsewhere.')}
      </footer>
    </div>
  )
}
