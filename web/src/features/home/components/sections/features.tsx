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
  Zap,
  Shield,
  Globe,
  Code,
  Gauge,
  DollarSign,
  Users,
  HeartHandshake,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'

interface FeaturesProps {
  className?: string
}

export function Features(_props: FeaturesProps) {
  const { t } = useTranslation()

  const features = [
    {
      id: 'fast',
      num: '01',
      title: t('Lightning Fast'),
      desc: t(
        'Optimized network architecture ensures millisecond response times'
      ),
      span: 'md:col-span-2',
      icon: <Zap className='size-4 text-[#2864e8] dark:text-[#30d3be]' />,
      visual: (
        <div className='mt-5 grid grid-cols-3 gap-2.5'>
          {['OpenAI', 'Claude', 'Gemini', 'DeepSeek', 'Qwen', 'Llama'].map(
            (name) => (
              <div
                key={name}
                className='rain-glass-pill text-foreground/85 flex items-center justify-center rounded-xl px-3 py-2 font-mono text-xs font-medium transition-colors duration-200 hover:border-[#2864e8]/35 dark:hover:border-[#30d3be]/40'
              >
                {name}
              </div>
            )
          )}
        </div>
      ),
    },
    {
      id: 'secure',
      num: '02',
      title: t('Secure & Reliable'),
      desc: t(
        'Enterprise-grade security with comprehensive permission management'
      ),
      span: 'md:col-span-1',
      icon: <Shield className='size-4 text-[#30d3be]' />,
      visual: (
        <div className='mt-5 flex items-center justify-center'>
          <div className='relative'>
            <div className='rain-glass-pill flex size-16 items-center justify-center rounded-2xl border-[#30d3be]/30'>
              <Shield
                className='size-7 text-[#2864e8] dark:text-[#30d3be]'
                strokeWidth={1.6}
              />
            </div>
            <div className='rain-btn-fluid absolute -top-1 -right-1 flex size-4.5 items-center justify-center rounded-full'>
              <svg
                className='size-2.5 text-white'
                fill='none'
                viewBox='0 0 24 24'
                stroke='currentColor'
                strokeWidth={3}
              >
                <path
                  strokeLinecap='round'
                  strokeLinejoin='round'
                  d='m4.5 12.75 6 6 9-13.5'
                />
              </svg>
            </div>
          </div>
        </div>
      ),
    },
    {
      id: 'global',
      num: '03',
      title: t('Global Coverage'),
      desc: t('Multi-region deployment for stable global access'),
      span: 'md:col-span-1',
      icon: <Globe className='size-4 text-[#4e47e5] dark:text-[#9c97ff]' />,
      visual: (
        <div className='mt-5 space-y-2.5'>
          {[t('Load Balancing'), t('Rate Limiting'), t('Cost Tracking')].map(
            (step, i) => (
              <div key={step} className='flex items-center gap-2.5'>
                <div
                  className={`flex size-6 items-center justify-center rounded-full font-mono text-[10px] font-bold ${
                    i === 1
                      ? 'rain-btn-fluid text-white'
                      : 'rain-glass-pill text-muted-foreground'
                  }`}
                >
                  {i + 1}
                </div>
                <div className='h-px flex-1 bg-gradient-to-r from-[#2864e8]/25 to-[#30d3be]/25' />
                <span className='text-muted-foreground text-xs'>{step}</span>
              </div>
            )
          )}
        </div>
      ),
    },
    {
      id: 'developer',
      num: '04',
      title: t('Developer Friendly'),
      desc: t('Compatible API routes for common AI application workflows'),
      span: 'md:col-span-2',
      icon: <Code className='size-4 text-[#2864e8] dark:text-[#30d3be]' />,
      visual: (
        <div className='mt-5 flex flex-wrap items-center gap-3.5'>
          <div className='flex -space-x-1.5'>
            {['API', 'SDK', 'CLI', 'Docs'].map((n) => (
              <div
                key={n}
                className='rain-glass-pill text-foreground/85 flex size-8.5 items-center justify-center rounded-full font-mono text-[9px] font-bold'
              >
                {n}
              </div>
            ))}
          </div>
          <div className='text-muted-foreground flex items-center gap-1.5 text-xs'>
            <Code className='size-3.5 text-[#2864e8] dark:text-[#30d3be]' />
            {t('Multi-protocol Compatible')}
          </div>
        </div>
      ),
    },
  ]

  const additionalFeatures = [
    {
      icon: (
        <Gauge
          className='size-4.5 text-[#2864e8] dark:text-[#30d3be]'
          strokeWidth={1.6}
        />
      ),
      title: t('High Performance'),
      desc: t('Support for high concurrency with automatic load balancing'),
    },
    {
      icon: (
        <DollarSign
          className='size-4.5 text-[#15b8a6] dark:text-[#30d3be]'
          strokeWidth={1.6}
        />
      ),
      title: t('Transparent Billing'),
      desc: t('Pay-as-you-go with real-time usage monitoring'),
    },
    {
      icon: (
        <Users
          className='size-4.5 text-[#4e47e5] dark:text-[#9c97ff]'
          strokeWidth={1.6}
        />
      ),
      title: t('Team Collaboration'),
      desc: t('Multi-user management with flexible permission allocation'),
    },
    {
      icon: (
        <HeartHandshake
          className='size-4.5 text-[#2864e8] dark:text-[#30d3be]'
          strokeWidth={1.6}
        />
      ),
      title: t('Open Source'),
      desc: t('Community driven, self-hosted, and extensible'),
    },
  ]

  return (
    <section className='relative z-10 px-6 py-16 md:py-22'>
      <div className='mx-auto max-w-6xl'>
        <AnimateInView className='mb-12 max-w-lg md:mb-14'>
          <p className='mb-3 font-mono text-xs font-semibold tracking-widest text-[#2864e8] uppercase dark:text-[#30d3be]'>
            {t('Core Features')}
          </p>
          <h2 className='text-2xl leading-tight font-bold tracking-tight md:text-3xl'>
            {t('Built for developers,')}
            <br />
            {t('designed for scale')}
          </h2>
          <div aria-hidden='true' className='rain-brand-bar mt-4' />
        </AnimateInView>

        {/* Frosted glass Bento grid */}
        <div className='grid gap-5 md:grid-cols-3'>
          {features.map((f, i) => (
            <AnimateInView
              key={f.id}
              delay={i * 80}
              animation='scale-in'
              className={`rain-glass-card rain-glass-hover group rounded-3xl p-7 md:p-8 ${f.span}`}
            >
              <div className='mb-3 flex items-center gap-3'>
                <span className='rain-glass-pill text-foreground/80 flex size-7 items-center justify-center rounded-lg font-mono text-xs font-semibold tabular-nums'>
                  {f.num}
                </span>
                <h3 className='text-base font-bold'>{f.title}</h3>
              </div>
              <p className='text-muted-foreground text-sm leading-relaxed'>
                {f.desc}
              </p>
              {f.visual}
            </AnimateInView>
          ))}
        </div>

        {/* Unified frosted-glass capability strip */}
        <div className='mt-5 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4 lg:gap-5'>
          {additionalFeatures.map((f, i) => (
            <AnimateInView
              key={f.title}
              delay={i * 70}
              animation='fade-up'
              className='rain-glass-card rain-glass-hover flex flex-col items-start rounded-2xl p-6 text-left'
            >
              <div className='rain-glass-pill mb-4 flex size-10 items-center justify-center rounded-xl'>
                {f.icon}
              </div>
              <h3 className='mb-1.5 text-sm font-bold'>{f.title}</h3>
              <p className='text-muted-foreground text-xs leading-relaxed'>
                {f.desc}
              </p>
            </AnimateInView>
          ))}
        </div>
      </div>
    </section>
  )
}
