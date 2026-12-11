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
import { useTranslation } from 'react-i18next'

import { LanguageSwitcher } from '@/components/language-switcher'
import { RainBrandLogo } from '@/components/rain-brand-logo'
import { RainFluidBackdrop } from '@/components/rain-fluid-backdrop'
import { RainWechatBadge } from '@/components/rain-wechat-badge'
import { ThemeSwitch } from '@/components/theme-switch'
import { Skeleton } from '@/components/ui/skeleton'
import { useSystemConfig } from '@/hooks/use-system-config'

type AuthLayoutProps = {
  children: React.ReactNode
}

export function AuthLayout(props: AuthLayoutProps) {
  const { t } = useTranslation()
  const { systemName, logo, loading } = useSystemConfig()
  const displayName = systemName || 'RainAI'

  return (
    <div className='rain-page-canvas relative isolate flex min-h-svh w-full flex-col justify-between overflow-x-clip'>
      <RainFluidBackdrop variant='canvas' />

      {/* Top Bar: Mobile flat 2D brand mark + Language & Theme controls */}
      <header className='relative z-20 mx-auto flex w-full max-w-6xl items-center justify-between px-5 pt-5 sm:px-8 sm:pt-7'>
        <Link
          to='/'
          aria-label={displayName}
          className='inline-flex items-center transition-opacity hover:opacity-85 lg:invisible'
        >
          {loading ? (
            <Skeleton className='h-8 w-28 rounded-lg' />
          ) : (
            <RainBrandLogo
              variant='horizontal'
              logoSrc={logo}
              siteName={displayName}
              imgClassName='h-8'
            />
          )}
        </Link>

        <div className='rain-glass-pill ml-auto flex items-center gap-1 rounded-full px-2 py-1'>
          <LanguageSwitcher />
          <ThemeSwitch />
        </div>
      </header>

      {/* Main Split Brand KV + Frosted Glass Auth Card */}
      <main className='relative z-10 mx-auto flex w-full max-w-5xl flex-1 items-center justify-center px-4 py-8 sm:px-6'>
        <div className='rain-glass-card grid w-full overflow-hidden rounded-3xl lg:grid-cols-12'>
          {/* Left Brand KV Showcase (Desktop) */}
          <div className='border-border/50 relative hidden flex-col justify-between border-r p-10 lg:col-span-6 lg:flex xl:p-12'>
            <div className='space-y-7'>
              <Link
                to='/'
                aria-label={displayName}
                className='inline-block transition-opacity hover:opacity-90'
              >
                {loading ? (
                  <Skeleton className='h-20 w-24 rounded-xl' />
                ) : (
                  <RainBrandLogo
                    variant='stacked'
                    logoSrc={logo}
                    siteName={displayName}
                    imgClassName='h-24 w-auto'
                  />
                )}
              </Link>

              <div className='space-y-4 pt-1'>
                <div className='rain-gateway-pill inline-flex items-center gap-2 rounded-full px-3.5 py-1 font-mono text-xs font-medium'>
                  <span className='size-1.5 rounded-full bg-[#30d3be]' />
                  <span>AI API GATEWAY</span>
                </div>

                <h1 className='text-2xl leading-snug font-extrabold tracking-tight xl:text-3xl'>
                  {t('Unified API Gateway for')}
                  <br />
                  <span className='rain-gradient-text'>
                    {t('Vast Range of AI Models')}
                  </span>
                </h1>

                <div aria-hidden='true' className='rain-brand-bar' />

                <p className='text-muted-foreground max-w-sm text-sm leading-relaxed'>
                  {t(
                    'Access a vast selection of models via a standard, unified API protocol. Power AI applications, manage digital assets, and connect the Future.'
                  )}
                </p>
              </div>
            </div>

            <div className='space-y-3 pt-8'>
              <div className='text-muted-foreground flex flex-wrap items-center gap-2 text-xs'>
                <span className='font-medium text-[#2864e8] dark:text-[#30d3be]'>
                  {t('Enterprise & University Partner')}
                </span>
                <span>·</span>
                <span>{t('Corporate Transfer')}</span>
                <span>·</span>
                <span>{t('Enterprise Invoicing')}</span>
              </div>
              <RainWechatBadge variant='pill' />
            </div>
          </div>

          {/* Right Form Container */}
          <div className='flex flex-col justify-center p-6 sm:p-10 lg:col-span-6 xl:p-12'>
            <div className='mx-auto w-full max-w-[420px]'>{props.children}</div>
          </div>
        </div>
      </main>

      <div aria-hidden='true' className='h-4' />
    </div>
  )
}
