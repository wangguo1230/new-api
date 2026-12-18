import { useQuery } from '@tanstack/react-query'
import { Activity, Clock, HeartPulse, RefreshCw } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'
import { api } from '@/lib/api'
import { formatNumber } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

const DAY_OPTIONS = [7, 15, 30] as const
const REFRESH_OPTIONS = [30, 60, 120] as const
// Probes that succeed but take longer than this are treated as degraded (yellow).
const SLOW_LATENCY_MS = 3000

const sample = z.object({
  succeeded: z.boolean(),
  latency_ms: z.number().nonnegative().nullish().catch(null),
  created_at: z.number().nullish().catch(null),
})

const groupStatus = z.object({
  group: z.string(),
  status: z
    .enum(['healthy', 'degraded', 'unhealthy', 'unknown'])
    .catch('unknown'),
  latency_ms: z.number().nonnegative().nullish().catch(null),
  availability: z.number().min(0).max(100).nullable().optional(),
  last_probed_at: z.number().nullish().catch(null),
  history: z.array(sample).nullish().catch(null),
})

const response = z.object({
  success: z.literal(true),
  days: z.number().optional(),
  monitored_groups: z.array(z.string()).nullish().catch(null),
  data: z.array(groupStatus),
})

type GroupSample = z.infer<typeof sample>
type GroupStatus = z.infer<typeof groupStatus>

const STATUS_TONES = {
  healthy: 'bg-emerald-50 text-emerald-700 ring-emerald-600/20',
  degraded: 'bg-amber-50 text-amber-700 ring-amber-600/20',
  unhealthy: 'bg-rose-50 text-rose-700 ring-rose-600/20',
  unknown: 'bg-muted text-muted-foreground ring-border',
} as const

const STATUS_ICON_TONES = {
  healthy: 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400',
  degraded: 'bg-amber-500/10 text-amber-600 dark:text-amber-400',
  unhealthy: 'bg-rose-500/10 text-rose-600 dark:text-rose-400',
  unknown: 'bg-muted text-muted-foreground',
} as const

const SAMPLE_TONES = {
  healthy: 'fill-emerald-500',
  degraded: 'fill-amber-400',
  unhealthy: 'fill-rose-500',
} as const

function Stat(props: {
  icon: typeof Activity
  label: string
  value: string
  unit?: string
}) {
  return (
    <div className='bg-muted/60 border-border/60 min-w-0 rounded-lg border px-3 py-2'>
      <p className='text-muted-foreground flex items-center gap-1 text-[10px] font-semibold'>
        <props.icon aria-hidden className='size-3' />
        {props.label}
      </p>
      <p className='mt-1 truncate text-sm font-bold tabular-nums'>
        {props.value}
        {props.unit && (
          <span className='text-muted-foreground ml-0.5 text-xs font-normal'>
            {props.unit}
          </span>
        )}
      </p>
    </div>
  )
}

