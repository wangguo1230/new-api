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
import { toast } from 'sonner'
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

it('saves a Telegram wallet alert with the warning amount and chat ID', async () => {
  const setting = JSON.stringify({
    notify_type: 'telegram',
    quota_warning_enabled: true,
    quota_warning_threshold: 500000,
    telegram_bot_token: '123456:ABC-DEF',
    telegram_chat_id: '-1001',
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
  expect(screen.getByLabelText('Telegram Chat ID')).toHaveValue('-1001')
  expect(
    screen.getByText('Messages are sent via the site Telegram bot @songsong_bot')
  ).toBeVisible()
  expect(
    screen.getByRole('button', { name: 'Send Test Notification' })
  ).toBeVisible()

  fireEvent.change(screen.getByLabelText(/Warning amount/), {
    target: { value: '2.5' },
  })
  fireEvent.change(screen.getByLabelText('Telegram Chat ID'), {
    target: { value: '-2002' },
  })
  fireEvent.click(screen.getByRole('button', { name: 'Save Settings' }))

  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  const body = structuredClone(put.mock.calls[0][1])
  expect(body).toMatchObject({
    notify_type: 'telegram',
    quota_warning_enabled: true,
    quota_warning_threshold: 1250000,
    telegram_bot_token: '123456:ABC-DEF',
    telegram_chat_id: '-2002',
    notification_email: '',
  })
  await waitFor(() => expect(onSaved).toHaveBeenCalled())
})

it('rejects saving a Telegram wallet alert without a chat ID', async () => {
  const setting = JSON.stringify({
    notify_type: 'telegram',
    quota_warning_enabled: true,
    quota_warning_threshold: 0,
  })
  const toastError = vi
    .spyOn(toast, 'error')
    .mockImplementation(() => 'toast-id')
  const put = vi.spyOn(api, 'put')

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

  fireEvent.click(screen.getByRole('button', { name: 'Save Settings' }))

  await waitFor(() =>
    expect(toastError).toHaveBeenCalledWith('Telegram chat ID cannot be empty')
  )
  expect(put).not.toHaveBeenCalled()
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

it('echoes the bound notification email and sends one test message per minute', async () => {
  const setting = JSON.stringify({
    notify_type: 'email',
    quota_warning_enabled: true,
    quota_warning_threshold: 0,
    notification_email: 'alerts@example.com',
  })
  const post = vi
    .spyOn(api, 'post')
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

  expect(
    screen.getByText(
      'Notification email bound successfully: alerts@example.com'
    )
  ).toBeVisible()

  fireEvent.click(screen.getByRole('button', { name: 'Send Test Notification' }))

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith('/api/user/notify/test', {
      notify_type: 'email',
    })
  )
  const cooldownButton = await screen.findByRole('button', {
    name: /Send again in \d+s/,
  })
  expect(cooldownButton).toBeDisabled()
  fireEvent.click(cooldownButton)
  expect(post).toHaveBeenCalledTimes(1)
})

it('sends one Telegram test message per minute after the chat ID is saved', async () => {
  const setting = JSON.stringify({
    notify_type: 'telegram',
    quota_warning_enabled: true,
    quota_warning_threshold: 0,
    telegram_bot_token: '123456:ABC-DEF',
    telegram_chat_id: '-1001',
  })
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValue({ data: { success: true } })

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

  expect(screen.getByLabelText('Telegram Chat ID')).toHaveValue('-1001')

  fireEvent.click(screen.getByRole('button', { name: 'Send Test Notification' }))

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith('/api/user/notify/test', {
      notify_type: 'telegram',
    })
  )
  const cooldownButton = await screen.findByRole('button', {
    name: /Send again in \d+s/,
  })
  expect(cooldownButton).toBeDisabled()
  fireEvent.click(cooldownButton)
  expect(post).toHaveBeenCalledTimes(1)
})

it('shows the account email when no notification email is saved', () => {
  const setting = JSON.stringify({
    notify_type: 'email',
    quota_warning_enabled: true,
    quota_warning_threshold: 0,
  })

  render(
    <I18nextProvider i18n={i18n}>
      <WalletAlertCard
        user={{ ...baseUser, email: 'me@example.com', setting }}
        quotaRemindEnabled
        quotaRemindThreshold={1000}
        telegramNotifyEnabled={false}
        telegramNotifyBotName=''
        onSaved={vi.fn()}
      />
    </I18nextProvider>
  )

  expect(
    screen.getByText(
      'Notifications will be sent to your account email: me@example.com'
    )
  ).toBeVisible()
  expect(
    screen.getByRole('button', { name: 'Send Test Notification' })
  ).toBeEnabled()
})

it('reports the one-per-minute limit when the server rejects a test message', async () => {
  const setting = JSON.stringify({
    notify_type: 'email',
    quota_warning_enabled: true,
    quota_warning_threshold: 0,
    notification_email: 'alerts@example.com',
  })
  vi.spyOn(api, 'post').mockRejectedValue({ response: { status: 429 } })
  const toastError = vi
    .spyOn(toast, 'error')
    .mockImplementation(() => 'toast-id')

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

  fireEvent.click(screen.getByRole('button', { name: 'Send Test Notification' }))

  await waitFor(() =>
    expect(toastError).toHaveBeenCalledWith(
      'You can only send a test notification once per minute'
    )
  )
})
