/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { afterEach, describe, expect, it } from 'vitest'

import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { SongsongLanding } from '../songsong-landing'
import { SongsongLandingHeader } from '../songsong-landing-header'

const queryClients: QueryClient[] = []

async function renderWithRouter(children: ReactNode) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  queryClient.setQueryData(STATUS_QUERY_KEY, {})
  queryClients.push(queryClient)
  const router = createRouter({
    routeTree: createRootRoute({ component: () => children }),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  await router.load()
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

afterEach(() => {
  queryClients.forEach((client) => client.clear())
  queryClients.length = 0
  document.body.style.overflow = ''
})

describe('songsong landing navigation', () => {
  it('directs signed-out primary actions to registration', async () => {
    await renderWithRouter(<SongsongLanding isAuthenticated={false} />)

    const actions = screen.getAllByRole('button', { name: 'Get Started' })
    expect(actions.length).toBeGreaterThan(0)
    actions.forEach((action) => {
      expect(action).toHaveAttribute('href', '/sign-up')
    })
  })

  it('directs authenticated primary actions to the dashboard', async () => {
    await renderWithRouter(<SongsongLanding isAuthenticated />)

    const actions = screen.getAllByRole('button', { name: 'Go to Dashboard' })
    expect(actions.length).toBeGreaterThan(0)
    actions.forEach((action) => {
      expect(action).toHaveAttribute('href', '/dashboard')
    })
  })

  it('provides valid targets for the landing page navigation', async () => {
    await renderWithRouter(<SongsongLanding isAuthenticated={false} />)

    expect(screen.getByRole('link', { name: 'Models' })).toHaveAttribute(
      'href',
      '/pricing'
    )
    for (const id of ['top', 'models', 'integration', 'services', 'about']) {
      expect(document.querySelector(`#${id}`)).not.toBeNull()
    }
  })

  it('switches the API request preview when a protocol is selected', async () => {
    const user = userEvent.setup()
    await renderWithRouter(<SongsongLanding isAuthenticated={false} />)

    const geminiTab = screen.getByRole('tab', { name: 'Gemini' })
    expect(geminiTab).toHaveAttribute('aria-selected', 'false')

    await user.click(geminiTab)

    expect(geminiTab).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByRole('tabpanel')).toHaveTextContent('"candidates"')
  })

  it('opens the mobile menu and closes it after selecting a section', async () => {
    const user = userEvent.setup()
    await renderWithRouter(<SongsongLandingHeader isAuthenticated={false} />)

    const toggle = screen.getByRole('button', {
      name: 'Toggle navigation menu',
    })
    const menu = document.querySelector('#ss-mobile-menu')
    expect(menu).not.toBeNull()
    expect(toggle).toHaveAttribute('aria-controls', 'ss-mobile-menu')
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(menu).toHaveAttribute('aria-hidden', 'true')

    await user.click(toggle)
    expect(toggle).toHaveAttribute('aria-expanded', 'true')
    expect(menu).toHaveAttribute('aria-hidden', 'false')
    expect(document.body.style.overflow).toBe('hidden')

    await user.click(
      within(menu as HTMLElement).getByRole('link', {
        name: /Core Features/,
      })
    )
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(menu).toHaveAttribute('aria-hidden', 'true')
    expect(document.body.style.overflow).toBe('')
  })
})
