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
import { Settings, Zap, BarChart3 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'

export function HowItWorks() {
  const { t } = useTranslation()

  const steps = [
    {
      num: '1',
      title: t('Configure'),
      desc: t(
        'Add your API keys, set up channels and configure access permissions'
      ),
      icon: <Settings className='size-6' strokeWidth={1.5} />,
    },
    {
      num: '2',
      title: t('Connect'),
      desc: t(
        'Connect through OpenAI, Claude, Gemini, and other compatible API routes'
      ),
      icon: <Zap className='size-6' strokeWidth={1.5} />,
    },
    {
      num: '3',
      title: t('Monitor'),
      desc: t('Track usage, costs and performance with real-time analytics'),
      icon: <BarChart3 className='size-6' strokeWidth={1.5} />,
    },
  ]

  return (
    <section className='relative z-10 px-6 py-16 md:py-22'>
      <div className='mx-auto max-w-6xl'>
        <AnimateInView className='mb-12 text-center md:mb-14'>
          <p className='mb-3 font-mono text-xs font-semibold tracking-widest text-[#2864e8] uppercase dark:text-[#30d3be]'>
            {t('How It Works')}
          </p>
          <h2 className='text-2xl font-bold tracking-tight md:text-3xl'>
            {t('Three steps to get started')}
          </h2>
          <div aria-hidden='true' className='rain-brand-bar mx-auto mt-4' />
        </AnimateInView>

        <div className='relative grid gap-5 md:grid-cols-3 md:gap-6'>
          <div
            aria-hidden='true'
            className='pointer-events-none absolute top-13 right-[16%] left-[16%] -z-10 hidden h-px bg-gradient-to-r from-transparent via-[#2864e8]/30 to-transparent md:block dark:via-[#30d3be]/35'
          />
          {steps.map((step, i) => (
            <AnimateInView
              key={step.num}
              delay={i * 120}
              animation='fade-up'
              className='rain-glass-card rain-glass-hover relative flex flex-col items-start rounded-3xl p-7 text-left'
            >
              <div className='mb-5 flex w-full items-center justify-between'>
                <div className='rain-glass-pill flex size-11 items-center justify-center rounded-2xl text-[#2864e8] dark:text-[#30d3be]'>
                  {step.icon}
                </div>
                <div className='rain-btn-fluid flex size-7 items-center justify-center rounded-full font-mono text-xs font-bold'>
                  0{step.num}
                </div>
              </div>
              <h3 className='mb-2 text-base font-bold'>{step.title}</h3>
              <p className='text-muted-foreground text-sm leading-relaxed'>
                {step.desc}
              </p>
            </AnimateInView>
          ))}
        </div>
      </div>
    </section>
  )
}
