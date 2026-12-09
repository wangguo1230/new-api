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
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { SignUp } from '..'

vi.mock('@/hooks/use-status', () => ({
  useStatus: () => ({ status: {} }),
}))

vi.mock('../components/sign-up-form', () => ({
  SignUpForm: () => <form aria-label='Account registration' />,
}))

async function renderSignUp() {
  const router = createRouter({
    routeTree: createRootRoute({ component: SignUp }),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  await router.load()
  render(<RouterProvider router={router} />)
}

describe('songsong sign-up layout', () => {
  it('keeps the registration form and existing account navigation visible', async () => {
    await renderSignUp()

    expect(
      screen.getByRole('form', { name: 'Account registration' })
    ).toBeVisible()
    expect(
      screen.getByRole('heading', { name: 'Create an account', level: 2 })
    ).toBeVisible()
    expect(screen.getByRole('link', { name: 'Sign in' })).toHaveAttribute(
      'href',
      '/sign-in'
    )
  })

  it('provides branded and text links back to the homepage', async () => {
    await renderSignUp()

    expect(screen.getByRole('link', { name: 'songsong 松松' })).toHaveAttribute(
      'href',
      '/'
    )
    expect(screen.getByRole('link', { name: 'Home' })).toHaveAttribute(
      'href',
      '/'
    )
  })
})
