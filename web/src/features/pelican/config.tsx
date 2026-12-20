import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { BellRing, Bird, FileText, Play, Save } from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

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
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import { PelicanLogsPanel } from './logs'
import { PelicanResultsPanel } from './results'
import {
  PELICAN_DEFAULT_INTERVAL,
  PELICAN_INTERVAL_PRESETS,
  PELICAN_MAX_INTERVAL,
  PELICAN_MIN_INTERVAL,
  PELICAN_NOTIFY_TYPES,
  PELICAN_PROMPT_MAX_LENGTH,
  pelicanConfigResponseSchema,
  type PelicanConfig,
  type PelicanConfigChannel,
  type PelicanConfigGroup,
  type PelicanNotifyType,
} from './schema'

const NOTIFY_TYPE_LABELS: Record<PelicanNotifyType, string> = {
  email: 'Email',
  webhook: 'Webhook',
  bark: 'Bark',
  gotify: 'Gotify',
  telegram: 'Telegram',
}

// Mirrors common.ChannelStatusEnabled. Disabled channels are skipped by the
// test and marked as excluded on the artwork page.
const CHANNEL_STATUS_ENABLED = 1

async function fetchPelicanConfig(signal?: AbortSignal): Promise<PelicanConfig> {
  const result = await api.get('/api/channel/pelican', { signal })
  const data = pelicanConfigResponseSchema.parse(
    requireServerSuccess(result.data)
  ).data
  return data
}

function errorMessage(error: unknown): string {
  if (error instanceof Error) return error.message
  return String(error)
}

function ChannelLine({ channel }: { channel: PelicanConfigChannel }) {
  const { t } = useTranslation()
  const enabled = channel.status === CHANNEL_STATUS_ENABLED
  const selected = channel.pelican_models.length
  let summary = t('No models selected for the test')
  if (!enabled) {
    summary = t('Disabled')
  } else if (selected > 0) {
    summary = t('{{selected}} of {{total}} models selected', {
      selected,
      total: channel.models.length,
    })
  }
  return (
    <div className='flex items-center justify-between gap-3 rounded-lg border border-slate-200/70 px-3 py-2 dark:border-white/10'>
      <div className='min-w-0'>
        <p className='truncate text-sm font-medium'>
          {channel.name}{' '}
          <span className='text-muted-foreground font-mono text-[10px]'>
            #{channel.id}
          </span>
        </p>
        <p className='text-muted-foreground text-xs'>{summary}</p>
      </div>
      {!enabled && (
        <span className='shrink-0 rounded-md border border-rose-500/70 px-2 py-0.5 text-[11px] font-semibold text-rose-600 dark:text-rose-400'>
          {t('Excluded')}
        </span>
      )}
    </div>
  )
}

