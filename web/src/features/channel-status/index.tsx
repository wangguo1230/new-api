import { useQuery } from '@tanstack/react-query'
import { Activity, Globe, RefreshCw } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { ChannelTypeLogo } from '@/features/channels/components/channel-type-badge'
import { CHANNEL_TYPES } from '@/features/channels/constants'
import { toIntlLocale } from '@/i18n/languages'
import { api } from '@/lib/api'
import { formatNumber } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

const DAY_OPTIONS = [7, 15, 30] as const
const REFRESH_OPTIONS = [30, 60, 120] as const
// Probes that succeed but take longer than this are treated as degraded (yellow).
const SLOW_LATENCY_MS = 2000

const sample = z.object({
  succeeded: z.boolean(),
  latency_ms: z.number().nonnegative().nullish().catch(null),
})

const channel = z.object({
  id: z.union([z.number(), z.string()]),
  name: z.string(),
  type: z.number().nullish().catch(null),
  model: z.string().nullish(),
  groups: z.array(z.string()).nullish().catch(null),
  status: z
    .enum(['healthy', 'unhealthy', 'disabled', 'unknown'])
    .catch('unknown'),
  latency_ms: z.number().nonnegative().nullish().catch(null),
  availability: z.number().min(0).max(100).nullable().optional(),
  history: z.array(sample).nullish(),
})
const response = z.object({
  success: z.literal(true),
  days: z.number().optional(),
  monitored_groups: z.array(z.string()).nullish().catch(null),
  available_groups: z.array(z.string()).nullish().catch(null),
  data: z.array(channel),
})

const STATUS_TONES = {
  healthy: 'bg-emerald-50 text-emerald-700 ring-emerald-600/20',
  unhealthy: 'bg-rose-50 text-rose-700 ring-rose-600/20',
  disabled: 'bg-neutral-100 text-neutral-600 ring-neutral-400/30',
  unknown: 'bg-amber-50 text-amber-700 ring-amber-600/20',
} as const

const SAMPLE_TONES = {
  healthy: 'bg-emerald-500',
  slow: 'bg-amber-400',
  unhealthy: 'bg-rose-500',
} as const

const PROVIDER_TONES: Record<number, string> = {
  1: 'bg-emerald-50 text-emerald-700',
  3: 'bg-sky-50 text-sky-700',
  14: 'bg-amber-50 text-amber-700',
  17: 'bg-orange-50 text-orange-700',
  20: 'bg-violet-50 text-violet-700',
  24: 'bg-blue-50 text-blue-700',
  25: 'bg-teal-50 text-teal-700',
  43: 'bg-indigo-50 text-indigo-700',
  45: 'bg-rose-50 text-rose-700',
  48: 'bg-neutral-100 text-neutral-700',
}

function providerLabel(type: number | null | undefined, fallback: string) {
  if (type == null) {
    return fallback
  }
  return CHANNEL_TYPES[type as keyof typeof CHANNEL_TYPES] ?? fallback
}

function Stat(props: { icon: typeof Activity; label: string; value: string; unit?: string }) {
  return (
    <div className='bg-muted/60 border-border/60 rounded-lg border px-3 py-2'>
      <p className='text-muted-foreground flex items-center gap-1 text-[10px] font-semibold'>
        <props.icon aria-hidden className='size-3' />{props.label}
      </p>
      <p className='mt-1 flex items-baseline gap-0.5 text-sm font-bold tabular-nums'>
        {props.value}
        {props.unit && (
          <span className='text-muted-foreground text-xs font-normal'>
            {props.unit}
          </span>
        )}
      </p>
    </div>
  )
}

