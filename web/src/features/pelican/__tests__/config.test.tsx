import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createElement } from 'react'
import { expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { PelicanConfigPage } from '../config'

function configPayload() {
  return {
    success: true,
    data: {
      groups: [
        {
          group: 'group-a',
          enabled: true,
          interval_minutes: 120,
          next_at: 0,
          channels: [
            {
              id: 1,
              name: 'alpha',
              status: 1,
              models: ['m1', 'm2'],
              pelican_models: ['m1'],
            },
            {
              id: 2,
              name: 'beta',
              status: 2,
              models: ['m1'],
              pelican_models: ['m1'],
            },
          ],
        },
        {
          group: 'group-b',
          enabled: false,
          interval_minutes: 1440,
          next_at: 0,
          channels: [
            {
              id: 3,
              name: 'gamma',
              status: 1,
              models: ['m3'],
              pelican_models: ['m3'],
            },
          ],
        },
      ],
      admins: [],
      notify: { admin_ids: [], notify_types: [] },
      prompt: 'draw a pelican',
    },
  }
}

function overviewPayload() {
  return {
    success: true,
    data: {
      groups: [
        {
          group: 'group-a',
          enabled: true,
          interval_minutes: 120,
          next_at: 0,
          running: false,
          channels: [
            {
              id: 1,
              name: 'alpha',
              status: 1,
              removed: false,
              result_count: 1,
              models: [
                {
                  name: 'm1',
                  selected: true,
                  available: true,
                  visible: true,
                  reason: 'visible',
                  result_count: 1,
                  latest: {
                    id: 11,
                    status: 'success',
                    created_at: 1_700_000_000,
                    duration_ms: 2_000,
                  },
                },
              ],
            },
            {
              id: 2,
              name: 'beta',
              status: 2,
              removed: true,
              result_count: 1,
              models: [
                {
                  name: 'm1',
                  selected: false,
                  available: true,
                  visible: true,
                  reason: 'channel_disabled',
                  result_count: 1,
                  latest: {
                    id: 12,
                    status: 'failed',
                    created_at: 1_700_000_100,
                    duration_ms: 90,
                  },
                },
              ],
            },
          ],
        },
        {
          group: 'group-b',
          enabled: false,
          interval_minutes: 1440,
          next_at: 0,
          running: false,
          channels: [],
        },
      ],
      summary: {
        groups: 2,
        enabled_groups: 1,
        channels: 2,
        enabled_channels: 1,
        disabled_channels: 1,
        results: 2,
        disabled_channel_results: 1,
      },
    },
  }
}

function logsPayload() {
  return {
    success: true,
    data: [
      {
        id: 2,
        group: 'group-a',
        channel_id: 1,
        channel_name: 'alpha',
        model: 'm1',
        status: 'failed',
        duration_ms: 300000,
        detail: 'timed out after 10m0s at stage do_request',
        created_at: 1_700_000_200,
      },
      {
        id: 1,
        group: 'group-a',
        channel_id: 1,
        channel_name: 'alpha',
        model: 'm1',
        status: 'success',
        duration_ms: 150000,
        detail: '',
        created_at: 1_700_000_100,
      },
    ],
  }
}

function renderConfigPage() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    createElement(
      QueryClientProvider,
      { client },
      createElement(PelicanConfigPage)
    )
  )
}

function mockGets() {
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/channel/pelican/overview') {
      return { data: overviewPayload() }
    }
    if (url === '/api/channel/pelican/logs') {
      return { data: logsPayload() }
    }
    return { data: configPayload() }
  })
}

it('switches to the results tab and explains why each model is shown or hidden', async () => {
  mockGets()
  const user = userEvent.setup()
  renderConfigPage()

  expect(await screen.findByText('group-a')).toBeVisible()
  const pageRoot = screen
    .getByRole('heading', { name: 'Pelican Test Settings' })
    .closest('div.w-full')
  expect(pageRoot).not.toBeNull()
  expect(pageRoot).not.toHaveClass('max-w-5xl')
  await user.click(screen.getByRole('tab', { name: 'Results overview' }))

  expect(await screen.findByText('Shown on the Pelican page')).toBeVisible()
  expect(
    screen.getByText('Channel disabled (shown grayed on the Pelican page)')
  ).toBeVisible()
  expect(screen.getByText('alpha')).toBeVisible()
  expect(screen.getByText('beta')).toBeVisible()
})

