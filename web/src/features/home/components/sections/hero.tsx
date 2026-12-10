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
import { CherryStudio } from '@lobehub/icons'
import { Link } from '@tanstack/react-router'
import { ArrowRight, BookOpen, Terminal } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { RainFluidBackdrop } from '@/components/rain-fluid-backdrop'
import { RainWechatBadge } from '@/components/rain-wechat-badge'
import { Button } from '@/components/ui/button'
import { useStatus } from '@/hooks/use-status'
import { cn } from '@/lib/utils'

import { HeroTerminalDemo } from '../hero-terminal-demo'

interface HeroProps {
  className?: string
  isAuthenticated?: boolean
}

function CcSwitchIcon() {
  return (
    <span
      aria-hidden='true'
      className='flex size-5 shrink-0 items-center justify-center rounded-md bg-[#2864e8]/12 text-[#2864e8] dark:bg-[#30d3be]/15 dark:text-[#30d3be]'
    >
      <svg
        className='size-3.5'
        viewBox='0 0 24 24'
        fill='none'
        stroke='currentColor'
        strokeWidth='2.2'
        strokeLinecap='round'
        strokeLinejoin='round'
      >
        <path d='M7 9h13l-3.5-3.5' />
        <path d='M17 15H4l3.5 3.5' />
      </svg>
    </span>
  )
}

function ClaudeCodeIcon() {
  return (
    <span
      aria-hidden='true'
      className='flex size-5 shrink-0 items-center justify-center rounded-md bg-[#4e47e5]/12 font-mono text-xs font-bold text-[#4e47e5] dark:bg-[#4e47e5]/22 dark:text-[#a5a1ff]'
    >
      C
    </span>
  )
}

function resolveGatewayBaseUrl(serverAddress?: string): string {
  const configured = (serverAddress || '').trim().replace(/\/+$/, '')
  if (configured) {
    return configured.endsWith('/v1') ? configured : `${configured}/v1`
  }
  if (typeof window !== 'undefined' && window.location.origin) {
    return `${window.location.origin}/v1`
  }
  return 'https://smartrainai.xyz/v1'
}

