import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Play, RefreshCw, Save } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { CopyButton } from '@/components/copy-button'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Combobox } from '@/components/ui/combobox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Popover,
  PopoverContent,
  PopoverTitle,
  PopoverTrigger,
} from '@/components/ui/popover'
import { Switch } from '@/components/ui/switch'
import { toIntlLocale } from '@/i18n/languages'
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

const configSchema = z.object({
  enabled: z.boolean(),
  monitored_groups: z.array(z.string()).default([]),
  monitored_models: z.record(z.string(), z.string()).default({}),
  poll_interval_minutes: z.number(),
  available_groups: z.array(z.string()).default([]),
  available_models: z
    .record(z.string(), z.array(z.string()).catch([]))
    .default({}),
  default_poll_interval_minutes: z.number().default(5),
  min_poll_interval_minutes: z.number().default(1),
  max_poll_interval_minutes: z.number().default(1440),
})

const probeLogSchema = z.object({
  id: z.number(),
  created_at: z.number(),
  group: z.string(),
  token_name: z.string().nullish().catch(''),
  api_key: z.string().nullish().catch(''),
  model: z.string().nullish().catch(''),
  success: z.boolean().catch(false),
  status_code: z.number().catch(0),
  latency_ms: z.number().catch(0),
  prompt_tokens: z.number().catch(0),
  completion_tokens: z.number().catch(0),
  total_tokens: z.number().catch(0),
  error_message: z.string().nullish().catch(''),
  attempt_count: z.number().catch(0),
  fallback: z.boolean().catch(false),
  failed_attempts: z.string().nullish().catch(''),
  trigger: z.string().nullish().catch(''),
})

const configLogSchema = z.object({
  id: z.number(),
  created_at: z.number(),
  operator_name: z.string().nullish().catch(''),
  old_value: z.string().nullish().catch(''),
  new_value: z.string().nullish().catch(''),
})

const snapshotSchema = z.object({
  enabled: z.boolean().optional(),
  monitored_groups: z.array(z.string()).optional(),
  monitored_models: z.record(z.string(), z.string()).optional(),
  poll_interval_minutes: z.number().optional(),
})

type StatusConfig = z.infer<typeof configSchema>
type ProbeLog = z.infer<typeof probeLogSchema>
type ConfigLog = z.infer<typeof configLogSchema>
type ConfigSnapshot = z.infer<typeof snapshotSchema>

async function fetchConfig(signal?: AbortSignal): Promise<StatusConfig> {
  const result = await api.get('/api/channel-status/config', { signal })
  return configSchema.parse(requireServerSuccess(result.data).data)
}

async function fetchProbeLogs(signal?: AbortSignal): Promise<ProbeLog[]> {
  const result = await api.get('/api/channel-status/probe/logs?limit=100', {
    signal,
  })
  return z
    .array(probeLogSchema)
    .parse(requireServerSuccess(result.data).data ?? [])
}

async function fetchConfigLogs(signal?: AbortSignal): Promise<ConfigLog[]> {
  const result = await api.get('/api/channel-status/config/logs?limit=100', {
    signal,
  })
  return z
    .array(configLogSchema)
    .parse(requireServerSuccess(result.data).data ?? [])
}

function parseSnapshot(raw: string | null | undefined): ConfigSnapshot | null {
  if (!raw) return null
  try {
    const parsed = snapshotSchema.safeParse(JSON.parse(raw))
    return parsed.success ? parsed.data : null
  } catch {
    return null
  }
}

function formatDateTime(timestamp: number, locale?: string): string {
  if (!timestamp) return '—'
  return new Date(timestamp * 1000).toLocaleString(locale)
}