it('filters results by display status in the results tab', async () => {
  mockGets()
  const user = userEvent.setup()
  renderConfigPage()

  await user.click(
    await screen.findByRole('tab', { name: 'Results overview' })
  )
  await screen.findByText('Shown on the Pelican page')

  await user.click(screen.getByRole('button', { name: 'Shown' }))
  expect(screen.getByText('alpha')).toBeVisible()
  expect(screen.queryByText('beta')).toBeNull()

  await user.click(screen.getByRole('button', { name: 'Channel disabled' }))
  expect(screen.getByText('beta')).toBeVisible()
  expect(screen.queryByText('alpha')).toBeNull()
})

it('shows test audit logs with failure detail and filters by status', async () => {
  mockGets()
  const user = userEvent.setup()
  renderConfigPage()

  expect(await screen.findByText('group-a')).toBeVisible()
  await user.click(screen.getByRole('tab', { name: 'Audit log' }))

  expect(
    await screen.findByText('timed out after 10m0s at stage do_request')
  ).toBeVisible()
  expect(screen.getAllByText('alpha').length).toBeGreaterThan(0)
  expect(screen.getAllByText('m1').length).toBe(2)

  await user.click(screen.getByRole('button', { name: 'Failed' }))
  expect(screen.getAllByText('m1')).toHaveLength(1)
  expect(
    screen.getByText('timed out after 10m0s at stage do_request')
  ).toBeVisible()

  await user.click(screen.getByRole('button', { name: 'Success' }))
  expect(screen.getAllByText('m1')).toHaveLength(1)
  expect(
    screen.queryByText('timed out after 10m0s at stage do_request')
  ).toBeNull()
})

it('saves the test prompt from the settings tab', async () => {
  mockGets()
  const putSpy = vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true, data: { prompt: 'draw a cat' } },
  })
  const user = userEvent.setup()
  renderConfigPage()

  const textarea = await screen.findByRole('textbox', { name: 'Test prompt' })
  expect(textarea).toHaveValue('draw a pelican')
  const saveButton = screen.getByRole('button', { name: 'Save prompt' })
  expect(saveButton).toBeDisabled()

  await user.clear(textarea)
  await user.type(textarea, 'draw a cat')
  await user.click(screen.getByRole('button', { name: 'Save prompt' }))

  await waitFor(() =>
    expect(putSpy).toHaveBeenCalledWith('/api/channel/pelican/prompt', {
      prompt: 'draw a cat',
    })
  )
})

it('filters settings by enabled groups and hides disabled channels', async () => {
  mockGets()
  const user = userEvent.setup()
  renderConfigPage()

  expect(await screen.findByText('group-b')).toBeVisible()
  await user.click(
    screen.getByRole('checkbox', {
      name: 'Only groups with the Pelican test on',
    })
  )
  expect(screen.getByText('group-b')).not.toBeVisible()
  expect(screen.getByText('group-a')).toBeVisible()

  await user.click(
    screen.getByRole('checkbox', {
      name: 'Only groups with the Pelican test on',
    })
  )
  expect(screen.getByText('group-b')).toBeVisible()

  expect(screen.getByText('beta')).toBeVisible()
  await user.click(
    screen.getByRole('checkbox', { name: 'Show disabled channels' })
  )
  expect(screen.queryByText('beta')).toBeNull()
  expect(screen.getByText('alpha')).toBeVisible()
})

it('clears disabled channel history after confirmation', async () => {
  mockGets()
  const postSpy = vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: { deleted: 1, channels: 1 } },
  })
  const user = userEvent.setup()
  renderConfigPage()

  await user.click(
    await screen.findByRole('tab', { name: 'Results overview' })
  )
  const clearAll = await screen.findByRole('button', {
    name: 'Clear disabled channel history',
  })
  await user.click(clearAll)

  const dialog = await screen.findByRole('alertdialog')
  expect(
    within(dialog).getByText('Clear disabled channel history?')
  ).toBeVisible()
  await user.click(within(dialog).getByRole('button', { name: 'Clear history' }))

  await waitFor(() =>
    expect(postSpy).toHaveBeenCalledWith(
      '/api/channel/pelican/history/clear',
      { channel_ids: [] }
    )
  )
})
