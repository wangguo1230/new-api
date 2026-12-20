/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useQuery } from '@tanstack/react-query'
import { CheckCircle2, ExternalLink, RefreshCw } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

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

const diagnosticChannelSchema = z.object({
  id: z.number(),
  name: z.string().catch(''),
  status: z.number().catch(0),
})

const diagnosticIssueSchema = z.object({
  type: z.string(),
  severity: z.string().catch('info'),
  message: z.string().catch(''),
})

const diagnosticGroupSchema = z.object({
  name: z.string(),
  in_group_ratio: z.boolean().catch(false),
  ratio: z.number().nullable().optional(),
  user_usable: z.boolean().catch(false),
  internal: z.boolean().catch(false),
  auto_group: z.boolean().catch(false),
  channels: z.array(diagnosticChannelSchema).default([]),
  total_channel_count: z.number().catch(0),
  enabled_channel_count: z.number().catch(0),
  user_count: z.number().catch(0),
  token_count: z.number().catch(0),
  enabled_token_count: z.number().catch(0),
  issue_types: z.array(z.string()).default([]),
  issues: z.array(diagnosticIssueSchema).default([]),
  actions: z.array(z.string()).default([]),
})

const diagnosticsSchema = z.object({
  generated_at: z.number().catch(0),
  summary: z.object({
    total_groups: z.number().catch(0),
    error_groups: z.number().catch(0),
    warning_groups: z.number().catch(0),
    info_groups: z.number().catch(0),
    healthy_groups: z.number().catch(0),
  }),
  groups: z.array(diagnosticGroupSchema).default([]),
})

type DiagnosticGroup = z.infer<typeof diagnosticGroupSchema>
type DiagnosticsResult = z.infer<typeof diagnosticsSchema>

const ISSUE_LABELS: Record<string, string> = {
  channel_group_not_configured:
    'Enabled channels use this group, but it is not configured in group pricing.',
  group_not_user_selectable:
    'This group has a ratio but is not enabled for user selection.',
  config_usable_missing_ratio:
    'This group is marked user-selectable but has no ratio configured.',
  user_selectable_no_enabled_channel:
    'Users can select this group, but no enabled channel is serving it.',
  tokens_in_unusable_group:
    'Enabled API keys still reference this group, but it is not usable.',
  auto_group_unusable:
    'This group is listed in AutoGroups but is not usable by users.',
  no_linked_users_or_tokens: 'No users or API keys are linked to this group.',
}

const ACTION_LINKS: Record<string, { href: string; label: string }> = {
  configure_group_ratio: {
    href: '/system-settings/billing/group-pricing',
    label: 'Edit group pricing',
  },
  enable_user_selectable: {
    href: '/system-settings/billing/group-pricing',
    label: 'Edit group pricing',
  },
  edit_channel_group: { href: '/channels', label: 'Open channels' },
  add_or_enable_channel: { href: '/channels', label: 'Open channels' },
  cleanup_group: {
    href: '/system-settings/billing/group-pricing',
    label: 'Edit group pricing',
  },
  review_group: {
    href: '/system-settings/billing/group-pricing',
    label: 'Edit group pricing',
  },
}

async function fetchDiagnostics(
  signal?: AbortSignal
): Promise<DiagnosticsResult> {
  const result = await api.get('/api/group/diagnostics', { signal })
  return diagnosticsSchema.parse(requireServerSuccess(result.data).data)
}

function hasSeverity(group: DiagnosticGroup, severity: string) {
  return group.issues.some((issue) => issue.severity === severity)
}

function hasIssueType(group: DiagnosticGroup, issueType: string) {
  return group.issues.some((issue) => issue.type === issueType)
}

function formatTime(timestamp: number, locale: string | undefined) {
  if (!timestamp) return '—'
  return new Date(timestamp * 1000).toLocaleString(locale)
}

const SEVERITY_DOT_CLASS: Record<string, string> = {
  error: 'mt-1.5 inline-block size-1.5 shrink-0 rounded-full bg-rose-500',
  warning: 'mt-1.5 inline-block size-1.5 shrink-0 rounded-full bg-amber-500',
  info: 'mt-1.5 inline-block size-1.5 shrink-0 rounded-full bg-sky-500',
}

