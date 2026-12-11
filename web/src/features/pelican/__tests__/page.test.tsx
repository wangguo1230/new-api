import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { createElement } from 'react'
import { expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { Route } from '@/routes/_authenticated/pelican'

it('shows the empty artwork wall when no channel is enabled', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: [] },
  })
  const Page = Route.options.component
  if (!Page) throw new Error('Missing pelican page')
  render(
    createElement(
      QueryClientProvider,
      { client: new QueryClient() },
      createElement(Page)
    )
  )
  expect(
    await screen.findByText('No channel is showing artwork yet')
  ).toBeVisible()
})
