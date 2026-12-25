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
  BellRing,
  CircleCheck,
  Loader2,
  Mail,
  Send,
} from 'lucide-react'
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { IconTelegram } from '@/assets/brand-icons/icon-telegram'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { IconBadge } from '@/components/ui/icon-badge'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { PasswordInput } from '@/components/password-input'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import {
  sendUserTestNotify,
  updateUserSettings,
} from '@/features/profile/api'
import { parseUserSettings } from '@/features/profile/lib/format'
import { getCurrencyDisplay, getCurrencyLabel } from '@/lib/currency'
import {
  formatQuota,
  parseQuotaFromDollars,
  quotaUnitsToDollars,
} from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { getServerErrorStatus } from '@/lib/server-error-message'

import type { UserWalletData } from '../types'

type AlertMethod = 'telegram' | 'email'

/** The server allows one test message per minute; the button waits as long. */
const TEST_NOTIFY_COOLDOWN_SECONDS = 60

interface WalletAlertCardProps {
  user: UserWalletData | null
  loading?: boolean
  quotaRemindEnabled: boolean
  quotaRemindThreshold: number
  telegramNotifyEnabled: boolean
  telegramNotifyBotName: string
  onSaved: () => void | Promise<void>
}

export function WalletAlertCard(props: WalletAlertCardProps) {
  const { t } = useTranslation()
  const userSetting = useMemo(
    () => parseUserSettings(props.user?.setting),
    [props.user?.setting]
  )
  const [enabled, setEnabled] = useState(true)
  const [method, setMethod] = useState<AlertMethod>('email')
  const [thresholdInput, setThresholdInput] = useState('')
  const [notificationEmail, setNotificationEmail] = useState('')
  const [telegramChatId, setTelegramChatId] = useState('')
  const [telegramBotToken, setTelegramBotToken] = useState('')
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState(false)
  const [testCooldown, setTestCooldown] = useState(0)
  const cooldownTimerRef = useRef<number | null>(null)

  const stopCooldown = () => {
    if (cooldownTimerRef.current !== null) {
      window.clearInterval(cooldownTimerRef.current)
      cooldownTimerRef.current = null
    }
  }

  useEffect(() => {
    setEnabled(userSetting.quota_warning_enabled ?? true)
    setMethod(userSetting.notify_type === 'telegram' ? 'telegram' : 'email')
    setThresholdInput(
      userSetting.quota_warning_threshold
        ? String(quotaUnitsToDollars(userSetting.quota_warning_threshold))
        : ''
    )
    setNotificationEmail(userSetting.notification_email ?? '')
    setTelegramChatId(userSetting.telegram_chat_id ?? '')
    setTelegramBotToken(userSetting.telegram_bot_token ?? '')
  }, [userSetting])

  useEffect(() => {
    if (testCooldown === 0) {
      stopCooldown()
    }
  }, [testCooldown])

  useEffect(() => {
    return () => stopCooldown()
  }, [])

  if (props.loading) {
    return (
      <Card data-card-hover='false' className='bg-muted/20 py-0'>
        <CardContent className='space-y-3 p-3 sm:p-4'>
          <div className='flex items-center gap-2.5'>
            <Skeleton className='size-8 rounded-lg' />
            <div className='space-y-1.5'>
              <Skeleton className='h-4 w-28' />
              <Skeleton className='h-3 w-56' />
            </div>
          </div>
          <Skeleton className='h-9 w-full rounded-lg' />
        </CardContent>
      </Card>
    )
  }

  const tokensOnly = getCurrencyDisplay().meta.kind === 'tokens'
  const hasOwnBotToken = Boolean(telegramBotToken.trim())
  const telegramAvailable = props.telegramNotifyEnabled || hasOwnBotToken
  const botHandle = props.telegramNotifyBotName.trim().replace(/^@/, '')
  let botHint = t('Telegram bot is not configured by the administrator')
  if (telegramAvailable) {
    botHint = botHandle
      ? t('Messages are sent via the site Telegram bot @{{bot}}', {
          bot: botHandle,
        })
      : t('Messages are sent via the site Telegram bot')
  }

  // The saved settings decide where a test message goes, so the echo below
  // shows the address that is really bound, not what is typed but not saved.
  const savedEmail = userSetting.notification_email?.trim() ?? ''
  const accountEmail = props.user?.email?.trim() ?? ''
  const effectiveEmail = savedEmail || accountEmail
  let emailStatus: ReactNode = (
    <p className='text-muted-foreground text-xs'>
      {t('No notification email is bound yet')}
    </p>
  )
  if (savedEmail) {
    emailStatus = (
      <p className='flex items-center gap-1.5 text-sm font-medium text-emerald-600 dark:text-emerald-400'>
        <CircleCheck className='h-4 w-4' />
        <span>
          {t('Notification email bound successfully: {{email}}', {
            email: savedEmail,
          })}
        </span>
      </p>
    )
  } else if (accountEmail) {
    emailStatus = (
      <p className='text-muted-foreground flex items-center gap-1.5 text-xs'>
        <CircleCheck className='h-4 w-4 text-emerald-600' />
        <span>
          {t('Notifications will be sent to your account email: {{email}}', {
            email: accountEmail,
          })}
        </span>
      </p>
    )
  }

  const startTestCooldown = () => {
    stopCooldown()
    setTestCooldown(TEST_NOTIFY_COOLDOWN_SECONDS)
    cooldownTimerRef.current = window.setInterval(() => {
      setTestCooldown((remaining) => Math.max(remaining - 1, 0))
    }, 1000)
  }

  const handleTestNotify = async (notifyMethod: AlertMethod) => {
    if (testing || testCooldown > 0) return
    setTesting(true)
    startTestCooldown()
    try {
      const response = await sendUserTestNotify(notifyMethod)
      if (response.success) {
        toast.success(t('Test notification sent'))
      } else {
        handleServerError(response, t('Failed to send test notification'))
      }
    } catch (error) {
      if (getServerErrorStatus(error) === 429) {
        toast.error(
          t('You can only send a test notification once per minute')
        )
        return
      }
      handleServerError(error, t('Failed to send test notification'))
    } finally {
      setTesting(false)
    }
  }

  const handleSave = async () => {
    const thresholdValue = thresholdInput.trim() === '' ? 0 : Number(thresholdInput)
    if (!Number.isFinite(thresholdValue) || thresholdValue < 0) {
      toast.error(t('Reminder threshold cannot be negative'))
      return
    }
    const chatId = telegramChatId.trim()
    const botToken = telegramBotToken.trim()
    if (method === 'telegram') {
      if (chatId === '') {
        toast.error(t('Telegram chat ID cannot be empty'))
        return
      }
      if (!telegramAvailable) {
        toast.error(t('Telegram bot is not configured by the administrator'))
        return
      }
    }
    const email = notificationEmail.trim()
    if (method === 'email' && email !== '' && !email.includes('@')) {
      toast.error(t('Invalid email address'))
      return
    }

    try {
      setSaving(true)
      const response = await updateUserSettings({
        notify_type: method,
        quota_warning_enabled: enabled,
        quota_warning_threshold:
          thresholdValue === 0 ? 0 : parseQuotaFromDollars(thresholdValue),
        notification_email: method === 'email' ? email : '',
        telegram_chat_id: method === 'telegram' ? chatId : '',
        telegram_bot_token: method === 'telegram' ? botToken : '',
      })
      if (response.success) {
        toast.success(t('Settings updated successfully'))
        await props.onSaved()
      } else {
        handleServerError(response, t('Failed to update settings'))
      }
    } catch (error) {
      handleServerError(error, t('Failed to update settings'))
    } finally {
      setSaving(false)
    }
  }

  let testButtonLabel = t('Send Test Notification')
  if (testing) {
    testButtonLabel = t('Sending...')
  } else if (testCooldown > 0) {
    testButtonLabel = t('Send again in {{seconds}}s', { seconds: testCooldown })
  }

  const testButton = (
    <Button
      type='button'
      variant='outline'
      size='sm'
      className='h-8'
      onClick={() => handleTestNotify(method)}
      disabled={
        testing || testCooldown > 0 || (method === 'email' && !effectiveEmail)
      }
    >
      {testing ? (
        <Loader2 className='mr-1.5 h-3.5 w-3.5 animate-spin' />
      ) : (
        <Send className='mr-1.5 h-3.5 w-3.5' />
      )}
      {testButtonLabel}
    </Button>
  )

  return (
    <Card data-card-hover='false' className='bg-muted/20 py-0'>
      <CardContent className='space-y-4 p-3 sm:p-4'>
        <div className='flex flex-wrap items-start justify-between gap-3'>
          <div className='flex min-w-0 items-center gap-2.5'>
            <IconBadge tone='warning'>
              <BellRing />
            </IconBadge>
            <div className='min-w-0'>
              <h3 className='text-sm font-semibold'>{t('Wallet Alert')}</h3>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Get notified when your balance drops below the warning amount'
                )}
              </p>
            </div>
          </div>
          <div className='flex items-center gap-2'>
            <Label htmlFor='walletAlertEnabled' className='text-xs'>
              {t('Low balance reminder')}
            </Label>
            <Switch
              id='walletAlertEnabled'
              checked={enabled}
              onCheckedChange={setEnabled}
            />
          </div>
        </div>

        {!props.quotaRemindEnabled && (
          <p className='text-muted-foreground text-xs'>
            {t('Low balance reminders are disabled by the site administrator')}
          </p>
        )}

        {enabled && (
          <div className='grid gap-3 sm:grid-cols-2 lg:grid-cols-3'>
            <div className='space-y-1.5'>
              <Label htmlFor='walletAlertThreshold'>
                {t('Warning amount')} ({getCurrencyLabel()})
              </Label>
              <Input
                id='walletAlertThreshold'
                type='number'
                className='bg-background h-9'
                min={0}
                step={tokensOnly ? 1 : 0.000001}
                value={thresholdInput}
                onChange={(event) => setThresholdInput(event.target.value)}
                placeholder={String(
                  quotaUnitsToDollars(props.quotaRemindThreshold)
                )}
              />
              <p className='text-muted-foreground text-xs'>
                {t('Leave empty to use the site default ({{amount}})', {
                  amount: formatQuota(props.quotaRemindThreshold),
                })}
              </p>
            </div>

            <div className='space-y-1.5'>
              <Label>{t('Notification Method')}</Label>
              <ToggleGroup
                value={[method]}
                onValueChange={(value) => {
                  const next = value.find((item) => item !== method)
                  if (next) setMethod(next as AlertMethod)
                }}
                aria-label={t('Notification Method')}
                variant='outline'
                size='default'
                spacing={2}
                className='grid w-full grid-cols-2 gap-2'
              >
                <ToggleGroupItem value='telegram' className='gap-1.5'>
                  <IconTelegram className='h-4 w-4' />
                  <span>{t('Telegram')}</span>
                </ToggleGroupItem>
                <ToggleGroupItem value='email' className='gap-1.5'>
                  <Mail className='h-4 w-4' />
                  <span>{t('Email')}</span>
                </ToggleGroupItem>
              </ToggleGroup>
            </div>

            {method === 'telegram' ? (
              <div className='space-y-1.5'>
                <Label htmlFor='walletAlertTelegramBotToken'>
                  {t('Telegram Bot Token')}
                </Label>
                <PasswordInput
                  id='walletAlertTelegramBotToken'
                  autoComplete='new-password'
                  value={telegramBotToken}
                  onChange={(e) => setTelegramBotToken(e.target.value)}
                  placeholder='123456789:AAH...'
                />
                <p className='text-muted-foreground text-xs'>
                  {props.telegramNotifyEnabled
                    ? t('Leave empty to use the site Telegram bot')
                    : t('Create a bot with @BotFather and paste the bot token here')}
                </p>
                <Label htmlFor='walletAlertTelegramChatId' className='pt-1'>
                  {t('Telegram Chat ID')}
                </Label>
                <Input
                  id='walletAlertTelegramChatId'
                  className='bg-background h-9'
                  value={telegramChatId}
                  onChange={(e) => setTelegramChatId(e.target.value)}
                  placeholder='123456789'
                />
                <p className='text-muted-foreground text-xs'>
                  {t('The chat ID that receives notifications, e.g. 123456789 or @channel_name')}
                </p>
                <p className='text-muted-foreground text-xs'>{botHint}</p>
                {testButton}
              </div>
            ) : (
              <div className='space-y-1.5'>
                <Label htmlFor='walletAlertEmail'>
                  {t('Notification Email')}
                </Label>
                <Input
                  id='walletAlertEmail'
                  type='email'
                  className='bg-background h-9'
                  value={notificationEmail}
                  onChange={(event) => setNotificationEmail(event.target.value)}
                  placeholder={t('Leave empty to use account email')}
                />
                {emailStatus}
                {testButton}
              </div>
            )}
          </div>
        )}

        <div className='flex justify-end'>
          <Button
            onClick={handleSave}
            disabled={saving}
            size='sm'
            className='h-9 px-3'
          >
            {saving && <Loader2 className='mr-2 h-4 w-4 animate-spin' />}
            {saving ? t('Saving...') : t('Save Settings')}
          </Button>
        </div>
      </CardContent>
    </Card>
  )
}
