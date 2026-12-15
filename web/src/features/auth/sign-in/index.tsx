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
import { Link, useSearch } from '@tanstack/react-router'
import { ArrowUpRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useStatus } from '@/hooks/use-status'

import '@/styles/songsong-landing.css'
import '@/styles/songsong-signin.css'

import { TermsFooter } from '../components/terms-footer'
import { UserAuthForm } from './components/user-auth-form'

export function SignIn() {
  const { t } = useTranslation()
  const { redirect } = useSearch({ from: '/(auth)/sign-in' })
  const { status } = useStatus()

  return (
    <div className='songsong-landing songsong-signin'>
      <i className='ss-signin-orb ss-signin-orb--one' aria-hidden='true' />
      <i className='ss-signin-orb ss-signin-orb--two' aria-hidden='true' />
      <i className='ss-signin-beam' aria-hidden='true' />
      <header className='ss-signin-header'>
        <Link to='/' className='ss-brand' aria-label='songsong 松松'>
          <span className='ss-brand-mark' aria-hidden='true'>
            <img src='/songsong-icon.png' alt='' width={34} height={34} />
          </span>
          <span>
            songsong<sup>™</sup>
          </span>
          <small>松松</small>
        </Link>
        <Link to='/' className='ss-signin-home'>
          {t('Home')}
          <ArrowUpRight aria-hidden='true' />
        </Link>
      </header>

      <main className='ss-signin-main'>
        <section className='ss-signin-intro' aria-labelledby='signin-welcome'>
          <p className='ss-signin-eyebrow'>
            <span aria-hidden='true' />
            {t('Secure & Reliable')}
          </p>
          <h1 id='signin-welcome'>{t('Welcome back!')}</h1>
          <p className='ss-signin-description'>
            {t('Powerful API Management Platform')}
          </p>
        </section>

        <section className='ss-signin-panel' aria-label={t('Sign in')}>
          <div className='ss-signin-panel-heading'>
            <div>
              <h2>{t('Sign in')}</h2>
              {!status?.self_use_mode_enabled &&
                status?.register_enabled !== false && (
                  <p className='ss-signin-register'>
                    {t("Don't have an account?")}{' '}
                    <Link
                      to='/sign-up'
                      className='underline underline-offset-4'
                    >
                      {t('Sign up')}
                    </Link>
                    .
                  </p>
                )}
            </div>
            <span aria-hidden='true'>01 / ACCOUNT</span>
          </div>

          <UserAuthForm className='ss-signin-form' redirectTo={redirect} />

          <TermsFooter
            variant='sign-in'
            status={status}
            className='ss-signin-terms'
          />
        </section>
      </main>

      <footer className='ss-signin-footer'>
        <span>songsong 松松</span>
        <span>AI API Gateway</span>
      </footer>
    </div>
  )
}
