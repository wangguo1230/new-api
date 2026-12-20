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
import { zodResolver } from '@hookform/resolvers/zod'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import * as z from 'zod'

import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'

import { SettingsForm } from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useResetForm } from '../hooks/use-reset-form'
import { useUpdateOption } from '../hooks/use-update-option'

const createTelegramNotifySchema = (t: (key: string) => string) =>
  z.object({
    TelegramNotifyBotName: z.string(),
    TelegramNotifyBotToken: z.string().refine((value) => {
      const trimmed = value.trim()
      if (!trimmed) return true
      const parts = trimmed.split(':')
      return (
        parts.length === 2 &&
        /^\d+$/.test(parts[0]) &&
        parts[1] !== '' &&
        !/[\s/?#]/.test(trimmed)
      )
    }, t('Invalid Telegram bot token')),
  })

type TelegramNotifyFormValues = z.infer<
  ReturnType<typeof createTelegramNotifySchema>
>

type TelegramNotifySettingsSectionProps = {
  defaultValues: TelegramNotifyFormValues
}

export function TelegramNotifySettingsSection(
  props: TelegramNotifySettingsSectionProps
) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const schema = createTelegramNotifySchema(t)

  const form = useForm<TelegramNotifyFormValues>({
    resolver: zodResolver(schema),
    defaultValues: props.defaultValues,
  })

  useResetForm(form, props.defaultValues)

  const onSubmit = async (values: TelegramNotifyFormValues) => {
    const updates: Array<{ key: string; value: string }> = []

    const botName = values.TelegramNotifyBotName.trim()
    if (botName !== props.defaultValues.TelegramNotifyBotName.trim()) {
      updates.push({ key: 'TelegramNotifyBotName', value: botName })
    }

    const botToken = values.TelegramNotifyBotToken.trim()
    if (botToken !== '') {
      updates.push({ key: 'TelegramNotifyBotToken', value: botToken })
    }

    for (const update of updates) {
      await updateOption.mutateAsync(update)
    }
  }

  return (
    <SettingsSection title={t('Telegram Notifications')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)} autoComplete='off'>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={updateOption.isPending}
            saveLabel='Save Telegram settings'
          />
          <FormField
            control={form.control}
            name='TelegramNotifyBotName'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Telegram Bot Name')}</FormLabel>
                <FormControl>
                  <Input
                    type='text'
                    placeholder='my_notify_bot'
                    autoComplete='off'
                    {...field}
                    onChange={(event) => field.onChange(event.target.value)}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Bot username shown to users, e.g. my_notify_bot. Used for wallet low-balance alerts.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='TelegramNotifyBotToken'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Telegram Bot Token')}</FormLabel>
                <FormControl>
                  <Input
                    type='password'
                    placeholder={t('Enter new token to update')}
                    autoComplete='new-password'
                    {...field}
                    onChange={(event) => field.onChange(event.target.value)}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Used to send wallet low-balance alerts through Telegram. Leave blank to keep the existing token.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
