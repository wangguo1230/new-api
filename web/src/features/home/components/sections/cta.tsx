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
import { Link } from '@tanstack/react-router'
import { ArrowRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'
import { RainFluidBackdrop } from '@/components/rain-fluid-backdrop'
import { Button } from '@/components/ui/button'

interface CTAProps {
  className?: string
  isAuthenticated?: boolean
}

export function CTA(props: CTAProps) {
  const { t } = useTranslation()

  if (props.isAuthenticated) {
    return null
  }

  return (
    <section className='relative z-10 px-6 pt-10 pb-16 md:pt-14 md:pb-22'>
      <div className='mx-auto max-w-6xl'>
        <AnimateInView
          className='rain-glass-card relative overflow-hidden rounded-3xl px-6 py-16 text-center sm:px-12 md:py-20'
          animation='scale-in'
        >
          <RainFluidBackdrop variant='panel' />
          <h2 className='text-2xl leading-tight font-extrabold tracking-tight md:text-4xl'>
            {t('Ready to simplify')}
            <br />
            <span className='rain-gradient-text'>
              {t('your AI integration?')}
            </span>
          </h2>
          <div aria-hidden='true' className='rain-brand-bar mx-auto mt-4' />
          <p className='text-muted-foreground mx-auto mt-5 max-w-md text-sm leading-relaxed md:text-base'>
            {t(
              'Deploy your own gateway and start routing requests through your configured upstream services.'
            )}
          </p>
          <div className='mt-8 flex flex-wrap items-center justify-center gap-3.5'>
            <Button
              className='rain-btn-fluid group h-11 rounded-full px-7 font-semibold'
              render={<Link to='/sign-up' />}
            >
              {t('Get Started')}
              <ArrowRight className='ml-1.5 size-4 transition-transform duration-200 group-hover:translate-x-0.5' />
            </Button>
            <Button
              variant='outline'
              className='rain-glass-pill h-11 rounded-full px-6 font-medium'
              render={<Link to='/pricing' />}
            >
              {t('View Pricing')}
            </Button>
          </div>
        </AnimateInView>
      </div>
    </section>
  )
}
