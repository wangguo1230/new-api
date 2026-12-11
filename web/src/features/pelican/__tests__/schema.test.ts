import { describe, expect, it } from 'vitest'

import {
  countTestedModels,
  latestResult,
  pelicanChannelSchema,
  pelicanResultSchema,
} from '../schema'

describe('pelican schema', () => {
  it('defaults an unknown result status to failed', () => {
    const parsed = pelicanResultSchema.parse({
      id: 1,
      status: 'weird',
      created_at: 10,
      duration_ms: 20,
    })
    expect(parsed.status).toBe('failed')
  })

  it('keeps the newest result first and counts tested models', () => {
    const channel = pelicanChannelSchema.parse({
      id: 7,
      name: 'Primary',
      pelican_enabled: true,
      pelican_interval_minutes: 60,
      pelican_next_at: 0,
      models: [
        {
          name: 'gpt-4o',
          results: [
            { id: 2, status: 'success', created_at: 20, duration_ms: 1 },
            { id: 1, status: 'failed', created_at: 10, duration_ms: 1 },
          ],
        },
        { name: 'text-embedding-3-small', results: [] },
      ],
    })
    expect(latestResult(channel.models[0])?.id).toBe(2)
    expect(countTestedModels(channel)).toBe(1)
  })
})
