import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import { createElement } from 'react'
import { expect, it, vi } from 'vitest'

import { SidebarInset } from '@/components/ui/sidebar'
import { api } from '@/lib/api'
import { Route as ConsoleRoute } from '@/routes/_authenticated/dashboard/channel-status'
import { Route as PublicRoute } from '@/routes/channel-status'

vi.mock('@/components/layout/components/public-header', () => ({
  PublicHeader: () => createElement('nav', { 'aria-label': 'Public' }),
}))

it.each([
  ['public', PublicRoute, true],
  ['console', ConsoleRoute, false],
] as const)(
  'the %s route displays channel status with the correct navigation',
  async (_, route, hasPublicHeader) => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: { success: true, data: [] },
    })
    const Page = route.options.component
    if (!Page) throw new Error('Missing channel status page')
    const page = createElement(Page)
    render(
      createElement(
        QueryClientProvider,
        { client: new QueryClient() },
        hasPublicHeader ? page : createElement(SidebarInset, null, page)
      )
    )
    const main = screen.getByRole('main')
    expect(
      await within(main).findByText('No monitored groups configured')
    ).toBeVisible()
    expect(Boolean(screen.queryByRole('navigation', { name: 'Public' }))).toBe(
      hasPublicHeader
    )
  }
)