const TONE_DOT_CLASS: Record<string, string> = {
  error: 'bg-rose-500',
  warning: 'bg-amber-500',
  info: 'bg-sky-500',
}

function SeverityDot(props: { severity: string }) {
  return (
    <span
      aria-hidden='true'
      className={SEVERITY_DOT_CLASS[props.severity] ?? SEVERITY_DOT_CLASS.info}
    />
  )
}

function GroupCard(props: { group: DiagnosticGroup }) {
  const { t } = useTranslation()
  const { group } = props

  const actions = useMemo(() => {
    const seen = new Set<string>()
    return group.actions
      .map((action) => ACTION_LINKS[action])
      .filter((link): link is { href: string; label: string } => {
        if (!link) return false
        const key = `${link.href}|${link.label}`
        if (seen.has(key)) return false
        seen.add(key)
        return true
      })
  }, [group.actions])

  return (
    <div className='rounded-lg border p-4'>
      <div className='flex flex-wrap items-center gap-2'>
        <span className='font-mono text-sm font-medium break-all'>
          {group.name}
        </span>
        {!group.in_group_ratio && (
          <Badge variant='destructive'>{t('Not in group pricing')}</Badge>
        )}
        {group.in_group_ratio && !group.user_usable && !group.internal && (
          <Badge variant='warning'>{t('Not user-selectable')}</Badge>
        )}
        {group.internal && (
          <Badge variant='outline'>{t('Internal group')}</Badge>
        )}
        {group.auto_group && (
          <Badge variant='secondary'>{t('Auto group')}</Badge>
        )}
        {group.in_group_ratio && group.ratio != null && (
          <Badge variant='outline'>
            {t('Ratio')}: {group.ratio}x
          </Badge>
        )}
      </div>

      <div className='text-muted-foreground mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs'>
        <span>
          {t('Users')}: {group.user_count}
        </span>
        <span>
          {t('API keys')}: {group.token_count} ({t('Enabled')}:{' '}
          {group.enabled_token_count})
        </span>
        <span>
          {t('Channels')}: {group.enabled_channel_count}/
          {group.total_channel_count}
        </span>
      </div>

      {group.issues.length > 0 && (
        <ul className='mt-3 space-y-1 text-sm'>
          {group.issues.map((issue) => (
            <li key={issue.type} className='flex gap-2'>
              <SeverityDot severity={issue.severity} />
              <span>{t(ISSUE_LABELS[issue.type] ?? issue.message)}</span>
            </li>
          ))}
        </ul>
      )}

      {group.channels.length > 0 && (
        <div className='mt-3 flex flex-wrap gap-2'>
          {group.channels.map((channel) => (
            <Badge
              key={channel.id}
              variant={channel.status === 1 ? 'secondary' : 'outline'}
              className='font-normal'
            >
              #{channel.id} {channel.name}
              {channel.status !== 1 ? ` · ${t('Disabled')}` : ''}
            </Badge>
          ))}
        </div>
      )}

      {actions.length > 0 && (
        <div className='mt-3 flex flex-wrap gap-2'>
          {actions.map((link) => (
            <Button
              key={`${link.href}|${link.label}`}
              variant='outline'
              size='sm'
              render={<a href={link.href} />}
            >
              {t(link.label)}
              <ExternalLink />
            </Button>
          ))}
        </div>
      )}
    </div>
  )
}

function DiagnosticSection(props: {
  title: string
  groups: DiagnosticGroup[]
  tone: 'error' | 'warning' | 'info'
}) {
  const { t } = useTranslation()
  const { groups } = props
  if (groups.length === 0) return null

  const dotClass = TONE_DOT_CLASS[props.tone]

  return (
    <div className='space-y-3'>
      <div className='flex items-center gap-2'>
        <span className={`inline-block size-2 rounded-full ${dotClass}`} />
        <h4 className='text-sm font-semibold'>
          {t(props.title)} ({groups.length})
        </h4>
      </div>
      <div className='space-y-3'>
        {groups.map((group) => (
          <GroupCard key={group.name} group={group} />
        ))}
      </div>
    </div>
  )
}

