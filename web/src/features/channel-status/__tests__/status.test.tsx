import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, within, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { ChannelStatusCard, ChannelStatusPage } from '..'

vi.mock('@/components/layout', () => ({
  PublicLayout: (props: { children: ReactNode }) => props.children,
}))

function renderPage() {
  return render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <ChannelStatusPage />
    </QueryClientProvider>
  )
}

it('shows the latest 60 actual checks in order and preserves zero availability', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      days: 7,
      data: [
        {
          id: 1,
          name: 'East',
          type: 1,
          model: 'model-a',
          status: 'unhealthy',
          availability: 0,
          latency_ms: 12,
          history: [
            { succeeded: false, latency_ms: 900 },
            ...Array(58).fill({ succeeded: true, latency_ms: 120 }),
            { succeeded: true, latency_ms: 5000 },
            { succeeded: false, latency_ms: 800 },
          ],
        },
      ],
    },
  })
  renderPage()
  expect(await screen.findByText('East')).toBeVisible()
  expect(screen.getByText('12')).toBeVisible()
  expect(screen.getByText('ms')).toBeVisible()
  expect(screen.getByText('0')).toBeVisible()
  expect(screen.getByText('%')).toBeVisible()
  const history = within(screen.getByRole('figure'))
  expect(history.getAllByTitle(/^Healthy · /)).toHaveLength(58)
  expect(history.getByTitle('Slow · 5,000 ms')).toBeVisible()
  expect(history.getAllByTitle(/Healthy|Slow|Unhealthy/).at(-1)).toHaveAttribute(
    'title',
    'Unhealthy · 800 ms'
  )
  expect(history.getByText('Past')).toBeVisible()
  expect(history.getByText('Now')).toBeVisible()
})

it('renders healthy, slow and failed samples as equal-height bars', () => {
  render(
    <ChannelStatusCard
      days={7}
      channel={{
        id: 1,
        name: 'East',
        status: 'healthy',
        latency_ms: 45,
        history: [
          { succeeded: true, latency_ms: 100 },
          { succeeded: true, latency_ms: 5000 },
          { succeeded: false, latency_ms: 800 },
        ],
      }}
    />
  )
  const bars = within(screen.getByRole('figure')).getAllByTitle(
    /Healthy|Slow|Unhealthy/
  )
  expect(bars).toHaveLength(3)
  expect(bars[0]).toHaveClass('bg-emerald-500', 'h-full')
  expect(bars[1]).toHaveClass('bg-amber-400', 'h-full')
  expect(bars[2]).toHaveClass('bg-rose-500', 'h-full')
})

it('keeps a single sample narrow and does not use conversation latency as PING', () => {
  render(<ChannelStatusCard days={7} channel={{ id: 1, name: 'East', status: 'healthy', latency_ms: 45, history: [{ succeeded: true, latency_ms: 45 }] }} />)
  expect(screen.getByText('Endpoint PING').parentElement).toHaveTextContent('Not collected')
  const sample = within(screen.getByRole('figure')).getByTitle('Healthy · 45 ms')
  expect(sample.parentElement).toHaveClass('grid-cols-[repeat(60,minmax(0,1fr))]')
  expect(sample.parentElement?.children).toHaveLength(1)
})

it('shows missing measurements without inventing samples', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      days: 7,
      data: [
        {
          id: 1,
          name: 'West',
          type: 1,
          model: 'model-b',
          status: 'unknown',
          latency_ms: null,
          availability: null,
          history: [],
        },
      ],
    },
  })
  renderPage()
  expect(await screen.findByText('Unknown')).toBeVisible()
  expect(screen.getAllByText('—')).toHaveLength(2)
  expect(within(screen.getByRole('figure')).getByText('No Data')).toBeVisible()
})

it('requests the selected window and offers auto refresh controls', async () => {
  const get = vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, days: 7, data: [] },
  })
  renderPage()
  expect(await screen.findByText('No channels found')).toBeInTheDocument()
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith(
      '/api/status/channels?days=7',
      expect.anything()
    )
  )

  fireEvent.click(screen.getByRole('button', { name: '15 days' }))
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith(
      '/api/status/channels?days=15',
      expect.anything()
    )
  )

  fireEvent.click(screen.getByRole('button', { name: '60s' }))
  expect(screen.getByRole('button', { name: '60s' })).toHaveAttribute(
    'aria-pressed',
    'true'
  )

  const before = get.mock.calls.length
  fireEvent.click(screen.getByRole('button', { name: 'Refresh now' }))
  await waitFor(() =>
    expect(get.mock.calls.length).toBeGreaterThan(before)
  )
})

it('groups channels by group and lists multi-group channels under each group', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      days: 7,
      data: [
        {
          id: 1,
          name: 'East',
          type: 1,
          model: 'model-a',
          groups: ['default', 'vip'],
          status: 'healthy',
          latency_ms: 10,
          availability: 100,
          history: [],
        },
        {
          id: 2,
          name: 'West',
          type: 1,
          model: 'model-b',
          groups: ['vip'],
          status: 'healthy',
          latency_ms: 10,
          availability: 100,
          history: [],
        },
        {
          id: 3,
          name: 'Plain',
          type: 1,
          model: 'model-c',
          groups: [],
          status: 'unknown',
          latency_ms: null,
          availability: null,
          history: [],
        },
      ],
    },
  })
  renderPage()
  expect(
    await screen.findByRole('heading', { name: /default\s*1/ })
  ).toBeVisible()
  expect(screen.getByRole('heading', { name: /vip\s*2/ })).toBeVisible()
  expect(screen.getByRole('heading', { name: /Ungrouped\s*1/ })).toBeVisible()
  expect(screen.getAllByText('East')).toHaveLength(2)
  expect(screen.getByText('Plain')).toBeVisible()
})

it('shows only monitored group sections when a group filter is configured', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      days: 7,
      monitored_groups: ['vip'],
      available_groups: ['default', 'vip'],
      data: [
        {
          id: 1,
          name: 'East',
          type: 1,
          model: 'model-a',
          groups: ['default', 'vip'],
          status: 'healthy',
          latency_ms: 10,
          availability: 100,
          history: [],
        },
        {
          id: 2,
          name: 'West',
          type: 1,
          model: 'model-b',
          groups: ['vip'],
          status: 'healthy',
          latency_ms: 10,
          availability: 100,
          history: [],
        },
      ],
    },
  })
  renderPage()
  expect(
    await screen.findByRole('heading', { name: /vip\s*2/ })
  ).toBeVisible()
  expect(
    screen.queryByRole('heading', { name: /default/ })
  ).not.toBeInTheDocument()
  expect(screen.getAllByText('East')).toHaveLength(1)
  expect(screen.getByText('Monitored groups:')).toBeVisible()
})

it('allows retry after a failed request and distinguishes an empty list', async () => {
  vi.spyOn(api, 'get')
    .mockResolvedValueOnce({ data: { success: false } })
    .mockResolvedValueOnce({ data: { success: true, data: [] } })
  renderPage()
  expect(screen.getByText('Loading...')).toBeInTheDocument()
  expect(
    await screen.findByText('Could not load channel status')
  ).toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: 'Retry' }))
  expect(await screen.findByText('No channels found')).toBeInTheDocument()
})
