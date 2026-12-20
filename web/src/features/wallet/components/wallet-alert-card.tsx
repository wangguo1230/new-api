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
import { BellRing, Link2, Loader2, Mail, Send, Unlink } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { IconTelegram } from '@/assets/brand-icons/icon-telegram'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { IconBadge } from '@/components/ui/icon-badge'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import {
  createTelegramNotifyBindLink,
  getTelegramNotifyBindStatus,
  sendTelegramTestNotify,
  unbindTelegramNotify,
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

import type { UserWalletData } from '../types'

type AlertMethod = 'telegram' | 'email'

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
  const [saving, setSaving] = useState(false)
  const [binding, setBinding] = useState(false)
  const [unbinding, setUnbinding] = useState(false)
  const [testing, setTesting] = useState(false)
  const pollTimerRef = useRef<number | null>(null)
  const pollInFlightRef = useRef(false)
  const mountedRef = useRef(true)

  const stopPolling = () => {
    if (pollTimerRef.current !== null) {
      window.clearInterval(pollTimerRef.current)
      pollTimerRef.current = null
    }
  }

  useEffect(() => {
    mountedRef.current = true
    return () => {
      mountedRef.current = false
      stopPolling()
    }
  }, [])

  useEffect(() => {
    setEnabled(userSetting.quota_warning_enabled ?? true)
    setMethod(userSetting.notify_type === 'telegram' ? 'telegram' : 'email')
    setThresholdInput(
      userSetting.quota_warning_threshold
        ? String(quotaUnitsToDollars(userSetting.quota_warning_threshold))
        : ''
    )
    setNotificationEmail(userSetting.notification_email ?? '')
  }, [userSetting])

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
  const hasOwnBotToken = Boolean(userSetting.telegram_bot_token?.trim())
  const telegramAvailable = props.telegramNotifyEnabled || hasOwnBotToken
  const telegramBound = Boolean(userSetting.telegram_chat_id?.trim())
  const telegramUsername = userSetting.telegram_username?.trim() ?? ''
  const botHandle = props.telegramNotifyBotName.trim().replace(/^@/, '')
  let botHint = t('Telegram bot is not configured by the administrator')
  if (telegramAvailable) {
    botHint = botHandle
      ? t('Messages are sent via the site Telegram bot @{{bot}}', {
          bot: botHandle,
        })
      : t('Messages are sent via the site Telegram bot')
  }

  const handleBind = async () => {
    if (binding) return
    setBinding(true)
    try {
      const response = await createTelegramNotifyBindLink()
      const bindUrl = response.data?.bind_url
      if (!response.success || !bindUrl) {
        handleServerError(response, t('Failed to start Telegram binding'))
        setBinding(false)
        return
      }
      window.open(bindUrl, '_blank', 'noopener,noreferrer')
      const deadline =
        Date.now() + (response.data?.expires_in ?? 600) * 1000
      stopPolling()
      pollTimerRef.current = window.setInterval(async () => {
        if (pollInFlightRef.current) return
        if (Date.now() > deadline) {
          stopPolling()
          if (mountedRef.current) {
            setBinding(false)
            toast.error(t('Telegram binding timed out, please try again'))
          }
          return
        }
        pollInFlightRef.current = true
        try {
          const status = await getTelegramNotifyBindStatus()
          if (status.success && status.data?.bound) {
            stopPolling()
            if (mountedRef.current) {
              setBinding(false)
              toast.success(t('Telegram account bound successfully'))
            }
            await props.onSaved()
          }
        } catch {
          // 轮询失败时忽略，下一次继续
        } finally {
          pollInFlightRef.current = false
        }
      }, 2500)
    } catch (error) {
      handleServerError(error, t('Failed to start Telegram binding'))
      setBinding(false)
    }
  }

  const handleUnbind = async () => {
    try {
      setUnbinding(true)
      const response = await unbindTelegramNotify()
      if (response.success) {
        stopPolling()
        toast.success(t('Telegram account unbound'))
        await props.onSaved()
      } else {
        handleServerError(response, t('Failed to unbind Telegram account'))
      }
    } catch (error) {
      handleServerError(error, t('Failed to unbind Telegram account'))
    } finally {
      setUnbinding(false)
    }
  }

  const handleTestNotify = async () => {
    try {
      setTesting(true)
      const response = await sendTelegramTestNotify()
      if (response.success) {
        toast.success(t('Test notification sent'))
      } else {
        handleServerError(response, t('Failed to send test notification'))
      }
    } catch (error) {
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
    if (method === 'telegram') {
      if (!telegramBound) {
        toast.error(t('Please bind your Telegram account first'))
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
                <Label>{t('Telegram')}</Label>
                <p className='text-muted-foreground text-xs'>{botHint}</p>
                {telegramBound ? (
                  <div className='space-y-2'>
                    <p className='text-sm font-medium'>
                      {telegramUsername
                        ? t('Bound Telegram account @{{username}}', {
                            username: telegramUsername,
                          })
                        : t('Bound Telegram account')}
                    </p>
                    <div className='flex flex-wrap gap-2'>
                      <Button
                        type='button'
                        variant='outline'
                        size='sm'
                        className='h-8'
                        onClick={handleTestNotify}
                        disabled={testing}
                      >
                        {testing ? (
                          <Loader2 className='mr-1.5 h-3.5 w-3.5 animate-spin' />
                        ) : (
                          <Send className='mr-1.5 h-3.5 w-3.5' />
                        )}
                        {testing
                          ? t('Sending...')
                          : t('Send Test Notification')}
                      </Button>
                      <Button
                        type='button'
                        variant='outline'
                        size='sm'
                        className='h-8'
                        onClick={handleUnbind}
                        disabled={unbinding}
                      >
                        {unbinding ? (
                          <Loader2 className='mr-1.5 h-3.5 w-3.5 animate-spin' />
                        ) : (
                          <Unlink className='mr-1.5 h-3.5 w-3.5' />
                        )}
                        {unbinding ? t('Unbinding...') : t('Unbind')}
                      </Button>
                    </div>
                  </div>
                ) : (
                  <div className='space-y-2'>
                    <Button
                      type='button'
                      variant='outline'
                      size='sm'
                      className='h-8'
                      onClick={handleBind}
                      disabled={binding || !telegramAvailable}
                    >
                      {binding ? (
                        <Loader2 className='mr-1.5 h-3.5 w-3.5 animate-spin' />
                      ) : (
                        <Link2 className='mr-1.5 h-3.5 w-3.5' />
                      )}
                      {binding
                        ? t('Waiting for Telegram binding...')
                        : t('Bind Telegram Account')}
                    </Button>
                    <p className='text-muted-foreground text-xs'>
                      {t(
                        'Click the button to open Telegram and press Start in the bot to finish binding'
                      )}
                    </p>
                  </div>
                )}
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