function GroupCard({
  group,
  showDisabledChannels,
  onChanged,
}: {
  group: PelicanConfigGroup
  showDisabledChannels: boolean
  onChanged: () => void
}) {
  const { t } = useTranslation()
  const [enabled, setEnabled] = useState(group.enabled)
  const [intervalMinutes, setIntervalMinutes] = useState(group.interval_minutes)
  const visibleChannels = showDisabledChannels
    ? group.channels
    : group.channels.filter(
        (channel) => channel.status === CHANNEL_STATUS_ENABLED
      )

  useEffect(() => {
    setEnabled(group.enabled)
    setIntervalMinutes(group.interval_minutes)
  }, [group.enabled, group.interval_minutes])

  const intervalValid =
    Number.isFinite(intervalMinutes) &&
    intervalMinutes >= PELICAN_MIN_INTERVAL &&
    intervalMinutes <= PELICAN_MAX_INTERVAL
  const dirty =
    enabled !== group.enabled || intervalMinutes !== group.interval_minutes
  const testableChannels = group.channels.filter(
    (channel) =>
      channel.status === CHANNEL_STATUS_ENABLED &&
      channel.pelican_models.length > 0
  )
  let channelList: ReactNode
  if (group.channels.length === 0) {
    channelList = (
      <p className='text-muted-foreground rounded-lg border border-dashed border-slate-300/70 px-3 py-4 text-center text-xs dark:border-white/10'>
        {t('No channel belongs to this group yet.')}
      </p>
    )
  } else if (visibleChannels.length === 0) {
    channelList = (
      <p className='text-muted-foreground rounded-lg border border-dashed border-slate-300/70 px-3 py-4 text-center text-xs dark:border-white/10'>
        {t('No enabled channels to show in this group.')}
      </p>
    )
  } else {
    channelList = visibleChannels.map((channel) => (
      <ChannelLine key={channel.id} channel={channel} />
    ))
  }

  const saveMutation = useMutation({
    mutationFn: async () => {
      const result = await api.put('/api/channel/pelican/group', {
        group: group.group,
        enabled,
        interval_minutes: intervalMinutes,
      })
      requireServerSuccess(result.data)
    },
    onSuccess: () => {
      toast.success(t('Settings saved'))
      onChanged()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const runMutation = useMutation({
    mutationFn: async () => {
      const result = await api.post('/api/channel/pelican/group/run', {
        group: group.group,
      })
      requireServerSuccess(result.data)
    },
    onSuccess: () => toast.success(t('Test started')),
    onError: (error) => toast.error(errorMessage(error)),
  })

  return (
    <Card className='overflow-hidden'>
      <CardHeader className='flex flex-row flex-wrap items-start justify-between gap-3 space-y-0'>
        <div className='min-w-0'>
          <CardTitle className='flex items-center gap-2 text-base'>
            <span className='truncate'>{group.group}</span>
            <span className='text-muted-foreground text-xs font-normal'>
              {visibleChannels.length === group.channels.length
                ? t('{{count}} channels', { count: group.channels.length })
                : t('{{visible}} of {{total}} channels', {
                    visible: visibleChannels.length,
                    total: group.channels.length,
                  })}
            </span>
          </CardTitle>
          <CardDescription>
            {t(
              'Each channel in this group tests the models selected in its channel form.'
            )}
          </CardDescription>
        </div>
        <div className='flex items-center gap-2'>
          <span className='text-muted-foreground text-xs'>
            {enabled ? t('On') : t('Off')}
          </span>
          <Switch
            checked={enabled}
            onCheckedChange={(checked) => setEnabled(checked)}
            aria-label={t('Turn the test on for {{group}}', {
              group: group.group,
            })}
          />
        </div>
      </CardHeader>
      <CardContent className='space-y-4'>
        <div>
          <p className='mb-2 text-xs font-medium'>{t('Test interval')}</p>
          <div className='flex flex-wrap items-center gap-2'>
            {PELICAN_INTERVAL_PRESETS.map((minutes) => (
              <Button
                key={minutes}
                type='button'
                size='sm'
                variant={
                  intervalMinutes === minutes ? 'default' : 'outline'
                }
                onClick={() => setIntervalMinutes(minutes)}
              >
                {t('{{minutes}} min', { minutes })}
              </Button>
            ))}
            <div className='flex items-center gap-1.5'>
              <Input
                type='number'
                inputMode='numeric'
                min={PELICAN_MIN_INTERVAL}
                max={PELICAN_MAX_INTERVAL}
                value={String(intervalMinutes)}
                aria-label={t('Custom interval in minutes')}
                className={cn(
                  'h-8 w-24 tabular-nums',
                  !intervalValid && 'border-destructive'
                )}
                onChange={(event) =>
                  setIntervalMinutes(Number(event.target.value))
                }
              />
              <span className='text-muted-foreground text-xs'>
                {t('Custom')}
              </span>
            </div>
          </div>
        </div>
        <div className='flex flex-wrap items-center gap-2'>
          <Button
            size='sm'
            onClick={() => saveMutation.mutate()}
            disabled={!intervalValid || !dirty || saveMutation.isPending}
          >
            <Save aria-hidden className='size-4' />
            {t('Save')}
          </Button>
          <Button
            size='sm'
            variant='outline'
            onClick={() => runMutation.mutate()}
            disabled={
              !group.enabled ||
              testableChannels.length === 0 ||
              runMutation.isPending
            }
          >
            <Play aria-hidden className='size-4' />
            {t('Run now')}
          </Button>
          {!group.enabled && (
            <span className='text-muted-foreground text-xs'>
              {t('Turn the group on before running a test.')}
            </span>
          )}
        </div>
        <div className='space-y-2'>
          <p className='text-xs font-medium'>{t('Channels')}</p>
          {channelList}
          <p className='text-muted-foreground text-xs'>
            {t(
              "Open a channel's edit form to choose the models it tests for Pelican."
            )}
          </p>
        </div>
      </CardContent>
    </Card>
  )
}

function PromptCard({
  config,
  onChanged,
}: {
  config: PelicanConfig
  onChanged: () => void
}) {
  const { t } = useTranslation()
  const [prompt, setPrompt] = useState(config.prompt)

  useEffect(() => {
    setPrompt(config.prompt)
  }, [config.prompt])

  const trimmed = prompt.trim()
  const length = [...trimmed].length
  const tooLong = length > PELICAN_PROMPT_MAX_LENGTH
  const dirty = trimmed !== config.prompt.trim()

  const saveMutation = useMutation({
    mutationFn: async () => {
      const result = await api.put('/api/channel/pelican/prompt', {
        prompt: trimmed,
      })
      requireServerSuccess(result.data)
    },
    onSuccess: () => {
      toast.success(t('Prompt saved'))
      onChanged()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle className='flex items-center gap-2 text-base'>
          <FileText aria-hidden className='size-4' />
          {t('Test prompt')}
        </CardTitle>
        <CardDescription>
          {t('The prompt sent to every model during the Pelican test.')}
        </CardDescription>
      </CardHeader>
      <CardContent className='space-y-3'>
        <Textarea
          value={prompt}
          onChange={(event) => setPrompt(event.target.value)}
          aria-label={t('Test prompt')}
          className='font-mono text-sm'
        />
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <span
            className={cn(
              'text-xs tabular-nums',
              tooLong ? 'text-destructive' : 'text-muted-foreground'
            )}
          >
            {length} / {PELICAN_PROMPT_MAX_LENGTH}
          </span>
          <Button
            size='sm'
            onClick={() => saveMutation.mutate()}
            disabled={
              length === 0 || tooLong || !dirty || saveMutation.isPending
            }
          >
            <Save aria-hidden className='size-4' />
            {t('Save prompt')}
          </Button>
        </div>
      </CardContent>
    </Card>
  )
}

function NotifyCard({
  config,
  onChanged,
}: {
  config: PelicanConfig
  onChanged: () => void
}) {
  const { t } = useTranslation()
  const [adminIds, setAdminIds] = useState<number[]>(config.notify.admin_ids)
  const [notifyTypes, setNotifyTypes] = useState<string[]>(
    config.notify.notify_types
  )

  useEffect(() => {
    setAdminIds(config.notify.admin_ids)
    setNotifyTypes(config.notify.notify_types)
  }, [config.notify.admin_ids, config.notify.notify_types])

  const toggleAdmin = (id: number, checked: boolean) => {
    setAdminIds((current) =>
      checked ? [...current, id] : current.filter((item) => item !== id)
    )
  }

  const toggleNotifyType = (notifyType: string) => {
    setNotifyTypes((current) =>
      current.includes(notifyType)
        ? current.filter((item) => item !== notifyType)
        : [...current, notifyType]
    )
  }

  const saveMutation = useMutation({
    mutationFn: async () => {
      const result = await api.put('/api/channel/pelican/notify', {
        admin_ids: adminIds,
        notify_types: notifyTypes,
      })
      requireServerSuccess(result.data)
    },
    onSuccess: () => {
      toast.success(t('Notification settings saved'))
      onChanged()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle className='flex items-center gap-2 text-base'>
          <BellRing aria-hidden className='size-4' />
          {t('Completion notifications')}
        </CardTitle>
        <CardDescription>
          {t(
            'After each round, the chosen administrators receive a notice with the time and group, asking them to review.'
          )}
        </CardDescription>
      </CardHeader>
      <CardContent className='space-y-5'>
        <div>
          <p className='mb-2 text-xs font-medium'>
            {t('Notification administrators')}
          </p>
          {config.admins.length === 0 ? (
            <p className='text-muted-foreground text-xs'>
              {t('No administrator account is available.')}
            </p>
          ) : (
            <div className='grid gap-2 sm:grid-cols-2'>
              {config.admins.map((admin) => (
                <Label
                  key={admin.id}
                  className='flex items-center gap-2 rounded-lg border border-slate-200/70 px-3 py-2 font-normal dark:border-white/10'
                >
                  <Checkbox
                    checked={adminIds.includes(admin.id)}
                    onCheckedChange={(checked) =>
                      toggleAdmin(admin.id, checked === true)
                    }
                  />
                  <span className='truncate'>
                    {admin.display_name || admin.username}
                    <span className='text-muted-foreground ml-1.5 text-xs'>
                      @{admin.username}
                    </span>
                  </span>
                </Label>
              ))}
            </div>
          )}
        </div>
        <div>
          <p className='mb-2 text-xs font-medium'>{t('Notify through')}</p>
          <div className='flex flex-wrap gap-2'>
            {PELICAN_NOTIFY_TYPES.map((notifyType) => (
              <Button
                key={notifyType}
                type='button'
                size='sm'
                variant={
                  notifyTypes.includes(notifyType) ? 'default' : 'outline'
                }
                onClick={() => toggleNotifyType(notifyType)}
              >
                {t(NOTIFY_TYPE_LABELS[notifyType])}
              </Button>
            ))}
          </div>
        </div>
        <Button
          size='sm'
          onClick={() => saveMutation.mutate()}
          disabled={saveMutation.isPending}
        >
          <Save aria-hidden className='size-4' />
          {t('Save notifications')}
        </Button>
      </CardContent>
    </Card>
  )
}

export function PelicanConfigPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const query = useQuery({
    queryKey: ['pelican-config'],
    queryFn: ({ signal }) => fetchPelicanConfig(signal),
    retry: false,
    meta: { errorToast: false },
  })
  const [onlyEnabledGroups, setOnlyEnabledGroups] = useState(false)
  const [showDisabledChannels, setShowDisabledChannels] = useState(true)

  const onChanged = () => {
    void queryClient.invalidateQueries({ queryKey: ['pelican-config'] })
    void queryClient.invalidateQueries({ queryKey: ['pelican-groups'] })
  }

  if (query.isPending) {
    return <LoadingState message={t('Loading settings...')} />
  }
  if (query.isError) {
    return (
      <ErrorState
        title={t('Could not load the Pelican test settings')}
        onRetry={() => void query.refetch()}
      />
    )
  }

  const enabledGroups = query.data.groups.filter((group) => group.enabled)
  const filteredGroups = onlyEnabledGroups
    ? query.data.groups.filter((group) => group.enabled)
    : query.data.groups
  const adminCount = query.data.admins.length
  let groupsContent: ReactNode
  if (query.data.groups.length === 0) {
    groupsContent = (
      <p className='text-muted-foreground rounded-xl border border-dashed border-slate-300/70 px-4 py-8 text-center text-sm dark:border-white/10'>
        {t('No user group exists yet. Create a group before running tests.')}
      </p>
    )
  } else {
    groupsContent = (
      <>
        {filteredGroups.length === 0 && (
          <p className='text-muted-foreground rounded-xl border border-dashed border-slate-300/70 px-4 py-8 text-center text-sm dark:border-white/10'>
            {t('No groups match the current filters.')}
          </p>
        )}
        {query.data.groups.map((group) => (
          <div
            key={group.group}
            hidden={onlyEnabledGroups && !group.enabled}
          >
            <GroupCard
              group={group}
              showDisabledChannels={showDisabledChannels}
              onChanged={onChanged}
            />
          </div>
        ))}
      </>
    )
  }

  return (
    <div className='w-full py-6 sm:py-8'>
      <header className='mb-8 flex items-start gap-3 border-b border-amber-900/10 pb-6 dark:border-white/10'>
        <span className='flex size-11 shrink-0 items-center justify-center rounded-xl bg-amber-600/10 text-amber-700 dark:text-amber-400'>
          <Bird aria-hidden className='size-6' />
        </span>
        <div>
          <h1 className='text-2xl font-semibold tracking-tight'>
            {t('Pelican Test Settings')}
          </h1>
          <p className='text-muted-foreground mt-1 max-w-2xl text-sm leading-relaxed'>
            {t(
              'Choose which groups run the Pelican artwork test, how often they run, and who is told when a round finishes.'
            )}
          </p>
          <p className='text-muted-foreground mt-1 text-xs'>
            {enabledGroups.length > 0
              ? t('{{count}} groups are running the test', {
                  count: enabledGroups.length,
                })
              : t('The test is off for every group.')}
            {' · '}
            {t('{{count}} notification administrators available', {
              count: adminCount,
            })}
          </p>
        </div>
      </header>

      <Tabs defaultValue='settings' className='space-y-5'>
        <TabsList>
          <TabsTrigger value='settings'>{t('Test settings')}</TabsTrigger>
          <TabsTrigger value='results'>{t('Results overview')}</TabsTrigger>
          <TabsTrigger value='logs'>{t('Audit log')}</TabsTrigger>
        </TabsList>
        <TabsContent value='settings' className='space-y-5'>
          {query.data.groups.length > 0 && (
            <div className='flex flex-wrap items-center gap-x-5 gap-y-2 rounded-xl border border-slate-200/70 px-4 py-3 dark:border-white/10'>
              <Label className='flex items-center gap-2 text-sm font-normal'>
                <Checkbox
                  checked={onlyEnabledGroups}
                  onCheckedChange={(checked) =>
                    setOnlyEnabledGroups(checked === true)
                  }
                />
                {t('Only groups with the Pelican test on')}
              </Label>
              <Label className='flex items-center gap-2 text-sm font-normal'>
                <Checkbox
                  checked={showDisabledChannels}
                  onCheckedChange={(checked) =>
                    setShowDisabledChannels(checked === true)
                  }
                />
                {t('Show disabled channels')}
              </Label>
            </div>
          )}
          {groupsContent}
          <PromptCard config={query.data} onChanged={onChanged} />
          <NotifyCard config={query.data} onChanged={onChanged} />
          <footer className='text-muted-foreground mt-8 text-xs leading-relaxed'>
            {t(
              'Each group has its own interval, from {{min}} to {{max}} minutes. The default is {{default}} minutes. A disabled channel stays out of the test and is marked as excluded.',
              {
                min: PELICAN_MIN_INTERVAL,
                max: PELICAN_MAX_INTERVAL,
                default: PELICAN_DEFAULT_INTERVAL,
              }
            )}
          </footer>
        </TabsContent>
        <TabsContent value='results'>
          <PelicanResultsPanel />
        </TabsContent>
        <TabsContent value='logs'>
          <PelicanLogsPanel />
        </TabsContent>
      </Tabs>
    </div>
  )
}
