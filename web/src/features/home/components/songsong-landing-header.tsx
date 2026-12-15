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
import { ArrowUpRight, Menu, X } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { LanguageSwitcher } from '@/components/language-switcher'
import { NotificationPopover } from '@/components/notification-popover'
import { ThemeSwitch } from '@/components/theme-switch'
import { useNotifications } from '@/hooks/use-notifications'
import { cn } from '@/lib/utils'

interface SongsongLandingHeaderProps {
  isAuthenticated: boolean
}

export function SongsongLandingHeader(props: SongsongLandingHeaderProps) {
  const { t } = useTranslation()
  const notifications = useNotifications()
  const [mobileOpen, setMobileOpen] = useState(false)
  const [scrolled, setScrolled] = useState(false)
  const primaryHref = props.isAuthenticated ? '/dashboard' : '/sign-in'
  const primaryLabel = props.isAuthenticated
    ? t('Go to Dashboard')
    : t('Sign in')

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 32)
    onScroll()
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => window.removeEventListener('scroll', onScroll)
  }, [])

  useEffect(() => {
    document.body.style.overflow = mobileOpen ? 'hidden' : ''
    return () => {
      document.body.style.overflow = ''
    }
  }, [mobileOpen])

  return (
    <>
      <header className={cn('ss-header', scrolled && 'is-scrolled')}>
        <Link to='/' className='ss-brand' aria-label='songsong 松松'>
          <span className='ss-brand-mark' aria-hidden='true'>
            <img src='/songsong-icon.png' alt='' width={34} height={34} />
          </span>
          <span className='ss-brand-name'>
            songsong<small>松松</small>
          </span>
        </Link>

        <nav className='ss-desktop-nav' aria-label='songsong 松松'>
          <a href='#top' className='is-active'>
            {t('Home')}
          </a>
          <Link to='/dashboard'>{t('Console')}</Link>
          <Link to='/pricing'>{t('Models')}</Link>
          <Link to='/rankings'>{t('Rankings')}</Link>
          <a href='#services'>{t('Core Features')}</a>
          <a href='#integration'>{t('How It Works')}</a>
          <a href='#about'>{t('About')}</a>
        </nav>

        <div className='ss-header-actions'>
          <span className='ss-header-status'>
            <i aria-hidden='true' /> API ONLINE
          </span>
          <div className='ss-header-tools'>
            <LanguageSwitcher />
            <ThemeSwitch />
            <NotificationPopover
              open={notifications.popoverOpen}
              onOpenChange={notifications.setPopoverOpen}
              unreadCount={notifications.unreadCount}
              activeTab={notifications.activeTab}
              onTabChange={notifications.setActiveTab}
              notice={notifications.notice}
              announcements={notifications.announcements}
              loading={notifications.loading}
            />
          </div>
          <Button
            className='ss-primary-button ss-header-button'
            render={<Link to={primaryHref} />}
          >
            {primaryLabel}
            <ArrowUpRight aria-hidden='true' />
          </Button>
          <Button
            type='button'
            variant='ghost'
            size='icon'
            className='ss-menu-button'
            aria-label={t('Toggle navigation menu')}
            aria-controls='ss-mobile-menu'
            aria-expanded={mobileOpen}
            onClick={() => setMobileOpen((open) => !open)}
          >
            {mobileOpen ? <X /> : <Menu />}
          </Button>
        </div>
      </header>

      <div
        id='ss-mobile-menu'
        className={cn('ss-mobile-menu', mobileOpen && 'is-open')}
        aria-hidden={!mobileOpen}
      >
        <nav aria-label='songsong 松松'>
          <a href='#top' onClick={() => setMobileOpen(false)}>
            <span>{t('Home')}</span>
            <ArrowUpRight aria-hidden='true' />
          </a>
          <Link to='/dashboard' onClick={() => setMobileOpen(false)}>
            <span>{t('Console')}</span>
            <ArrowUpRight aria-hidden='true' />
          </Link>
          <Link to='/pricing' onClick={() => setMobileOpen(false)}>
            <span>{t('Models')}</span>
            <ArrowUpRight aria-hidden='true' />
          </Link>
          <Link to='/rankings' onClick={() => setMobileOpen(false)}>
            <span>{t('Rankings')}</span>
            <ArrowUpRight aria-hidden='true' />
          </Link>
          <a href='#services' onClick={() => setMobileOpen(false)}>
            <span>{t('Core Features')}</span>
            <ArrowUpRight aria-hidden='true' />
          </a>
          <a href='#integration' onClick={() => setMobileOpen(false)}>
            <span>{t('How It Works')}</span>
            <ArrowUpRight aria-hidden='true' />
          </a>
          <a href='#about' onClick={() => setMobileOpen(false)}>
            <span>{t('About')}</span>
            <ArrowUpRight aria-hidden='true' />
          </a>
        </nav>
        <Button
          className='ss-primary-button ss-primary-button--large'
          render={<Link to={primaryHref} />}
          tabIndex={mobileOpen ? 0 : -1}
          onClick={() => setMobileOpen(false)}
        >
          {primaryLabel}
          <ArrowUpRight aria-hidden='true' />
        </Button>
      </div>
    </>
  )
}
