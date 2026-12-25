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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { BellRing, Loader2, Send } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { IconTelegram } from '@/assets/brand-icons/icon-telegram'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { IconBadge } from '@/components/ui/icon-badge'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { PasswordInput } from '@/components/password-input'
import { Switch } from '@/components/ui/switch'
import {
  getUserProfile,
  sendUserTestNotify,
  updateUserSettings,
} from '@/features/profile/api'
import { parseUserSettings } from '@/features/profile/lib/format'
import { useStatus } from '@/hooks/use-status'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import { RATE_MONITOR_QUERY_KEY } from '../constants'

const PROFILE_QUERY_KEY = [...RATE_MONITOR_QUERY_KEY, 'profile'] as const

export function NotifyCard() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { status } = useStatus()
  const [notifyEnabled, setNotifyEnabled] = useState(false)
  const [telegramChatId, setTelegramChatId] = useState('')
  const [telegramBotToken, setTelegramBotToken] = useState('')

  const profileQuery = useQuery({
    queryKey: PROFILE_QUERY_KEY,
    retry: false,
    meta: { errorToast: false },
    queryFn: async () => requireServerSuccess(await getUserProfile()).data ?? null,
  })

  const userSetting = useMemo(
    () => parseUserSettings(profileQuery.data?.setting),
    [profileQuery.data?.setting]
  )

  useEffect(() => {
    setNotifyEnabled(userSetting.upstream_rate_change_notify_enabled ?? false)
    setTelegramChatId(userSetting.telegram_chat_id ?? '')
    setTelegramBotToken(userSetting.telegram_bot_token ?? '')
  }, [userSetting])

  const telegramAvailable =
    Boolean(status?.telegram_notify_enabled) ||
    Boolean(telegramBotToken.trim())
  const savedChatId = userSetting.telegram_chat_id?.trim() ?? ''

  const invalidateProfile = () => {
    void queryClient.invalidateQueries({ queryKey: PROFILE_QUERY_KEY })
  }

  const notifyMutation = useMutation({
    mutationFn: (checked: boolean) =>
      updateUserSettings({ upstream_rate_change_notify_enabled: checked }),
    onSuccess: (response, checked) => {
      if (!response.success) {
        setNotifyEnabled(!checked)
        handleServerError(response, t('Failed to update settings'))
        return
      }
      toast.success(t('Settings updated successfully'))
      invalidateProfile()
    },
    onError: (error, checked) => {
      setNotifyEnabled(!checked)
      handleServerError(error, t('Failed to update settings'))
    },
  })

  const telegramMutation = useMutation({
    mutationFn: () => {
      const chatId = telegramChatId.trim()
      if (chatId === '') {
        return Promise.reject(new Error(t('Telegram chat ID cannot be empty')))
      }
      return updateUserSettings({
        notify_type: 'telegram',
        telegram_chat_id: chatId,
        telegram_bot_token: telegramBotToken.trim(),
      })
    },
    onSuccess: (response) => {
      if (!response.success) {
        handleServerError(response, t('Failed to update settings'))
        return
      }
      toast.success(t('Settings updated successfully'))
      invalidateProfile()
    },
    onError: (error) => {
      handleServerError(error, t('Failed to update settings'))
    },
  })

  const testMutation = useMutation({
    mutationFn: () => sendUserTestNotify('telegram'),
    onSuccess: (response) => {
      if (response.success) {
        toast.success(t('Test notification sent'))
        return
      }
      handleServerError(response, t('Failed to send test notification'))
    },
    onError: (error) => {
      handleServerError(error, t('Failed to send test notification'))
    },
  })

  return (
    <Card size='sm'>
      <CardContent className='space-y-4 px-4'>
        <div className='flex flex-wrap items-start justify-between gap-3'>
          <div className='flex min-w-0 items-center gap-2.5'>
            <IconBadge tone='info'>
              <BellRing />
            </IconBadge>
            <div className='min-w-0'>
              <h2 className='text-sm font-medium'>{t('Notification settings')}</h2>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Receive an alert through your own notification method when an upstream group rate changes.'
                )}
              </p>
            </div>
          </div>
          <div className='flex items-center gap-2'>
            <Label htmlFor='rateChangeNotifyEnabled' className='text-xs'>
              {t('Receive upstream rate change alerts')}
            </Label>
            <Switch
              id='rateChangeNotifyEnabled'
              checked={notifyEnabled}
              disabled={notifyMutation.isPending}
              onCheckedChange={(checked) => {
                setNotifyEnabled(checked)
                notifyMutation.mutate(checked)
              }}
            />
          </div>
        </div>

        <div className='space-y-2'>
          <div className='flex items-center gap-1.5'>
            <IconTelegram className='size-4' />
            <span className='text-sm font-medium'>{t('Telegram')}</span>
          </div>

          {!telegramAvailable && (
            <p className='text-muted-foreground text-xs'>
              {t('Telegram bot is not configured by the administrator')}
            </p>
          )}

          <div className='space-y-1.5'>
            <Label htmlFor='rateMonitorTelegramBotToken'>
              {t('Telegram Bot Token')}
            </Label>
            <PasswordInput
              id='rateMonitorTelegramBotToken'
              autoComplete='new-password'
              value={telegramBotToken}
              onChange={(e) => setTelegramBotToken(e.target.value)}
              placeholder='123456789:AAH...'
            />
            <p className='text-muted-foreground text-xs'>
              {Boolean(status?.telegram_notify_enabled)
                ? t('Leave empty to use the site Telegram bot')
                : t('Create a bot with @BotFather and paste the bot token here')}
            </p>
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='rateMonitorTelegramChatId'>
              {t('Telegram Chat ID')}
            </Label>
            <Input
              id='rateMonitorTelegramChatId'
              value={telegramChatId}
              onChange={(e) => setTelegramChatId(e.target.value)}
              placeholder='123456789'
            />
            <p className='text-muted-foreground text-xs'>
              {t('The chat ID that receives notifications, e.g. 123456789 or @channel_name')}
            </p>
          </div>

          <div className='flex flex-wrap gap-2'>
            <Button
              type='button'
              variant='outline'
              size='sm'
              disabled={telegramMutation.isPending}
              onClick={() => telegramMutation.mutate()}
            >
              {telegramMutation.isPending && (
                <Loader2 className='size-3.5 animate-spin' />
              )}
              {t('Save Settings')}
            </Button>
            <Button
              type='button'
              variant='outline'
              size='sm'
              disabled={testMutation.isPending || savedChatId === ''}
              onClick={() => testMutation.mutate()}
            >
              {testMutation.isPending ? (
                <Loader2 className='size-3.5 animate-spin' />
              ) : (
                <Send className='size-3.5' />
              )}
              {t('Send Test Notification')}
            </Button>
          </div>
        </div>
      </CardContent>
    </Card>
  )
}
