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
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { toast } from 'sonner'
import { afterEach, beforeAll, expect, it, vi } from 'vitest'

import en from '@/i18n/locales/en.json'
import { api } from '@/lib/api'

import { SettingsCard } from '../components/settings-card'
import { parseChannelMinChange } from '../lib/format'
import type { RateMonitorSettings } from '../types'

const i18n = createInstance()

const settings: RateMonitorSettings = {
  enabled: true,
  interval_minutes: 10,
  window_days: 7,
  channels: [
    {
      channel_id: 126,
      channel_name: 'Alpha',
      platform: 'sub2api',
      base_url: 'https://alpha.example',
      account: 'alpha@example.com',
      enabled: true,
      min_change_percent: 2,
      has_credential: true,
      status: 'ok',
      last_success_at: null,
      last_error: '',
    },
    {
      channel_id: 127,
      channel_name: 'Beta',
      platform: 'new-api',
      base_url: 'https://beta.example',
      account: 'beta@example.com',
      enabled: true,
      min_change_percent: 10,
      has_credential: true,
      status: 'ok',
      last_success_at: null,
      last_error: '',
    },
  ],
  alert: { enabled: true, cooldown_minutes: 60 },
}

beforeAll(async () => {
  await i18n.use(initReactI18next).init({
    lng: 'en',
    fallbackLng: false,
    nsSeparator: false,
    resources: { en },
    interpolation: { escapeValue: false },
  })
})

afterEach(() => vi.restoreAllMocks())

function renderCard() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  return render(
    <QueryClientProvider client={queryClient}>
      <I18nextProvider i18n={i18n}>
        <SettingsCard
          settings={settings}
          channelOptions={[
            {
              channel_id: 126,
              channel_name: 'Alpha',
              base_url: 'https://alpha.example',
            },
            {
              channel_id: 127,
              channel_name: 'Beta',
              base_url: 'https://beta.example',
            },
          ]}
        />
      </I18nextProvider>
    </QueryClientProvider>
  )
}

it('parses a per-channel minimum change with empty as zero and rejects negatives', () => {
  expect(parseChannelMinChange('')).toBe(0)
  expect(parseChannelMinChange(' 2.5 ')).toBe(2.5)
  expect(parseChannelMinChange('-1')).toBeNull()
  expect(parseChannelMinChange('abc')).toBeNull()
})

it('edits the minimum change per channel and saves it without a global value', async () => {
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true, data: null } })

  renderCard()

  const alphaInput = screen.getByLabelText('Minimum change (%) - Alpha')
  const betaInput = screen.getByLabelText('Minimum change (%) - Beta')
  expect(screen.getAllByLabelText(/^Minimum change \(%\)/)).toHaveLength(2)
  expect(alphaInput).toHaveValue(2)
  expect(betaInput).toHaveValue(10)

  fireEvent.change(alphaInput, { target: { value: '5.5' } })
  fireEvent.click(screen.getByRole('button', { name: 'Save' }))

  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  const payload = put.mock.calls[0][1] as {
    channels: Array<Record<string, unknown>>
    alert: Record<string, unknown>
  }
  expect(payload.channels[0]).toMatchObject({
    channel_id: 126,
    min_change_percent: 5.5,
  })
  expect(payload.channels[1]).toMatchObject({
    channel_id: 127,
    min_change_percent: 10,
  })
  expect(payload.alert).not.toHaveProperty('min_change_percent')
})

it('blocks saving when a channel minimum change is negative', async () => {
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true, data: null } })
  const errorToast = vi.spyOn(toast, 'error').mockImplementation(() => '')

  renderCard()

  const betaInput = screen.getByLabelText('Minimum change (%) - Beta')
  fireEvent.change(betaInput, { target: { value: '-2' } })
  expect(betaInput).toHaveAttribute('aria-invalid', 'true')

  fireEvent.click(screen.getByRole('button', { name: 'Save' }))
  await waitFor(() => expect(errorToast).toHaveBeenCalled())
  expect(put).not.toHaveBeenCalled()
})
