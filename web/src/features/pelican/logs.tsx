import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { toIntlLocale } from '@/i18n/languages'
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import { formatDateTimeWithSeconds, formatDuration } from './format'
import {
  pelicanTestLogsResponseSchema,
  type PelicanTestLog,
} from './schema'

type StatusFilter = 'all' | 'success' | 'failed' | 'unsupported'

const STATUS_FILTERS: { value: StatusFilter; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'success', label: 'Success' },
  { value: 'failed', label: 'Failed' },
  { value: 'unsupported', label: 'Unsupported' },
]

const STATUS_LABELS: Record<PelicanTestLog['status'], string> = {
  success: 'Success',
  failed: 'Failed',
  unsupported: 'Unsupported',
}

function statusVariant(
  status: PelicanTestLog['status']
): 'secondary' | 'destructive' | 'outline' {
  if (status === 'failed') return 'destructive'
  if (status === 'unsupported') return 'outline'
  return 'secondary'
}

function fetchLogs(signal?: AbortSignal) {
  return api
    .get('/api/channel/pelican/logs', {
      params: { limit: 200 },
      signal,
    })
    .then((result) => {
      return pelicanTestLogsResponseSchema.parse(
        requireServerSuccess(result.data)
      ).data
    })
}

export function PelicanLogsPanel() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language) ?? 'en'
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all')
  const [keyword, setKeyword] = useState('')
  const query = useQuery({
    queryKey: ['pelican-logs'],
    queryFn: ({ signal }) => fetchLogs(signal),
    refetchInterval: 30_000,
    retry: false,
    meta: { errorToast: false },
  })

  if (query.isPending) {
    return <LoadingState message={t('Loading test logs...')} />
  }
  if (query.isError) {
    return (
      <ErrorState
        title={t('Could not load the Pelican test logs')}
        onRetry={() => void query.refetch()}
      />
    )
  }

  const normalizedKeyword = keyword.trim().toLowerCase()
  const logs = query.data.filter((log) => {
    if (statusFilter !== 'all' && log.status !== statusFilter) return false
    if (!normalizedKeyword) return true
    return [log.group, log.channel_name, log.model].some((value) =>
      value.toLowerCase().includes(normalizedKeyword)
    )
  })

  return (
    <div className='space-y-5'>
      <p className='text-muted-foreground text-xs'>
        {t(
          'Every Pelican test attempt is logged with its group, channel, model, time and duration. Failed runs include the detailed error.'
        )}
      </p>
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
        <Input
          value={keyword}
          onChange={(event) => setKeyword(event.target.value)}
          placeholder={t('Search group, channel or model')}
          aria-label={t('Search group, channel or model')}
          className='h-8 w-full sm:w-64'
        />
        <span className='text-muted-foreground ml-auto text-xs tabular-nums'>
          {t('{{count}} test runs', { count: logs.length })}
        </span>
      </div>

      {logs.length === 0 && (
        <p className='text-muted-foreground rounded-xl border border-dashed border-slate-300/70 px-4 py-8 text-center text-sm dark:border-white/10'>
          {t('No test logs match the current filter.')}
        </p>
      )}

      {logs.length > 0 && (
        <Card className='overflow-hidden py-0'>
          <CardContent className='p-0'>
            <ul className='divide-y divide-slate-200/70 dark:divide-white/10'>
              {logs.map((log) => (
                <li key={log.id} className='space-y-2 px-4 py-3'>
                  <div className='flex flex-wrap items-center gap-2'>
                    <Badge variant={statusVariant(log.status)}>
                      {t(STATUS_LABELS[log.status])}
                    </Badge>
                    <span className='truncate text-sm font-medium'>
                      {log.channel_name}
                    </span>
                    <span className='text-muted-foreground font-mono text-[10px]'>
                      #{log.channel_id}
                    </span>
                    <span className='text-muted-foreground truncate text-xs'>
                      {log.group}
                    </span>
                    <span className='text-muted-foreground ml-auto text-xs tabular-nums'>
                      {formatDateTimeWithSeconds(log.created_at, locale)} ·{' '}
                      {formatDuration(log.duration_ms)}
                    </span>
                  </div>
                  <p className='font-mono text-xs font-medium'>{log.model}</p>
                  {log.detail && (
                    <pre className='bg-muted/60 text-muted-foreground max-h-40 overflow-auto rounded-lg px-3 py-2 font-mono text-xs break-all whitespace-pre-wrap'>
                      {log.detail}
                    </pre>
                  )}
                </li>
              ))}
            </ul>
          </CardContent>
        </Card>
      )}
    </div>
  )
}