export function ChannelStatusCard(props: {
  channel: z.infer<typeof channel>
  days: number
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { channel: item, days } = props
  const labels = {
    healthy: t('Healthy'),
    slow: t('Slow'),
    unhealthy: t('Unhealthy'),
    unknown: t('Unknown'),
    disabled: t('Disabled'),
  }
  const providerTone = PROVIDER_TONES[item.type ?? -1] ?? 'bg-muted text-foreground'
  const provider = providerLabel(item.type, t('Unknown'))
  const recent = item.history?.slice(-60) ?? []
  return (
    <article className='bg-card flex min-w-0 flex-col gap-3 rounded-xl border p-4 shadow-sm'>
      <header className='flex items-start gap-3'>
        <span
          className={cn(
            'flex size-8 shrink-0 items-center justify-center rounded-lg ring-1 ring-inset ring-black/5',
            providerTone
          )}
          aria-hidden
        >
          <ChannelTypeLogo type={item.type ?? -1} size={19} />
        </span>
        <div className='min-w-0 flex-1'>
          <div className='flex items-center justify-between gap-2'>
            <h2 className='truncate text-base font-semibold'>{item.name}</h2>
            <span
              className={cn(
                'shrink-0 rounded-full px-2.5 py-0.5 text-xs font-medium ring-1',
                STATUS_TONES[item.status]
              )}
            >
              {labels[item.status]}
            </span>
          </div>
          <div className='mt-1.5 flex min-w-0 items-center gap-2'>
            <span
              className={cn(
                'shrink-0 rounded-md px-2 py-0.5 text-xs font-medium',
                providerTone
              )}
            >
              {t(provider)}
            </span>
            <span className='text-muted-foreground truncate font-mono text-xs'>
              {item.model || '—'}
            </span>
          </div>
        </div>
      </header>
      <div className='grid grid-cols-2 gap-2'>
        <Stat
          icon={Activity}
          label={t('Conversation latency')}
          value={
            item.latency_ms == null
              ? '—'
              : formatNumber(item.latency_ms, locale)
          }
          unit={item.latency_ms == null ? undefined : 'ms'}
        />
        <Stat icon={Globe} label={t('Endpoint PING')} value={t('Not collected')} />
      </div>
      <div className='border-border/60 flex items-baseline justify-between gap-2 border-y py-2'>
        <span className='text-muted-foreground text-[11px]'>
          {t('Availability')} · {t('{{days}} days', { days })}
        </span>
        <strong className={cn('text-2xl leading-none font-semibold tabular-nums', item.availability != null && 'text-green-600 dark:text-green-400')}>
          {item.availability == null ? '—' : formatNumber(item.availability, locale)}
          {item.availability != null && <span className='text-sm'>%</span>}
        </strong>
      </div>
      <figure>
        <figcaption className='text-muted-foreground mb-2 flex items-center justify-between text-xs'>
          <span>{t('Last 60 checks · oldest first')}</span>
        </figcaption>
        {recent.length ? (
          <>
            <div className='grid h-4 grid-cols-[repeat(60,minmax(0,1fr))] items-end gap-px'>
              {recent.map((item, index) => {
                let state: keyof typeof SAMPLE_TONES = 'healthy'
                if (!item.succeeded) {
                  state = 'unhealthy'
                } else if ((item.latency_ms ?? 0) > SLOW_LATENCY_MS) {
                  state = 'slow'
                }
                const detail =
                  item.latency_ms == null
                    ? labels[state]
                    : `${labels[state]} · ${formatNumber(item.latency_ms, locale)} ms`
                return (
                  <span
                    // These fixed chart positions have no sample IDs in the API.
                    // oxlint-disable-next-line react/no-array-index-key
                    key={index}
                    title={detail}
                    className={cn('h-full rounded-[2px]', SAMPLE_TONES[state])}
                  />
                )
              })}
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

export function ChannelStatusPage() {
  const { t } = useTranslation()
  const [days, setDays] = useState<number>(7)
  const [refreshSec, setRefreshSec] = useState<number>(30)
  const [remaining, setRemaining] = useState<number>(30)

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

  useEffect(() => {
    setRemaining(refreshSec)
  }, [refreshSec, days, query.dataUpdatedAt])

  useEffect(() => {
    const timer = window.setInterval(() => {
      setRemaining((current) => (current <= 1 ? refreshSec : current - 1))
    }, 1000)
    return () => window.clearInterval(timer)
  }, [refreshSec])

  function refreshNow() {
    setRemaining(refreshSec)
    void query.refetch()
  }

  const channels = query.data?.data ?? []
  const monitoredGroups = query.data?.monitored_groups ?? []
  const monitoredSet = new Set(monitoredGroups)
  const ungrouped = t('Ungrouped')
  const sections = new Map<string, typeof channels>()
  for (const item of channels) {
    let groups = item.groups?.length ? item.groups : [ungrouped]
    if (monitoredSet.size > 0) {
      groups = groups.filter((group) => monitoredSet.has(group))
    }
    for (const group of groups) {
      const list = sections.get(group)
      if (list) {
        list.push(item)
      } else {
        sections.set(group, [item])
      }
    }
  }

  return (
      <section className='min-h-full px-3 py-5 sm:px-5'>
        <header className='mb-4'>
          <h1 className='sr-only'>{t('Channel status')}</h1>
          {monitoredGroups.length > 0 && (
            <div className='mb-2 flex flex-wrap items-center gap-1.5 text-xs'>
              <span className='text-muted-foreground'>
                {t('Monitored groups')}:
              </span>
              {monitoredGroups.map((group) => (
                <span
                  key={group}
                  className='bg-muted text-foreground rounded-full px-2 py-0.5 font-medium'
                >
                  {group}
                </span>
              ))}
            </div>
          )}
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
            <Button size='icon-sm' variant='ghost' aria-label={t('Refresh now')} title={t('Refresh now')} onClick={refreshNow}>
              <RefreshCw aria-hidden className='size-3.5' />
            </Button>
            <span className='bg-card text-muted-foreground rounded-lg border px-2.5 py-1 text-xs tabular-nums'>
              {t('Next refresh in {{seconds}}s', { seconds: remaining })}
            </span>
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
          (channels.length ? (
            <div className='space-y-6'>
              {[...sections.entries()].map(([group, items]) => (
                <section key={group} className='space-y-3'>
                  <h2 className='flex items-center gap-2 text-sm font-semibold'>
                    {group}
                    <span className='bg-muted text-muted-foreground rounded-full px-2 py-0.5 text-xs font-medium tabular-nums'>
                      {items.length}
                    </span>
                  </h2>
                  <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4'>
                    {items.map((item) => (
                      <ChannelStatusCard
                        key={item.id}
                        channel={item}
                        days={days}
                      />
                    ))}
                  </div>
                </section>
              ))}
            </div>
          ) : (
            <EmptyState title={t('No channels found')} />
          ))}
      </section>
  )
}
