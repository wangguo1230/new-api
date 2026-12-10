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
import { act, cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'

import { HeroTerminalDemo } from '../hero-terminal-demo'

afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

test('displays full gateway base URL in request block and switches protocol tabs', () => {
  vi.useFakeTimers()
  render(<HeroTerminalDemo baseUrl='https://smartrainai.xyz' />)

  expect(screen.getByText('/v1/chat/completions')).toBeInTheDocument()
  expect(
    screen.getByText('"https://smartrainai.xyz/v1/chat/completions"')
  ).toBeInTheDocument()

  act(() => {
    screen.getByRole('button', { name: 'Claude' }).click()
    vi.advanceTimersByTime(250)
  })

  expect(screen.getByText('/v1/messages')).toBeInTheDocument()
  expect(
    screen.getByText('"https://smartrainai.xyz/v1/messages"')
  ).toBeInTheDocument()
})