export function ProbeErrorCell(props: {
  errorMessage?: string | null
  failedAttempts?: string | null
}) {
  const { t } = useTranslation()
  const errorMessage = props.errorMessage ?? ''
  const failedAttempts = props.failedAttempts ?? ''
  if (!errorMessage && !failedAttempts) {
    return <span className='text-muted-foreground'>—</span>
  }
  const copyText = [errorMessage, failedAttempts].filter(Boolean).join('\n')
  return (
    <Popover>
      <PopoverTrigger
        render={<Button type='button' variant='ghost' />}
        className='block h-auto w-full cursor-pointer space-y-1 p-0 text-left font-normal whitespace-normal'
        title={t('Click to view full log')}
      >
        {errorMessage ? (
          <span className='line-clamp-2 break-all whitespace-pre-wrap text-rose-600'>
            {errorMessage}
          </span>
        ) : null}
        {failedAttempts ? (
          <span className='text-muted-foreground line-clamp-2 break-all whitespace-pre-wrap'>
            {failedAttempts}
          </span>
        ) : null}
      </PopoverTrigger>
      <PopoverContent
        role='dialog'
        align='start'
        collisionPadding={16}
        className='max-h-80 w-[min(42rem,calc(100vw-2rem))] max-w-[calc(100vw-2rem)] overflow-auto'
      >
        <div className='flex items-center justify-between gap-2'>
          <PopoverTitle>{t('Probe error details')}</PopoverTitle>
          <CopyButton
            value={copyText}
            size='sm'
            variant='outline'
            tooltip={t('Copy to clipboard')}
          />
        </div>
        {errorMessage ? (
          <p className='m-0 break-all whitespace-pre-wrap text-rose-600 select-text'>
            {errorMessage}
          </p>
        ) : null}
        {failedAttempts ? (
          <pre className='text-muted-foreground m-0 break-all whitespace-pre-wrap select-text'>
            {failedAttempts}
          </pre>
        ) : null}
      </PopoverContent>
    </Popover>
  )
}

function SnapshotView({ raw }: { raw: string | null | undefined }) {
  const { t } = useTranslation()
  const snapshot = parseSnapshot(raw)
  if (!snapshot) {
    return <span>{raw || '—'}</span>
  }
  const groups = snapshot.monitored_groups?.length
    ? snapshot.monitored_groups.join(', ')
    : '—'
  const models = snapshot.monitored_groups?.length
    ? snapshot.monitored_groups
        .map(
          (group) =>
            `${group}: ${snapshot.monitored_models?.[group] || '—'}`
        )
        .join('; ')
    : '—'
  return (
    <div className='space-y-0.5 text-xs'>
      <div>
        {t('Monitoring enabled')}: {snapshot.enabled ? t('Yes') : t('No')}
      </div>
      <div className='break-all'>
        {t('Monitored groups')}: {groups}
      </div>
      <div className='break-all'>
        {t('Probe models')}: {models}
      </div>
      <div>
        {t('Poll interval (minutes)')}:{' '}
        {snapshot.poll_interval_minutes != null
          ? snapshot.poll_interval_minutes
          : '—'}
      </div>
    </div>
  )
}

