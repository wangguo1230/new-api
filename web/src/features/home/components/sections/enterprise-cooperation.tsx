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
import { Building2, FileCheck2, Handshake } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'
import { RainWechatBadge } from '@/components/rain-wechat-badge'

export function EnterpriseCooperation() {
  const { t } = useTranslation()

  const items = [
    {
      id: 'transfer',
      icon: (
        <Building2
          className='size-4 text-[#2864e8] dark:text-[#30d3be]'
          aria-hidden='true'
        />
      ),
      title: t('Corporate Transfer'),
      desc: t(
        'Public-to-public corporate bank transfer supported for enterprise and institutional top-ups.'
      ),
    },
    {
      id: 'invoice',
      icon: (
        <FileCheck2
          className='size-4 text-[#4e47e5] dark:text-[#9c97ff]'
          aria-hidden='true'
        />
      ),
      title: t('Official Invoicing'),
      desc: t(
        'Compliant enterprise invoicing provided based on actual recharge and usage.'
      ),
    },
    {
      id: 'onboarding',
      icon: (
        <Handshake
          className='size-4 text-[#15b8a6] dark:text-[#30d3be]'
          aria-hidden='true'
        />
      ),
      title: t('1-on-1 Dedicated Onboarding'),
      desc: t(
        'Direct business support for long-term B2B and university partnerships.'
      ),
    },
  ]

  return (
    <section className='relative z-10 px-6 py-10 md:py-14'>
      <div className='mx-auto max-w-6xl'>
        <AnimateInView
          animation='fade-up'
          className='rain-glass-card rounded-3xl p-7 sm:p-9 md:p-10'
        >
          <div className='grid grid-cols-1 items-center gap-8 lg:grid-cols-12'>
            {/* Left Summary + Business WeChat Card */}
            <div className='space-y-5 lg:col-span-5'>
              <div className='rain-gateway-pill inline-flex items-center gap-2 rounded-full px-3.5 py-1 font-mono text-xs font-medium'>
                <span className='size-1.5 rounded-full bg-[#30d3be]' />
                <span>{t('Enterprise & University Partner')}</span>
              </div>

              <div className='space-y-3'>
                <h2 className='text-xl leading-snug font-extrabold tracking-tight md:text-2xl'>
                  {t('Trusted by Enterprises & Universities')}
                </h2>
                <div aria-hidden='true' className='rain-brand-bar' />
                <p className='text-muted-foreground text-sm leading-relaxed'>
                  {t(
                    'Dedicated AI API partner for enterprise teams, universities, and B2B clients — supporting corporate bank transfer, official invoicing, and 1-on-1 business onboarding.'
                  )}
                </p>
              </div>

              <RainWechatBadge variant='card' className='max-w-sm' />
            </div>

            {/* Right 3 Concise Business Support Cards */}
            <div className='grid grid-cols-1 gap-4 sm:grid-cols-3 lg:col-span-7'>
              {items.map((item) => (
                <div
                  key={item.id}
                  className='rain-glass-pill flex flex-col justify-between gap-3 rounded-2xl p-5'
                >
                  <div className='flex size-9 items-center justify-center rounded-xl bg-white/70 dark:bg-white/5'>
                    {item.icon}
                  </div>
                  <div className='space-y-1.5'>
                    <h3 className='text-sm font-bold'>{item.title}</h3>
                    <p className='text-muted-foreground text-xs leading-relaxed'>
                      {item.desc}
                    </p>
                  </div>
                </div>
              ))}
            </div>
          </div>
        </AnimateInView>
      </div>
    </section>
  )
}