export function GroupDiagnostics() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { data, isLoading, isError, error, refetch, isFetching } = useQuery({
    queryKey: ['group-diagnostics'],
    queryFn: ({ signal }) => fetchDiagnostics(signal),
  })

  if (isLoading) {
    return <LoadingState />
  }

  if (isError || !data) {
    return (
      <ErrorState description={error?.message} onRetry={() => void refetch()} />
    )
  }

  const errorGroups = data.groups.filter((group) => hasSeverity(group, 'error'))
  const warningGroups = data.groups.filter(
    (group) => !hasSeverity(group, 'error') && hasSeverity(group, 'warning')
  )
  const infoGroups = data.groups.filter(
    (group) =>
      !hasSeverity(group, 'error') &&
      !hasSeverity(group, 'warning') &&
      hasIssueType(group, 'no_linked_users_or_tokens')
  )
  const healthyGroups = data.groups.filter((group) => group.issues.length === 0)

  const summaryCards = [
    {
      label: t('Error groups'),
      value: data.summary.error_groups,
      className: 'text-rose-600',
    },
    {
      label: t('Warning groups'),
      value: data.summary.warning_groups,
      className: 'text-amber-600',
    },
    {
      label: t('Info groups'),
      value: data.summary.info_groups,
      className: 'text-sky-600',
    },
    {
      label: t('Healthy groups'),
      value: data.summary.healthy_groups,
      className: 'text-emerald-600',
    },
    {
      label: t('All groups'),
      value: data.summary.total_groups,
      className: 'text-foreground',
    },
  ]

  const noIssues =
    errorGroups.length === 0 &&
    warningGroups.length === 0 &&
    infoGroups.length === 0

  return (
    <div className='space-y-6'>
      <Card>
        <CardHeader className='flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between'>
          <div className='space-y-1'>
            <CardTitle>{t('Group diagnostics')}</CardTitle>
            <CardDescription>
              {t(
                'Inspect group configuration drift across channels, API keys, users and group pricing.'
              )}
            </CardDescription>
          </div>
          <div className='flex flex-wrap items-center gap-2'>
            <Button variant='outline' size='sm' render={<a href='/channels' />}>
              {t('Open channels')}
            </Button>
            <Button
              variant='outline'
              size='sm'
              render={<a href='/system-settings/billing/group-pricing' />}
            >
              {t('Edit group pricing')}
            </Button>
            <Button
              variant='outline'
              size='sm'
              onClick={() => void refetch()}
              disabled={isFetching}
            >
              <RefreshCw className={isFetching ? 'animate-spin' : undefined} />
              {t('Refresh')}
            </Button>
          </div>
        </CardHeader>
        <CardContent className='space-y-4'>
          <div className='text-muted-foreground text-xs'>
            {t('Last updated')}: {formatTime(data.generated_at, locale)}
          </div>
          <div className='grid grid-cols-2 gap-3 md:grid-cols-5'>
            {summaryCards.map((card) => (
              <div key={card.label} className='rounded-lg border p-3'>
                <div className='text-muted-foreground text-xs'>
                  {card.label}
                </div>
                <div
                  className={`mt-1 text-2xl font-semibold ${card.className}`}
                >
                  {card.value}
                </div>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      {noIssues ? (
        <div className='text-muted-foreground flex items-center justify-center gap-2 rounded-lg border py-10 text-sm'>
          <CheckCircle2 className='size-4 text-emerald-600' />
          {t('No issues found')}
        </div>
      ) : (
        <div className='space-y-6'>
          <DiagnosticSection
            title='Abnormal groups'
            groups={errorGroups}
            tone='error'
          />
          <DiagnosticSection
            title='Needs attention'
            groups={warningGroups}
            tone='warning'
          />
          <DiagnosticSection
            title='No linked users or API keys'
            groups={infoGroups}
            tone='info'
          />
        </div>
      )}

      {healthyGroups.length > 0 && (
        <div className='text-muted-foreground flex items-center gap-2 text-xs'>
          <CheckCircle2 className='size-3.5 text-emerald-600' />
          {t('Healthy groups')}: {healthyGroups.length}
        </div>
      )}
    </div>
  )
}