export function Hero(props: HeroProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const docsUrl =
    (status?.docs_link as string | undefined) || 'https://docs.newapi.pro'
  const gatewayBaseUrl = useMemo(
    () => resolveGatewayBaseUrl(status?.server_address as string | undefined),
    [status?.server_address]
  )

  const renderDocsButton = () => {
    const isExternal = docsUrl.startsWith('http')
    if (isExternal) {
      return (
        <Button
          variant='outline'
          className='rain-glass-card rain-glass-hover inline-flex h-11 items-center gap-1.5 rounded-full px-6 text-sm font-medium'
          render={
            <a href={docsUrl} target='_blank' rel='noopener noreferrer' />
          }
        >
          <BookOpen className='size-4' />
          <span>{t('Docs')}</span>
        </Button>
      )
    }
    return (
      <Button
        variant='outline'
        className='rain-glass-card rain-glass-hover inline-flex h-11 items-center gap-1.5 rounded-full px-6 text-sm font-medium'
        render={<Link to={docsUrl} />}
      >
        <BookOpen className='size-4' />
        <span>{t('Docs')}</span>
      </Button>
    )
  }

  return (
    <section
      className={cn(
        'relative z-10 overflow-hidden px-6 pt-28 pb-20 md:pt-36 md:pb-28 lg:pt-40 lg:pb-32',
        props.className
      )}
    >
      <RainFluidBackdrop variant='hero' />

      <div className='mx-auto grid max-w-6xl grid-cols-1 items-center gap-12 lg:grid-cols-12 lg:gap-10'>
        {/* Left Column: Generous Whitespace, Brand Bar, Endpoint Copy & Clients */}
        <div className='flex flex-col items-start text-left lg:col-span-6'>
          <div
            className='landing-animate-fade-up rain-gateway-pill mb-6 inline-flex items-center gap-2 rounded-full px-3.5 py-1.5 font-mono text-xs font-medium opacity-0'
            style={{ animationDelay: '0ms' }}
          >
            <span className='size-1.5 rounded-full bg-[#30d3be]' />
            <span>AI API GATEWAY</span>
          </div>

          <h1
            className='landing-animate-fade-up text-[clamp(2.35rem,4.6vw,3.35rem)] leading-[1.16] font-extrabold tracking-tight opacity-0'
            style={{ animationDelay: '60ms' }}
          >
            {t('Unified API Gateway for')}
            <br />
            <span className='rain-gradient-text'>
              {t('Vast Range of AI Models')}
            </span>
          </h1>

          {/* Signature Rounded Fluid Gradient Accent Bar */}
          <div
            aria-hidden='true'
            className='landing-animate-fade-up rain-brand-bar mt-5 opacity-0'
            style={{ animationDelay: '90ms' }}
          />

          <p
            className='landing-animate-fade-up text-muted-foreground mt-6 max-w-lg text-base leading-relaxed opacity-0'
            style={{ animationDelay: '120ms' }}
          >
            {t(
              'Access a vast selection of models via a standard, unified API protocol. Power AI applications, manage digital assets, and connect the Future.'
            )}
          </p>

          {/* Instant Gateway Base URL Copy Box */}
          <div
            className='landing-animate-fade-up rain-glass-card mt-7 flex w-full max-w-md items-center justify-between gap-2.5 rounded-2xl p-1.5 pl-3.5 opacity-0'
            style={{ animationDelay: '150ms' }}
          >
            <div className='flex min-w-0 items-center gap-2.5'>
              <span className='rounded-md bg-[#2864e8]/10 px-2 py-0.5 font-mono text-xs font-semibold text-[#2864e8] dark:bg-[#30d3be]/14 dark:text-[#30d3be]'>
                ENDPOINT
              </span>
              <code className='text-foreground/90 truncate font-mono text-xs sm:text-sm'>
                {gatewayBaseUrl}
              </code>
            </div>
            <CopyButton
              value={gatewayBaseUrl}
              variant='ghost'
              size='sm'
              tooltip={t('Copy to clipboard')}
              successTooltip={t('Copied!')}
              className='rain-glass-pill h-8 rounded-xl px-3 text-xs font-medium'
              iconClassName='size-3.5'
            >
              <span>{t('Copy')}</span>
            </CopyButton>
          </div>

          {/* Primary & Secondary CTAs */}
          <div
            className='landing-animate-fade-up mt-8 flex flex-wrap items-center gap-3.5 opacity-0'
            style={{ animationDelay: '180ms' }}
          >
            {props.isAuthenticated ? (
              <>
                <Button
                  className='rain-btn-fluid group h-11 rounded-full px-6 text-sm font-semibold'
                  render={<Link to='/dashboard' />}
                >
                  {t('Go to Dashboard')}
                  <ArrowRight className='ml-1.5 size-4 transition-transform duration-200 group-hover:translate-x-0.5' />
                </Button>
                <Button
                  variant='outline'
                  className='rain-glass-card rain-glass-hover h-11 rounded-full px-6 text-sm font-medium'
                  render={<Link to='/pricing' />}
                >
                  {t('View Pricing')}
                </Button>
                {renderDocsButton()}
              </>
            ) : (
              <>
                <Button
                  className='rain-btn-fluid group h-11 rounded-full px-7 text-sm font-semibold'
                  render={<Link to='/sign-up' />}
                >
                  {t('Get Started')}
                  <ArrowRight className='ml-1.5 size-4 transition-transform duration-200 group-hover:translate-x-0.5' />
                </Button>
                <Button
                  variant='outline'
                  className='rain-glass-card rain-glass-hover h-11 rounded-full px-6 text-sm font-medium'
                  render={<Link to='/pricing' />}
                >
                  {t('View Pricing')}
                </Button>
              </>
            )}
          </div>

          {/* Concise B2B & University Cooperation Trust Strip */}
          <div
            className='landing-animate-fade-up text-muted-foreground mt-6 flex flex-wrap items-center gap-x-3 gap-y-2 text-xs opacity-0'
            style={{ animationDelay: '210ms' }}
          >
            <span className='inline-flex items-center gap-1.5 font-medium text-[#2864e8] dark:text-[#30d3be]'>
              <span className='size-1.5 rounded-full bg-[#30d3be]' />
              {t('Enterprise & University Partner')}
            </span>
            <span aria-hidden='true' className='opacity-40'>
              ·
            </span>
            <span>{t('Corporate Transfer')}</span>
            <span aria-hidden='true' className='opacity-40'>
              ·
            </span>
            <span>{t('Enterprise Invoicing')}</span>
            <span aria-hidden='true' className='opacity-40'>
              ·
            </span>
            <RainWechatBadge variant='inline' />
          </div>

          {/* Supported Applications (Zero external broken favicons) */}
          <div
            className='landing-animate-fade-up mt-8 w-full max-w-xl opacity-0'
            style={{ animationDelay: '240ms' }}
          >
            <div className='mb-3.5 flex flex-col gap-1'>
              <span className='text-muted-foreground/75 font-mono text-xs font-semibold tracking-wider uppercase'>
                {t('Supported Applications')}
              </span>
              <p className='text-muted-foreground text-xs leading-relaxed'>
                {t(
                  'Supports one-click configuration and perfectly adapts to NewAPI multi-protocol configuration.'
                )}
              </p>
            </div>
            <div className='flex flex-wrap items-center gap-2.5'>
              <a
                href='https://cherry-ai.com'
                target='_blank'
                rel='noopener noreferrer'
                className='rain-glass-pill hover:border-primary/40 text-foreground/90 hover:text-foreground inline-flex items-center gap-2.5 rounded-full px-4 py-2 text-xs font-medium transition-all duration-200'
              >
                <CherryStudio.Color size={18} className='shrink-0' />
                <span>Cherry Studio</span>
              </a>

              <a
                href='https://ccswitch.io'
                target='_blank'
                rel='noopener noreferrer'
                className='rain-glass-pill hover:border-primary/40 text-foreground/90 hover:text-foreground inline-flex items-center gap-2.5 rounded-full px-4 py-2 text-xs font-medium transition-all duration-200'
              >
                <CcSwitchIcon />
                <span>CC Switch</span>
              </a>

              <Link
                to='/pricing'
                className='rain-glass-pill hover:border-primary/40 text-foreground/90 hover:text-foreground inline-flex items-center gap-2 rounded-full px-4 py-2 text-xs font-medium transition-all duration-200'
              >
                <ClaudeCodeIcon />
                <span>Claude Code</span>
              </Link>

              <Link
                to='/pricing'
                className='rain-glass-pill hover:border-primary/40 text-foreground/85 hover:text-foreground inline-flex items-center gap-2 rounded-full px-4 py-2 text-xs font-medium transition-all duration-200'
              >
                <Terminal className='size-3.5 text-[#2864e8] dark:text-[#30d3be]' />
                <span>Cursor · Codex</span>
              </Link>
            </div>
          </div>
        </div>

        {/* Right Column: Frosted Glass Multi-Protocol API Inspector */}
        <div
          className='landing-animate-fade-up flex w-full justify-center opacity-0 lg:col-span-6'
          style={{ animationDelay: '300ms' }}
        >
          <HeroTerminalDemo
            baseUrl={gatewayBaseUrl.replace(/\/v1$/, '')}
            className='mt-6 lg:mt-0'
          />
        </div>
      </div>
    </section>
  )
}
