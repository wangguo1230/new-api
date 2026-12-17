import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import { expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { ChannelStatusCard, ChannelStatusPage } from '..'
import { ProbeErrorCell } from '../config'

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

it('shows the latest 60 probe samples in order and preserves zero availability', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      days: 7,
      monitored_groups: ['vip'],
      data: [
        {
          group: 'vip',
          model: 'model-a',
          status: 'unhealthy',
          availability: 0,
          latency_ms: 12,
          last_probed_at: 1765800000,
          history: [
            { succeeded: false, latency_ms: 900, created_at: 1 },
            ...Array(58).fill({
              succeeded: true,
              latency_ms: 120,
              created_at: 2,
            }),
            { succeeded: true, latency_ms: 5000, created_at: 3 },
            { succeeded: false, latency_ms: 800, created_at: 4 },
          ],
        },
      ],
    },
  })
  renderPage()
  expect(await screen.findByText('vip')).toBeVisible()
  expect(screen.queryByText('model-a')).not.toBeInTheDocument()
  expect(screen.getByText('12')).toBeVisible()
  expect(screen.getByText('ms')).toBeVisible()
  expect(screen.getByText('0')).toBeVisible()
  expect(screen.getByText('%')).toBeVisible()
  const history = within(screen.getByRole('figure'))
  const bars = [...screen.getByRole('figure').querySelectorAll('rect')]
  const titles = bars.map((bar) => bar.querySelector('title')?.textContent)
  expect(bars).toHaveLength(60)
  expect(
    titles.filter((title) => title?.startsWith('Healthy · '))
  ).toHaveLength(58)
  expect(titles).toContain('Slow · 5,000 ms')
  expect(titles.at(-1)).toBe('Unhealthy · 800 ms')
  expect(history.getByText('Past')).toBeVisible()
  expect(history.getByText('Now')).toBeVisible()
})

it('renders healthy, slow and failed samples as equal-width full-height bars', () => {
  render(
    <ChannelStatusCard
      days={7}
      status={{
        group: 'vip',
        status: 'healthy',
        latency_ms: 45,
        availability: 100,
        last_probed_at: 1765800000,
        history: [
          { succeeded: true, latency_ms: 100, created_at: 1 },
          { succeeded: true, latency_ms: 5000, created_at: 2 },
          { succeeded: false, latency_ms: 800, created_at: 3 },
        ],
      }}
    />
  )
  const bars = [...screen.getByRole('figure').querySelectorAll('rect')]
  const sampleBars = bars.filter((bar) =>
    /^(Healthy|Slow|Unhealthy)/.test(
      bar.querySelector('title')?.textContent ?? ''
    )
  )
  expect(sampleBars).toHaveLength(3)
  expect(sampleBars[0]).toHaveClass('fill-emerald-500')
  expect(sampleBars[1]).toHaveClass('fill-amber-400')
  expect(sampleBars[2]).toHaveClass('fill-rose-500')
  expect(bars).toHaveLength(60)
  expect(new Set(bars.map((bar) => bar.getAttribute('width')))).toEqual(
    new Set(['1.5'])
  )
  expect(new Set(bars.map((bar) => bar.getAttribute('height')))).toEqual(
    new Set(['16'])
  )
  const xs = bars.map((bar) => Number(bar.getAttribute('x')))
  expect(
    xs.every(
      (x, index) => index === 0 || Math.abs(x - xs[index - 1] - 2) < 1e-9
    )
  ).toBe(true)
})

it('fills history before monitoring started with green bars', () => {
  render(
    <ChannelStatusCard
      days={7}
      status={{
        group: 'vip',
        status: 'healthy',
        latency_ms: 45,
        availability: 100,
        last_probed_at: 1765800000,
        history: [{ succeeded: true, latency_ms: 45, created_at: 1 }],
      }}
    />
  )
  const figure = within(screen.getByRole('figure'))
  const bars = [...screen.getByRole('figure').querySelectorAll('rect')]
  expect(bars).toHaveLength(60)
  const placeholders = bars.filter(
    (bar) =>
      bar.querySelector('title')?.textContent === 'Before monitoring started'
  )
  expect(placeholders).toHaveLength(59)
  expect(placeholders[0]).toHaveClass('fill-emerald-500')
  expect(bars[59].querySelector('title')).toHaveTextContent('Healthy · 45 ms')
  expect(figure.getByText('Past')).toBeVisible()
})

it('opens the full probe error in a popover without stretching the row', async () => {
  render(
    <ProbeErrorCell
      errorMessage='all 2 candidate models failed; last model X: HTTP 502'
      failedAttempts='#1 model=a status=404 error=not found'
    />
  )
  const trigger = screen.getByRole('button')
  const clampedText = within(trigger).getByText(
    'all 2 candidate models failed; last model X: HTTP 502'
  )
  expect(clampedText).toHaveClass('line-clamp-2')
  expect(trigger).toHaveAttribute('aria-expanded', 'false')
  fireEvent.click(trigger)
  const dialog = await screen.findByRole('dialog')
  expect(trigger).toHaveAttribute('aria-expanded', 'true')
  expect(dialog).toHaveTextContent(
    'all 2 candidate models failed; last model X: HTTP 502'
  )
  expect(dialog).toHaveTextContent('#1 model=a status=404 error=not found')
  expect(clampedText).toHaveClass('line-clamp-2')
})

it('shows missing measurements without inventing samples', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      days: 7,
      data: [
        {
          group: 'West',
          model: 'model-b',
          status: 'unknown',
          latency_ms: null,
          availability: null,
          last_probed_at: null,
          history: [],
        },
      ],
    },
  })
  renderPage()
  expect(await screen.findByText('Unknown')).toBeVisible()
  expect(screen.getAllByText('—').length).toBeGreaterThanOrEqual(3)
  expect(within(screen.getByRole('figure')).getByText('No Data')).toBeVisible()
})

it('requests the selected window and offers auto refresh controls', async () => {
  const get = vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, days: 7, data: [] },
  })
  renderPage()
  expect(
    await screen.findByText('No monitored groups configured')
  ).toBeInTheDocument()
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
  await waitFor(() => expect(get.mock.calls.length).toBeGreaterThan(before))
})

it('lists configured groups flat on the page', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      days: 7,
      monitored_groups: ['default', 'vip'],
      data: [
        {
          group: 'default',
          model: 'model-a',
          status: 'healthy',
          latency_ms: 10,
          availability: 100,
          last_probed_at: 1765800000,
          history: [],
        },
        {
          group: 'vip',
          model: 'model-b',
          status: 'degraded',
          latency_ms: 3200,
          availability: 100,
          last_probed_at: 1765800000,
          history: [],
        },
      ],
    },
  })
  renderPage()
  expect(await screen.findByRole('heading', { name: 'default' })).toBeVisible()
  expect(screen.getByRole('heading', { name: 'vip' })).toBeVisible()
  expect(screen.getByText('Slow')).toBeVisible()
  expect(
    screen.queryByRole('heading', { name: /Ungrouped/ })
  ).not.toBeInTheDocument()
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
  expect(
    await screen.findByText('No monitored groups configured')
  ).toBeInTheDocument()
})
