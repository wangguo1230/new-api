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
import { beforeEach, describe, expect, it, vi } from 'vitest'

import type { AuthFormProps, SystemStatus } from '@/features/auth/types'

import { SignIn } from '..'

const mocks = vi.hoisted(() => ({
  status: { register_enabled: true } as SystemStatus,
  authForm: vi.fn(),
}))

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>()
  return {
    ...actual,
    useSearch: () => ({ redirect: '/dashboard/overview' }),
  }
})

vi.mock('@/hooks/use-status', () => ({
  useStatus: () => ({ status: mocks.status }),
}))

vi.mock('../components/user-auth-form', () => ({
  UserAuthForm: (props: AuthFormProps) => {
    mocks.authForm(props)
    return <form aria-label='Account credentials' />
  },
}))

async function renderSignIn() {
  const router = createRouter({
    routeTree: createRootRoute({ component: SignIn }),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  await router.load()
  render(<RouterProvider router={router} />)
}

describe('songsong sign-in layout', () => {
  beforeEach(() => {
    mocks.status = { register_enabled: true }
  })

  it('keeps the requested destination on the existing authentication form', async () => {
    await renderSignIn()

    expect(mocks.authForm).toHaveBeenCalledWith(
      expect.objectContaining({ redirectTo: '/dashboard/overview' })
    )
    expect(
      screen.getByRole('form', { name: 'Account credentials' })
    ).toBeVisible()
    expect(screen.getByRole('link', { name: 'Home' })).toHaveAttribute(
      'href',
      '/'
    )
  })

  it('offers registration when public registration is enabled', async () => {
    await renderSignIn()

    expect(screen.getByRole('link', { name: 'Sign up' })).toHaveAttribute(
      'href',
      '/sign-up'
    )
  })

  it('hides registration in self-use mode without changing the sign-in form', async () => {
    mocks.status = { self_use_mode_enabled: true }

    await renderSignIn()

    expect(screen.queryByRole('link', { name: 'Sign up' })).toBeNull()
    expect(
      screen.getByRole('form', { name: 'Account credentials' })
    ).toBeVisible()
  })
})
