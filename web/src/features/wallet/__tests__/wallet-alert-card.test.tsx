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
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import en from '@/i18n/locales/en.json'
import { api } from '@/lib/api'

import { WalletAlertCard } from '../components/wallet-alert-card'
import type { UserWalletData } from '../types'

const i18n = createInstance()

const baseUser: UserWalletData = {
  id: 1,
  username: 'alice',
  quota: 500000,
  used_quota: 0,
  request_count: 0,
  aff_quota: 0,
  aff_history_quota: 0,
  aff_count: 0,
  group: 'default',
}

beforeEach(async () => {
  await i18n.use(initReactI18next).init({
    lng: 'en',
    fallbackLng: false,
    nsSeparator: false,
    resources: { en },
    interpolation: { escapeValue: false },
  })
})

afterEach(() => vi.restoreAllMocks())

it('saves a Telegram wallet alert with the warning amount and bound account', async () => {
  const setting = JSON.stringify({
    notify_type: 'telegram',
    quota_warning_enabled: true,
    quota_warning_threshold: 500000,
    telegram_chat_id: '-1001',
    telegram_username: 'alice_tg',
  })
  const onSaved = vi.fn()
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: { ...baseUser, setting } },
  })
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })

  render(
    <I18nextProvider i18n={i18n}>
      <WalletAlertCard
        user={{ ...baseUser, setting }}
        quotaRemindEnabled
        quotaRemindThreshold={1000}
        telegramNotifyEnabled
        telegramNotifyBotName='songsong_bot'
        onSaved={onSaved}
      />
    </I18nextProvider>
  )

  expect(screen.getByLabelText(/Warning amount/)).toHaveValue(1)
  expect(screen.queryByLabelText('Telegram Chat ID')).toBeNull()
  expect(screen.getByText('Bound Telegram account @alice_tg')).toBeVisible()
  expect(
    screen.getByText('Messages are sent via the site Telegram bot @songsong_bot')
  ).toBeVisible()
  expect(
    screen.getByRole('button', { name: 'Send Test Notification' })
  ).toBeVisible()
  expect(screen.getByRole('button', { name: 'Unbind' })).toBeVisible()

  fireEvent.change(screen.getByLabelText(/Warning amount/), {
    target: { value: '2.5' },
  })
  fireEvent.click(screen.getByRole('button', { name: 'Save Settings' }))

  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  const body = structuredClone(put.mock.calls[0][1])
  expect(body).toMatchObject({
    notify_type: 'telegram',
    quota_warning_enabled: true,
    quota_warning_threshold: 1250000,
    telegram_chat_id: '-1001',
    notification_email: '',
  })
  await waitFor(() => expect(onSaved).toHaveBeenCalled())
})

it('shows the one-click bind button when Telegram is not bound yet', async () => {
  const setting = JSON.stringify({
    notify_type: 'telegram',
    quota_warning_enabled: true,
    quota_warning_threshold: 0,
  })
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: { ...baseUser, setting } },
  })
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      data: { bind_url: 'https://t.me/songsong_bot?start=abc', expires_in: 600 },
    },
  })
  const open = vi.spyOn(window, 'open').mockImplementation(() => null)

  render(
    <I18nextProvider i18n={i18n}>
      <WalletAlertCard
        user={{ ...baseUser, setting }}
        quotaRemindEnabled
        quotaRemindThreshold={1000}
        telegramNotifyEnabled
        telegramNotifyBotName='songsong_bot'
        onSaved={vi.fn()}
      />
    </I18nextProvider>
  )

  expect(screen.queryByLabelText('Telegram Chat ID')).toBeNull()
  fireEvent.click(
    screen.getByRole('button', { name: 'Bind Telegram Account' })
  )

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith('/api/user/telegram/bind')
  )
  await waitFor(() =>
    expect(open).toHaveBeenCalledWith(
      'https://t.me/songsong_bot?start=abc',
      '_blank',
      'noopener,noreferrer'
    )
  )
})

it('saves an email wallet alert with a custom notification email', async () => {
  const setting = JSON.stringify({
    notify_type: 'email',
    quota_warning_enabled: true,
    quota_warning_threshold: 0,
    notification_email: '',
  })
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: { ...baseUser, setting } },
  })
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })

  render(
    <I18nextProvider i18n={i18n}>
      <WalletAlertCard
        user={{ ...baseUser, setting }}
        quotaRemindEnabled
        quotaRemindThreshold={1000}
        telegramNotifyEnabled={false}
        telegramNotifyBotName=''
        onSaved={vi.fn()}
      />
    </I18nextProvider>
  )

  fireEvent.change(screen.getByLabelText('Notification Email'), {
    target: { value: 'alerts@example.com' },
  })
  fireEvent.click(screen.getByRole('button', { name: 'Save Settings' }))

  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  const body = structuredClone(put.mock.calls[0][1])
  expect(body).toMatchObject({
    notify_type: 'email',
    quota_warning_enabled: true,
    quota_warning_threshold: 0,
    notification_email: 'alerts@example.com',
    telegram_chat_id: '',
  })
})
