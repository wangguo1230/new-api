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
import { cn } from '@/lib/utils'

interface SongsongLandingHeaderProps {
  isAuthenticated: boolean
}

export function SongsongLandingHeader(props: SongsongLandingHeaderProps) {
  const { t } = useTranslation()
  const [mobileOpen, setMobileOpen] = useState(false)
  const [scrolled, setScrolled] = useState(false)
  const primaryHref = props.isAuthenticated ? '/dashboard' : '/sign-up'
  const primaryLabel = props.isAuthenticated
    ? t('Go to Dashboard')
    : t('Get Started')
  const links = [
    { href: '#models', label: t('Models'), number: '01' },
    { href: '#integration', label: t('How It Works'), number: '02' },
    { href: '#services', label: t('Core Features'), number: '03' },
    { href: '#about', label: t('About'), number: '04' },
  ]

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 40)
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
          <span>
            songsong<sup>™</sup>
          </span>
          <small>松松</small>
        </Link>

        <nav className='ss-desktop-nav' aria-label='songsong 松松'>
          {links.map((link) => (
            <a key={link.href} href={link.href}>
              {link.label} <sup>{link.number}</sup>
            </a>
          ))}
        </nav>

        <div className='ss-header-actions'>
          {!props.isAuthenticated && (
            <Link to='/sign-in' className='ss-sign-in'>
              {t('Sign in')}
            </Link>
          )}
          <Button
            className='ss-orange-button'
            render={<Link to={primaryHref} />}
          >
            <span className='ss-live-dot' aria-hidden='true' />
            {primaryLabel}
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
          {links.map((link) => (
            <a
              key={link.href}
              href={link.href}
              tabIndex={mobileOpen ? 0 : -1}
              onClick={() => setMobileOpen(false)}
            >
              <span>{link.label}</span>
              <sup>{link.number}</sup>
            </a>
          ))}
        </nav>
        <Button
          className='ss-orange-button'
          render={<Link to={primaryHref} />}
          tabIndex={mobileOpen ? 0 : -1}
          onClick={() => setMobileOpen(false)}
        >
          {primaryLabel}
          <ArrowUpRight />
        </Button>
      </div>

      <div
        className={cn('ss-floating-actions', scrolled && 'is-visible')}
        aria-hidden={!scrolled}
      >
        <Button
          type='button'
          variant='ghost'
          size='icon'
          aria-label={t('Toggle navigation menu')}
          aria-expanded={mobileOpen}
          tabIndex={scrolled ? 0 : -1}
          onClick={() => setMobileOpen((open) => !open)}
        >
          {mobileOpen ? <X /> : <Menu />}
        </Button>
        <Button
          className='ss-orange-button'
          render={<Link to={primaryHref} />}
          tabIndex={scrolled ? 0 : -1}
        >
          <span className='ss-live-dot' aria-hidden='true' />
          {primaryLabel}
        </Button>
      </div>
    </>
  )
}
