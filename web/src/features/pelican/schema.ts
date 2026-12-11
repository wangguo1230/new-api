import { z } from 'zod'

export const PELICAN_MIN_INTERVAL = 1
export const PELICAN_MAX_INTERVAL = 10080
export const PELICAN_DEFAULT_INTERVAL = 1440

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
  pelican_enabled: z.boolean().catch(false),
  pelican_interval_minutes: z.number().catch(PELICAN_DEFAULT_INTERVAL),
  pelican_next_at: z.number().catch(0),
  models: z.array(pelicanModelSchema).catch([]),
})

export const pelicanListResponseSchema = z.object({
  success: z.literal(true),
  data: z.array(pelicanChannelSchema),
})

export type PelicanResult = z.infer<typeof pelicanResultSchema>
export type PelicanModel = z.infer<typeof pelicanModelSchema>
export type PelicanChannel = z.infer<typeof pelicanChannelSchema>

export function latestResult(model: PelicanModel): PelicanResult | null {
  return model.results[0] ?? null
}

export function countTestedModels(channel: PelicanChannel): number {
  return channel.models.filter((model) => model.results.length > 0).length
}
