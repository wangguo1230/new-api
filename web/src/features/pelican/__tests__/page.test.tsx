import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { createElement } from 'react'
import { expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { Route } from '@/routes/_authenticated/pelican'

function renderPelicanPage() {
  const Page = Route.options.component
  if (!Page) throw new Error('Missing pelican page')
  render(
    createElement(
      QueryClientProvider,
      { client: new QueryClient() },
      createElement(Page)
    )
  )
}

it('shows the empty artwork wall when no group is enabled', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: [] },
  })
  renderPelicanPage()
  expect(await screen.findByText('No group is showing artwork yet')).toBeVisible()
})

it('lays out every selected model of a group as one flat wall', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: [
        {
          group: 'default',
          enabled: true,
          interval_minutes: 30,
          next_at: 0,
          channels: [
            {
              id: 1,
              name: 'alpha',
              status: 1,
              removed: false,
              models: [{ name: 'model-a', results: [] }],
            },
            {
              id: 2,
              name: 'beta',
              status: 1,
              removed: false,
              models: [{ name: 'model-b', results: [] }],
            },
            {
              id: 3,
              name: 'gamma',
              status: 2,
              removed: true,
              models: [{ name: 'model-c', results: [] }],
            },
          ],
        },
      ],
    },
  })
  renderPelicanPage()

  expect(await screen.findAllByRole('article')).toHaveLength(3)
  expect(screen.getByText('model-a')).toBeVisible()
  expect(screen.getByText('model-b')).toBeVisible()
  expect(screen.getByText('model-c')).toBeVisible()
  expect(screen.getByText('alpha')).toBeVisible()
  expect(screen.getByText('beta')).toBeVisible()
  expect(screen.getByText('gamma')).toBeVisible()
  expect(screen.queryByRole('heading', { name: 'alpha' })).toBeNull()
  expect(screen.getAllByText('Excluded').length).toBeGreaterThan(0)
})
