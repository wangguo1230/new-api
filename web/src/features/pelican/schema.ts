import { z } from 'zod'

export const PELICAN_MIN_INTERVAL = 1
export const PELICAN_MAX_INTERVAL = 10080
export const PELICAN_DEFAULT_INTERVAL = 1440
export const PELICAN_PROMPT_MAX_LENGTH = 4000

export const PELICAN_INTERVAL_PRESETS = [10, 30, 60, 120] as const

export const PELICAN_NOTIFY_TYPES = [
  'email',
  'webhook',
  'bark',
  'gotify',
  'telegram',
] as const

export type PelicanNotifyType = (typeof PELICAN_NOTIFY_TYPES)[number]

export const pelicanResultSchema = z.object({
  id: z.number(),
  status: z.enum(['success', 'failed', 'unsupported']).catch('failed'),
  created_at: z.number().catch(0),
  duration_ms: z.number().catch(0),
})

export const pelicanModelSchema = z.object({
  name: z.string(),
  results: z.array(pelicanResultSchema).catch([]),
})

export const pelicanChannelSchema = z.object({
  id: z.number(),
  name: z.string(),
  status: z.number().catch(0),
  removed: z.boolean().catch(false),
  models: z.array(pelicanModelSchema).catch([]),
})

export const pelicanGroupSchema = z.object({
  group: z.string(),
  enabled: z.boolean().catch(false),
  interval_minutes: z.number().catch(PELICAN_DEFAULT_INTERVAL),
  next_at: z.number().catch(0),
  running: z.boolean().catch(false),
  channels: z.array(pelicanChannelSchema).catch([]),
})

export const pelicanListResponseSchema = z.object({
  success: z.literal(true),
  data: z.array(pelicanGroupSchema),
})

export const pelicanConfigChannelSchema = z.object({
  id: z.number(),
  name: z.string(),
  status: z.number().catch(0),
  models: z.array(z.string()).catch([]),
  pelican_models: z.array(z.string()).catch([]),
})

export const pelicanConfigGroupSchema = z.object({
  group: z.string(),
  enabled: z.boolean().catch(false),
  interval_minutes: z.number().catch(PELICAN_DEFAULT_INTERVAL),
  next_at: z.number().catch(0),
  channels: z.array(pelicanConfigChannelSchema).catch([]),
})

export const pelicanAdminSchema = z.object({
  id: z.number(),
  username: z.string(),
  display_name: z.string().catch(''),
})

export const pelicanNotifySchema = z.object({
  admin_ids: z.array(z.number()).catch([]),
  notify_types: z.array(z.string()).catch([]),
})

export const pelicanConfigResponseSchema = z.object({
  success: z.literal(true),
  data: z.object({
    groups: z.array(pelicanConfigGroupSchema).catch([]),
    admins: z.array(pelicanAdminSchema).catch([]),
    notify: pelicanNotifySchema.catch({ admin_ids: [], notify_types: [] }),
    prompt: z.string().catch(''),
  }),
})

export const pelicanOverviewReasonSchema = z
  .enum([
    'visible',
    'history_only',
    'pending',
    'channel_disabled',
    'group_disabled',
    'model_unavailable',
    'no_results',
  ])
  .catch('visible')

export const pelicanOverviewModelSchema = z.object({
  name: z.string(),
  selected: z.boolean().catch(false),
  available: z.boolean().catch(false),
  visible: z.boolean().catch(false),
  reason: pelicanOverviewReasonSchema,
  result_count: z.number().catch(0),
  latest: pelicanResultSchema.nullable().catch(null),
})

export const pelicanOverviewChannelSchema = z.object({
  id: z.number(),
  name: z.string(),
  status: z.number().catch(0),
  removed: z.boolean().catch(false),
  result_count: z.number().catch(0),
  models: z.array(pelicanOverviewModelSchema).catch([]),
})

export const pelicanOverviewGroupSchema = z.object({
  group: z.string(),
  enabled: z.boolean().catch(false),
  interval_minutes: z.number().catch(PELICAN_DEFAULT_INTERVAL),
  next_at: z.number().catch(0),
  running: z.boolean().catch(false),
  channels: z.array(pelicanOverviewChannelSchema).catch([]),
})

export const pelicanOverviewSummarySchema = z.object({
  groups: z.number().catch(0),
  enabled_groups: z.number().catch(0),
  channels: z.number().catch(0),
  enabled_channels: z.number().catch(0),
  disabled_channels: z.number().catch(0),
  results: z.number().catch(0),
  disabled_channel_results: z.number().catch(0),
})

export const pelicanOverviewResponseSchema = z.object({
  success: z.literal(true),
  data: z.object({
    groups: z.array(pelicanOverviewGroupSchema).catch([]),
    summary: pelicanOverviewSummarySchema.catch({
      groups: 0,
      enabled_groups: 0,
      channels: 0,
      enabled_channels: 0,
      disabled_channels: 0,
      results: 0,
      disabled_channel_results: 0,
    }),
  }),
})

export const pelicanTestLogSchema = z.object({
  id: z.number(),
  group: z.string().catch(''),
  channel_id: z.number().catch(0),
  channel_name: z.string().catch(''),
  model: z.string().catch(''),
  status: z.enum(['success', 'failed', 'unsupported']).catch('failed'),
  duration_ms: z.number().catch(0),
  detail: z.string().catch(''),
  created_at: z.number().catch(0),
})

export const pelicanTestLogsResponseSchema = z.object({
  success: z.literal(true),
  data: z.array(pelicanTestLogSchema).catch([]),
})

export const pelicanHistoryClearResponseSchema = z.object({
  success: z.literal(true),
  data: z.object({
    deleted: z.number().catch(0),
    channels: z.number().catch(0),
  }),
})

export type PelicanResult = z.infer<typeof pelicanResultSchema>
export type PelicanModel = z.infer<typeof pelicanModelSchema>
export type PelicanChannel = z.infer<typeof pelicanChannelSchema>
export type PelicanGroup = z.infer<typeof pelicanGroupSchema>
export type PelicanConfigChannel = z.infer<typeof pelicanConfigChannelSchema>
export type PelicanConfigGroup = z.infer<typeof pelicanConfigGroupSchema>
export type PelicanAdmin = z.infer<typeof pelicanAdminSchema>
export type PelicanNotify = z.infer<typeof pelicanNotifySchema>
export type PelicanConfig = z.infer<typeof pelicanConfigResponseSchema>['data']
export type PelicanOverviewReason = z.infer<typeof pelicanOverviewReasonSchema>
export type PelicanOverviewModel = z.infer<typeof pelicanOverviewModelSchema>
export type PelicanOverviewChannel = z.infer<
  typeof pelicanOverviewChannelSchema
>
export type PelicanOverviewGroup = z.infer<typeof pelicanOverviewGroupSchema>
export type PelicanOverviewSummary = z.infer<
  typeof pelicanOverviewSummarySchema
>
export type PelicanOverview = z.infer<
  typeof pelicanOverviewResponseSchema
>['data']
export type PelicanTestLog = z.infer<typeof pelicanTestLogSchema>

export function latestResult(model: PelicanModel): PelicanResult | null {
  return model.results[0] ?? null
}

export function countTestedModels(channel: PelicanChannel): number {
  return channel.models.filter((model) => model.results.length > 0).length
}