export function ChannelStatusConfigPage() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()

  const configQuery = useQuery({
    queryKey: ['channel-status-config'],
    queryFn: ({ signal }) => fetchConfig(signal),
    retry: false,
    meta: { errorToast: false },
  })
  const probeLogsQuery = useQuery({
    queryKey: ['channel-status-probe-logs'],
    queryFn: ({ signal }) => fetchProbeLogs(signal),
    retry: false,
    refetchInterval: 5000,
    meta: { errorToast: false },
  })
  const configLogsQuery = useQuery({
    queryKey: ['channel-status-config-logs'],
    queryFn: ({ signal }) => fetchConfigLogs(signal),
    retry: false,
    meta: { errorToast: false },
  })

  const [enabledDraft, setEnabled] = useState<boolean>()
  const [groupsDraft, setSelectedGroups] = useState<string[]>()
  const [modelsDraft, setSelectedModels] = useState<Record<string, string>>()
  const [intervalDraft, setIntervalInput] = useState<string>()
  const enabled = enabledDraft ?? configQuery.data?.enabled ?? true
  const selectedGroups = groupsDraft ?? configQuery.data?.monitored_groups ?? []
  const selectedModels =
    modelsDraft ?? configQuery.data?.monitored_models ?? {}
  const intervalInput =
    intervalDraft ?? String(configQuery.data?.poll_interval_minutes ?? 5)

  const minInterval = configQuery.data?.min_poll_interval_minutes ?? 1
  const maxInterval = configQuery.data?.max_poll_interval_minutes ?? 1440
  const parsedInterval = Number(intervalInput)
  const intervalValid =
    Number.isInteger(parsedInterval) &&
    parsedInterval >= minInterval &&
    parsedInterval <= maxInterval

  const available = configQuery.data?.available_groups ?? []
  const allGroups = [...new Set([...available, ...selectedGroups])].sort()

  const availableModels = configQuery.data?.available_models ?? {}
  const missingModel = selectedGroups.some(
    (group) => !(selectedModels[group] ?? '').trim()
  )

  function modelOptionsForGroup(group: string) {
    const models = availableModels[group] ?? []
    const selected = selectedModels[group]
    const list =
      selected && !models.includes(selected) ? [selected, ...models] : models
    return list.map((modelName) => ({ value: modelName, label: modelName }))
  }

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (!intervalValid) {
        throw new Error(
          t('Poll interval must be between {{min}} and {{max}} minutes', {
            min: minInterval,
            max: maxInterval,
          })
        )
      }
      if (missingModel) {
        throw new Error(
          t('Select a probe model for every monitored group')
        )
      }
      const monitoredModels: Record<string, string> = {}
      for (const group of selectedGroups) {
        monitoredModels[group] = selectedModels[group]
      }
      const result = await api.put('/api/channel-status/config', {
        enabled,
        monitored_groups: selectedGroups,
        monitored_models: monitoredModels,
        poll_interval_minutes: parsedInterval,
      })
      return configSchema.parse(requireServerSuccess(result.data).data)
    },
    onSuccess: (config) => {
      queryClient.setQueryData(['channel-status-config'], config)
      setEnabled(undefined)
      setSelectedGroups(undefined)
      setSelectedModels(undefined)
      setIntervalInput(undefined)
      toast.success(t('Configuration saved'))
      void queryClient.invalidateQueries({
        queryKey: ['channel-status-config-logs'],
      })
    },
    onError: (error: unknown) => {
      toast.error(error instanceof Error ? error.message : String(error))
    },
  })

  const probeMutation = useMutation({
    mutationFn: async () => {
      const result = await api.post('/api/channel-status/probe/run')
      requireServerSuccess(result.data)
    },
    onSuccess: () => {
      toast.success(t('Probe task started'))
      setTimeout(() => {
        void queryClient.invalidateQueries({
          queryKey: ['channel-status-probe-logs'],
        })
      }, 3000)
    },
    onError: (error: unknown) => {
      toast.error(error instanceof Error ? error.message : String(error))
    },
  })

  function toggleGroup(group: string, checked: boolean) {
    setSelectedGroups((current = selectedGroups) => {
      if (checked) {
        return current.includes(group) ? current : [...current, group]
      }
      return current.filter((item) => item !== group)
    })
    if (!checked) {
      setSelectedModels((current = selectedModels) => {
        const next = { ...current }
        delete next[group]
        return next
      })
    }
  }

  if (configQuery.isPending) {
    return <LoadingState message={t('Loading settings...')} />
  }
  if (configQuery.isError) {
    return (
      <ErrorState
        title={t('Could not load channel status settings')}
        onRetry={() => void configQuery.refetch()}
      />
    )
  }

  const savedGroups = configQuery.data.monitored_groups
  const probeLogs = probeLogsQuery.data ?? []
  const configLogs = configLogsQuery.data ?? []

  return (
    <div className='w-full space-y-6 py-4'>
      <header className='border-b border-slate-200/70 pb-6 dark:border-white/10'>
        <h1 className='text-2xl font-semibold tracking-tight'>
          {t('Channel status settings')}
        </h1>
        <p className='text-muted-foreground mt-1 max-w-3xl text-sm leading-relaxed'>
          {t(
            'Configure which groups are probed and the probe model for each group, the polling interval, and review probe and configuration logs.'
          )}
        </p>
      </header>

      <Card>
        <CardContent className='space-y-5'>
          <div className='flex items-center justify-between gap-4'>
            <div>
              <Label className='text-sm font-medium'>
                {t('Enable monitoring')}
              </Label>
              <p className='text-muted-foreground mt-0.5 text-xs'>
                {t('Scheduled probes run only when this is enabled.')}
              </p>
            </div>
            <Switch checked={enabled} onCheckedChange={setEnabled} />
          </div>

          <div className='space-y-2'>
            <Label className='text-sm font-medium'>
              {t('Monitored groups')}
            </Label>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Only the selected groups are probed and shown on the channel status page.'
              )}
            </p>
            {allGroups.length ? (
              <div className='grid items-start gap-2 sm:grid-cols-2 lg:grid-cols-3'>
                {allGroups.map((group) => {
                  const isSelected = selectedGroups.includes(group)
                  return (
                    <div
                      key={group}
                      className='rounded-lg border border-slate-200/70 px-3 py-2 dark:border-white/10'
                    >
                      <Label className='flex items-center gap-2 font-normal'>
                        <Checkbox
                          checked={isSelected}
                          onCheckedChange={(checked) =>
                            toggleGroup(group, checked === true)
                          }
                        />
                        <span className='truncate'>{group}</span>
                      </Label>
                      {isSelected && (
                        <div className='mt-2'>
                          <Combobox
                            options={modelOptionsForGroup(group)}
                            value={selectedModels[group] ?? ''}
                            onValueChange={(value) =>
                              setSelectedModels((current = selectedModels) => ({
                                ...current,
                                [group]: value ?? '',
                              }))
                            }
                            placeholder={t('Select probe model')}
                            searchPlaceholder={t('Search models')}
                            emptyText={t(
                              'No chat models available for this group'
                            )}
                            className='w-full'
                            aria-label={`${group} ${t('Probe model')}`}
                          />
                        </div>
                      )}
                    </div>
                  )
                })}
              </div>
            ) : (
              <p className='text-muted-foreground text-sm'>
                {t('No groups available')}
              </p>
            )}
            {missingModel && (
              <p className='text-xs text-rose-600'>
                {t('Select a probe model for every monitored group')}
              </p>
            )}
          </div>

          <div className='space-y-2'>
            <Label
              htmlFor='channel-status-poll-interval'
              className='text-sm font-medium'
            >
              {t('Poll interval (minutes)')}
            </Label>
            <Input
              id='channel-status-poll-interval'
              type='number'
              min={minInterval}
              max={maxInterval}
              value={intervalInput}
              onChange={(event) => setIntervalInput(event.target.value)}
              className={cn('max-w-40', !intervalValid && 'border-rose-500')}
            />
            <p className='text-muted-foreground text-xs'>
              {t('Allowed range: {{min}}–{{max}} minutes', {
                min: minInterval,
                max: maxInterval,
              })}
            </p>
          </div>

          <div className='flex flex-wrap gap-2'>
            <Button
              type='button'
              onClick={() => saveMutation.mutate()}
              disabled={
                saveMutation.isPending || !intervalValid || missingModel
              }
            >
              <Save aria-hidden className='size-4' />
              {t('Save configuration')}
            </Button>
            <Button
              type='button'
              variant='outline'
              onClick={() => probeMutation.mutate()}
              disabled={probeMutation.isPending || savedGroups.length === 0}
            >
              <Play aria-hidden className='size-4' />
              {t('Run probe now')}
            </Button>
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader className='flex flex-row items-center justify-between gap-4'>
          <div>
            <CardTitle>{t('Probe logs')}</CardTitle>
            <CardDescription>
              {t('Recent group probe results, newest first.')}
            </CardDescription>
          </div>
          <Button
            type='button'
            size='icon-sm'
            variant='ghost'
            aria-label={t('Refresh now')}
            title={t('Refresh now')}
            onClick={() => void probeLogsQuery.refetch()}
          >
            <RefreshCw aria-hidden className='size-4' />
          </Button>
        </CardHeader>
        <CardContent>
          {probeLogs.length ? (
            <div className='overflow-x-auto'>
              <table className='w-full text-left text-sm'>
                <thead className='text-muted-foreground border-b text-xs'>
                  <tr>
                    <th className='py-2 pr-3 font-medium'>{t('Time')}</th>
                    <th className='py-2 pr-3 font-medium'>{t('Group')}</th>
                    <th className='py-2 pr-3 font-medium'>{t('API Key')}</th>
                    <th className='py-2 pr-3 font-medium'>{t('Model')}</th>
                    <th className='py-2 pr-3 font-medium'>{t('Status')}</th>
                    <th className='py-2 pr-3 font-medium'>
                      {t('Latency (ms)')}
                    </th>
                    <th className='py-2 pr-3 font-medium'>{t('Tokens')}</th>
                    <th className='py-2 pr-3 font-medium'>{t('Trigger')}</th>
                    <th className='py-2 font-medium'>{t('Error')}</th>
                  </tr>
                </thead>
                <tbody>
                  {probeLogs.map((log) => (
                    <tr key={log.id} className='border-b last:border-b-0'>
                      <td className='py-2 pr-3 text-xs whitespace-nowrap'>
                        {formatDateTime(log.created_at, locale)}
                      </td>
                      <td className='py-2 pr-3'>{log.group}</td>
                      <td
                        className='py-2 pr-3 font-mono text-xs'
                        title={log.token_name || undefined}
                      >
                        {log.api_key || '—'}
                      </td>
                      <td className='py-2 pr-3 font-mono text-xs'>
                        {log.model || '—'}
                      </td>
                      <td className='py-2 pr-3'>
                        <div className='flex flex-wrap items-center gap-1'>
                          <span
                            className={cn(
                              'rounded-full px-2 py-0.5 text-xs font-medium',
                              log.success
                                ? 'bg-emerald-50 text-emerald-700'
                                : 'bg-rose-50 text-rose-700'
                            )}
                            title={
                              log.status_code
                                ? `HTTP ${log.status_code}`
                                : undefined
                            }
                          >
                            {log.success ? t('Success') : t('Failed')}
                          </span>
                          {log.fallback && (
                            <span
                              className='rounded-full bg-amber-50 px-2 py-0.5 text-xs font-medium text-amber-700'
                              title={t('Tried {{count}} models', {
                                count: log.attempt_count,
                              })}
                            >
                              {t('Fallback')}
                            </span>
                          )}
                        </div>
                      </td>
                      <td className='py-2 pr-3 tabular-nums'>
                        {log.latency_ms}
                      </td>
                      <td
                        className='py-2 pr-3 tabular-nums'
                        title={`${t('Prompt tokens')}: ${log.prompt_tokens}, ${t('Completion tokens')}: ${log.completion_tokens}`}
                      >
                        {log.total_tokens}
                      </td>
                      <td className='py-2 pr-3 text-xs'>
                        {log.trigger === 'manual'
                          ? t('Manual')
                          : t('Scheduled')}
                      </td>
                      <td className='max-w-72 py-2 align-top text-xs'>
                        <ProbeErrorCell
                          errorMessage={log.error_message}
                          failedAttempts={log.failed_attempts}
                        />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <p className='text-muted-foreground py-6 text-center text-sm'>
              {probeLogsQuery.isPending ? t('Loading...') : t('No probe logs')}
            </p>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader className='flex flex-row items-center justify-between gap-4'>
          <div>
            <CardTitle>{t('Configuration logs')}</CardTitle>
            <CardDescription>
              {t('Every configuration change, newest first.')}
            </CardDescription>
          </div>
          <Button
            type='button'
            size='icon-sm'
            variant='ghost'
            aria-label={t('Refresh now')}
            title={t('Refresh now')}
            onClick={() => void configLogsQuery.refetch()}
          >
            <RefreshCw aria-hidden className='size-4' />
          </Button>
        </CardHeader>
        <CardContent>
          {configLogs.length ? (
            <div className='overflow-x-auto'>
              <table className='w-full text-left text-sm'>
                <thead className='text-muted-foreground border-b text-xs'>
                  <tr>
                    <th className='py-2 pr-3 font-medium'>{t('Time')}</th>
                    <th className='py-2 pr-3 font-medium'>{t('Operator')}</th>
                    <th className='py-2 pr-3 font-medium'>{t('Before')}</th>
                    <th className='py-2 font-medium'>{t('After')}</th>
                  </tr>
                </thead>
                <tbody>
                  {configLogs.map((log) => (
                    <tr key={log.id} className='border-b last:border-b-0'>
                      <td className='py-2 pr-3 align-top text-xs whitespace-nowrap'>
                        {formatDateTime(log.created_at, locale)}
                      </td>
                      <td className='py-2 pr-3 align-top'>
                        {log.operator_name || '—'}
                      </td>
                      <td className='py-2 pr-3 align-top'>
                        <SnapshotView raw={log.old_value} />
                      </td>
                      <td className='py-2 align-top'>
                        <SnapshotView raw={log.new_value} />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <p className='text-muted-foreground py-6 text-center text-sm'>
              {configLogsQuery.isPending
                ? t('Loading...')
                : t('No configuration logs')}
            </p>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
