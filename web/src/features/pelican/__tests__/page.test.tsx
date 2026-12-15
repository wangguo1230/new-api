import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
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

function groupPayload(overrides: Record<string, unknown> = {}) {
  return {
    success: true,
    data: [
      {
        group: 'default',
        enabled: true,
        interval_minutes: 30,
        next_at: 0,
        running: false,
        channels: [
          {
            id: 1,
            name: 'alpha',
            status: 1,
            removed: false,
            models: [{ name: 'model-a', results: [] }],
          },
        ],
        ...overrides,
      },
    ],
  }
}

function stubObjectUrls() {
  Object.defineProperty(URL, 'createObjectURL', {
    configurable: true,
    writable: true,
    value: vi.fn(() => 'blob:pelican-artwork'),
  })
  Object.defineProperty(URL, 'revokeObjectURL', {
    configurable: true,
    writable: true,
    value: vi.fn(),
  })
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
  // Channel, test time and duration share one line under the model name.
  expect(
    within(screen.getAllByRole('article')[0]).getByTitle('alpha · #1 · — · —')
  ).toBeVisible()
})

it('marks the group and untested cards as testing while a run is in progress', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: groupPayload({ running: true }),
  })
  renderPelicanPage()

  const testingMarks = await screen.findAllByText('Testing')
  expect(testingMarks).toHaveLength(2)
  expect(screen.queryByText('Pending')).toBeNull()
})

it('keeps the Pending mark when no run is in progress', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: groupPayload({ running: false }),
  })
  renderPelicanPage()

  expect(await screen.findByText('Pending')).toBeVisible()
  expect(screen.queryByText('Testing')).toBeNull()
})

it('opens the enlarged dialog from a generated artwork and closes it', async () => {
  stubObjectUrls()
  const artwork = new Blob(['<svg xmlns="http://www.w3.org/2000/svg"/>'], {
    type: 'image/svg+xml',
  })
  vi.spyOn(api, 'get').mockImplementation(async (url) =>
    url.includes('/api/pelican/artwork/')
      ? { data: artwork }
      : {
          data: groupPayload({
            channels: [
              {
                id: 1,
                name: 'alpha',
                status: 1,
                removed: false,
                models: [
                  {
                    name: 'model-a',
                    results: [
                      {
                        id: 11,
                        status: 'success',
                        created_at: 1_700_000_000,
                        duration_ms: 2_000,
                      },
                    ],
                  },
                ],
              },
            ],
          }),
        }
  )
  const user = userEvent.setup()
  renderPelicanPage()

  const enlarge = await screen.findByRole('button', {
    name: 'Enlarge model-a artwork from alpha',
  })
  await user.click(enlarge)

  const dialog = await screen.findByRole('dialog')
  expect(within(dialog).getByText('model-a')).toBeVisible()
  await user.click(within(dialog).getByRole('button', { name: 'Close' }))
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
})
