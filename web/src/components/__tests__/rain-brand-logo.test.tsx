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
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test } from 'vitest'

import { ThemeProvider } from '@/context/theme-provider'

import { RainBrandLogo } from '../rain-brand-logo'

afterEach(() => {
  cleanup()
  window.localStorage.clear()
})

test('renders official flat 2D light and dark RainAI lockups according to active theme', () => {
  const { unmount } = render(
    <ThemeProvider defaultTheme='light'>
      <RainBrandLogo variant='horizontal' siteName='Rain AI' />
    </ThemeProvider>
  )
  expect(screen.getByRole('img', { name: 'Rain AI' })).toHaveAttribute(
    'src',
    '/rainai-horiz-light.png'
  )
  unmount()

  render(
    <ThemeProvider defaultTheme='dark'>
      <RainBrandLogo variant='stacked' siteName='RainAI' />
    </ThemeProvider>
  )
  expect(screen.getByRole('img', { name: 'RainAI' })).toHaveAttribute(
    'src',
    '/rainai-stacked-dark.png'
  )
})

test('recovers cleanly to the official RainAI lockup when a remote custom logo fails to load', () => {
  render(
    <ThemeProvider defaultTheme='light'>
      <RainBrandLogo
        variant='horizontal'
        logoSrc='https://invalid.example.com/broken-logo.png'
        siteName='Rain AI'
      />
    </ThemeProvider>
  )

  const img = screen.getByRole('img', { name: 'Rain AI' })
  expect(img).toHaveAttribute(
    'src',
    'https://invalid.example.com/broken-logo.png'
  )

  fireEvent.error(img)

  expect(screen.getByRole('img', { name: 'Rain AI' })).toHaveAttribute(
    'src',
    '/rainai-horiz-light.png'
  )
})