export function ChannelStatusCard(props: {
  status: GroupStatus
  days: number
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { status: item, days } = props
  const labels = {
    healthy: t('Healthy'),
    degraded: t('Slow'),
    unhealthy: t('Unhealthy'),
    unknown: t('Unknown'),
  }
  const recent = item.history?.slice(-60) ?? []
  const placeholderCount = recent.length > 0 ? 60 - recent.length : 0
  const chartSamples: Array<GroupSample | null> = [
    ...Array<null>(placeholderCount).fill(null),
    ...recent,
  ]
  const lastProbed = item.last_probed_at
    ? new Date(item.last_probed_at * 1000).toLocaleString(locale)
    : '—'
  return (
    <article className='bg-card flex min-w-0 flex-col gap-3 rounded-xl border p-4 shadow-sm'>
      <header className='flex items-start gap-3'>
        <span
          className={cn(
            'flex size-8 shrink-0 items-center justify-center rounded-lg',
            STATUS_ICON_TONES[item.status]
          )}
          aria-hidden
        >
          <HeartPulse className='size-4.5' />
        </span>
        <div className='min-w-0 flex-1'>
          <div className='flex items-center justify-between gap-2'>
            <h2 className='truncate text-base font-semibold'>{item.group}</h2>
            <span
              className={cn(
                'shrink-0 rounded-full px-2.5 py-0.5 text-xs font-medium ring-1',
                STATUS_TONES[item.status]
              )}
            >
              {labels[item.status]}
            </span>
          </div>
        </div>
      </header>
      <div className='grid grid-cols-2 gap-2'>
        <Stat
          icon={Activity}
          label={t('Latency')}
          value={
            item.latency_ms == null
              ? '—'
              : formatNumber(item.latency_ms, locale)
          }
          unit={item.latency_ms == null ? undefined : 'ms'}
        />
        <Stat icon={Clock} label={t('Last probed')} value={lastProbed} />
      </div>
      <div className='border-border/60 flex items-baseline justify-between gap-2 border-y py-2'>
        <span className='text-muted-foreground text-[11px]'>
          {t('Availability')} · {t('{{days}} days', { days })}
        </span>
        <strong
          className={cn(
            'text-2xl leading-none font-semibold tabular-nums',
            item.availability != null && 'text-green-600 dark:text-green-400'
          )}
        >
          {item.availability == null
            ? '—'
            : formatNumber(item.availability, locale)}
          {item.availability != null && <span className='text-sm'>%</span>}
        </strong>
      </div>
      <figure>
        <figcaption className='text-muted-foreground mb-2 flex items-center justify-between text-xs'>
          <span>{t('Last 60 probes · oldest first')}</span>
        </figcaption>
        {chartSamples.length ? (
          <>
            <div className='h-4 w-full'>
              <svg
                viewBox='0 0 120 16'
                preserveAspectRatio='none'
                aria-hidden='true'
                className='block h-full w-full'
              >
                {chartSamples.map((entry, index) => {
                  let state: keyof typeof SAMPLE_TONES = 'healthy'
                  let detail = t('Before monitoring started')
                  if (entry) {
                    if (!entry.succeeded) {
                      state = 'unhealthy'
                    } else if ((entry.latency_ms ?? 0) > SLOW_LATENCY_MS) {
                      state = 'degraded'
                    }
                    detail =
                      entry.latency_ms == null
                        ? labels[state]
                        : `${labels[state]} · ${formatNumber(entry.latency_ms, locale)} ms`
                  }
                  return (
                    <rect
                      // These fixed chart positions have no sample IDs in the API.
                      // oxlint-disable-next-line react/no-array-index-key
                      key={index}
                      x={index * 2 + 0.25}
                      y={0}
                      width={1.5}
                      height={16}
                      rx={0.5}
                      className={SAMPLE_TONES[state]}
                    >
                      <title>{detail}</title>
                    </rect>
                  )
                })}
              </svg>
            </div>
            <div className='text-muted-foreground mt-1 flex justify-between text-[10px] tracking-widest uppercase'>
              <span>{t('Past')}</span>
              <span>{t('Now')}</span>
            </div>
          </>
        ) : (
          <span className='text-muted-foreground text-sm'>{t('No Data')}</span>
        )}
      </figure>
    </article>
  )
}

function RefreshCountdown({ seconds }: { seconds: number }) {
  const { t } = useTranslation()
  const [remaining, setRemaining] = useState(seconds)

  useEffect(() => {
    const timer = window.setInterval(() => {
      setRemaining((current) => (current <= 1 ? seconds : current - 1))
    }, 1000)
    return () => window.clearInterval(timer)
  }, [seconds])

  return (
    <span className='bg-card text-muted-foreground rounded-lg border px-2.5 py-1 text-xs tabular-nums'>
      {t('Next refresh in {{seconds}}s', { seconds: remaining })}
    </span>
  )
}

export function ChannelStatusPage() {
  const { t } = useTranslation()
  const [days, setDays] = useState<number>(7)
  const [refreshSec, setRefreshSec] = useState<number>(30)

  const query = useQuery({
    queryKey: ['public-channel-status', days],
    refetchInterval: refreshSec * 1000,
    retry: false,
    meta: { errorToast: false },
    queryFn: async ({ signal }) => {
      const result = await api.get(`/api/status/channels?days=${days}`, {
        signal,
      })
      return response.parse(requireServerSuccess(result.data))
    },
  })

  const groups = query.data?.data ?? []

  return (
    <section className='min-h-full py-4'>
      <header className='mb-4'>
        <h1 className='sr-only'>{t('Channel status')}</h1>
        <div className='flex flex-wrap items-center justify-end gap-1.5'>
          <div className='bg-muted inline-flex rounded-full p-1'>
            {DAY_OPTIONS.map((option) => (
              <Button
                variant='ghost'
                size='xs'
                key={option}
                type='button'
                aria-pressed={days === option}
                onClick={() => setDays(option)}
                className={cn(
                  'rounded-full px-2.5 text-xs',
                  days === option
                    ? 'bg-background text-foreground font-medium shadow-sm'
                    : 'text-muted-foreground hover:text-foreground'
                )}
              >
                {t('{{days}} days', { days: option })}
              </Button>
            ))}
          </div>
          <div className='bg-muted inline-flex items-center rounded-full p-1'>
            <span className='text-muted-foreground px-2 text-xs'>
              {t('Auto refresh')}
            </span>
            {REFRESH_OPTIONS.map((option) => (
              <Button
                variant='ghost'
                size='xs'
                key={option}
                type='button'
                aria-pressed={refreshSec === option}
                onClick={() => setRefreshSec(option)}
                className={cn(
                  'rounded-full px-2 text-xs tabular-nums',
                  refreshSec === option
                    ? 'bg-background text-foreground font-medium shadow-sm'
                    : 'text-muted-foreground hover:text-foreground'
                )}
              >
                {option}s
              </Button>
            ))}
          </div>
          <Button
            size='icon-sm'
            variant='ghost'
            aria-label={t('Refresh now')}
            title={t('Refresh now')}
            onClick={() => void query.refetch()}
          >
            <RefreshCw aria-hidden className='size-3.5' />
          </Button>
          <RefreshCountdown
            key={`${days}-${refreshSec}-${query.dataUpdatedAt}`}
            seconds={refreshSec}
          />
        </div>
      </header>
      {query.isPending && <LoadingState />}
      {query.isError && (
        <ErrorState
          title={t('Could not load channel status')}
          onRetry={() => void query.refetch()}
        />
      )}
      {query.isSuccess &&
        (groups.length ? (
          <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4'>
            {groups.map((item) => (
              <ChannelStatusCard key={item.group} status={item} days={days} />
            ))}
          </div>
        ) : (
          <EmptyState title={t('No monitored groups configured')} />
        ))}
    </section>
  )
}
