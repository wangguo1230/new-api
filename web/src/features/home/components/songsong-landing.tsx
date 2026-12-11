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
import { ArrowDown, ArrowRight, ArrowUp, ArrowUpRight } from 'lucide-react'
import { motion, useReducedMotion, useScroll, useTransform } from 'motion/react'
import { useRef } from 'react'
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'
import { Footer } from '@/components/layout/components/footer'
import { Button } from '@/components/ui/button'
import { getLobeIcon } from '@/lib/lobe-icon'

import { AI_MODELS, getDefaultFeatures, getDefaultStats } from '../constants'
import { SongsongLandingHeader } from './songsong-landing-header'

import '@/styles/songsong-landing.css'

const HERO_IMAGE =
  'https://framerusercontent.com/images/kgUn1m7OFfJyo64MbBh9AG3lAoc.png?scale-down-to=2048&width=4800&height=2688'

const MODEL_SHOWCASE = [
  {
    name: 'OpenAI',
    image:
      'https://framerusercontent.com/images/HUcLlaUYqr6pt7CKzv0P0k10A.png?scale-down-to=2048&width=2400&height=1350',
    label: 'Multi-protocol Compatible',
  },
  {
    name: 'Claude',
    image:
      'https://framerusercontent.com/images/raQMO0qzYMpy07sY9oXSFdMVHs.png?scale-down-to=2048&width=2400&height=1350',
    label: 'High Performance',
  },
  {
    name: 'Gemini',
    image:
      'https://framerusercontent.com/images/4Yt6dkcImNpNqtCCcDHgHUQMTU.png?scale-down-to=2048&width=2400&height=1350',
    label: 'Global Coverage',
  },
] as const

const SERVICE_IMAGES = [
  'https://framerusercontent.com/images/K64bjICWtd7Xolr35yIi2sfBn5g.png?width=1200&height=800',
  'https://framerusercontent.com/images/VRj0rNZ5EHDqilRNmzMdqSpcUc.png?width=1200&height=800',
  'https://framerusercontent.com/images/BDCuFVtUzf3Vq171VCCxboqt8Bk.png?width=1200&height=800',
  HERO_IMAGE,
] as const

interface SongsongLandingProps {
  isAuthenticated: boolean
}

interface SectionMarkerProps {
  index: string
  label: string
  time: string
}

function SectionMarker(props: SectionMarkerProps) {
  return (
    <div className='ss-section-marker'>
      <span>
        ({props.index}) — {props.label}
      </span>
      <span aria-hidden='true'>+</span>
      <time>{props.time}</time>
    </div>
  )
}

export function SongsongLanding(props: SongsongLandingProps) {
  const { t } = useTranslation()
  const heroRef = useRef<HTMLElement>(null)
  const reduceMotion = useReducedMotion()
  const { scrollYProgress } = useScroll({
    target: heroRef,
    offset: ['start start', 'end start'],
  })
  const imageY = useTransform(scrollYProgress, [0, 1], ['0%', '16%'])
  const imageScale = useTransform(scrollYProgress, [0, 1], [1.04, 1.16])
  const titleY = useTransform(scrollYProgress, [0, 1], ['0%', '42%'])
  const titleOpacity = useTransform(scrollYProgress, [0, 0.85], [1, 0])
  const stats = getDefaultStats(t)
  const features = getDefaultFeatures(t)
  const primaryHref = props.isAuthenticated ? '/dashboard' : '/sign-up'
  const primaryLabel = props.isAuthenticated
    ? t('Go to Dashboard')
    : t('Get Started')
  const selectedFeatures = [features[0], features[4], features[5], features[3]]
  const steps = [
    {
      title: t('Configure'),
      description: t(
        'Add your API keys, set up channels and configure access permissions'
      ),
    },
    {
      title: t('Connect'),
      description: t(
        'Connect through OpenAI, Claude, Gemini, and other compatible API routes'
      ),
    },
    {
      title: t('Monitor'),
      description: t(
        'Track usage, costs and performance with real-time analytics'
      ),
    },
  ]

  return (
    <div id='top' className='songsong-landing'>
      <SongsongLandingHeader isAuthenticated={props.isAuthenticated} />

      <main>
        <section
          ref={heroRef}
          className='ss-hero'
          aria-labelledby='ss-hero-title'
        >
          <motion.div
            className='ss-hero-media'
            style={reduceMotion ? undefined : { y: imageY, scale: imageScale }}
          >
            {/* 临时测试：先隐藏原大图，改用本地松林 SVG
            <img src={HERO_IMAGE} alt='' fetchPriority='high' />
            */}
            <img src='/songsong-pine-hero.svg' alt='' fetchPriority='high' />
          </motion.div>
          <div className='ss-hero-shade' aria-hidden='true' />
          <div className='ss-timeline' aria-hidden='true'>
            {['00:00', '00:30', '01:00', '01:30', '02:00'].map((time) => (
              <span key={time}>{time}</span>
            ))}
          </div>

          <div className='ss-hero-content'>
            <div className='ss-hero-side ss-hero-reveal'>
              <p>(01) — SONGSONG AI</p>
              <div>
                <span>{t('Lightning Fast')}</span>
                <span>{t('Secure & Reliable')}</span>
                <span>{t('Developer Friendly')}</span>
                <span>{t('Transparent Billing')}</span>
              </div>
              <small>EST. 2026 — API V1.0</small>
            </div>

            <div className='ss-hero-intro ss-hero-reveal'>
              <span className='ss-recording'>
                <i aria-hidden='true' /> API ONLINE
              </span>
              <p>
                {t(
                  'Access a vast selection of models via a standard, unified API protocol. Power AI applications, manage digital assets, and connect the Future.'
                )}
              </p>
            </div>

            <motion.h1
              id='ss-hero-title'
              style={
                reduceMotion ? undefined : { y: titleY, opacity: titleOpacity }
              }
            >
              Songsong <em>AI</em>
            </motion.h1>
          </div>

          <a className='ss-scroll-cue' href='#introduction'>
            <ArrowDown aria-hidden='true' />
            <span>SCROLL TO EXPLORE</span>
          </a>
        </section>

        <section id='introduction' className='ss-introduction'>
          <SectionMarker index='02' label='SONGSONG AI' time='00:02:00:00' />
          <AnimateInView className='ss-display-heading'>
            <h2>
              {t('Unified API Gateway for')}
              <br />
              <span>{t('Vast Range of AI Models')}</span>
            </h2>
            <p>{t('Supported Applications')}</p>
          </AnimateInView>

          <div
            className='ss-logo-marquee'
            aria-label={t('Supported Applications')}
          >
            <div>
              {['primary', 'duplicate'].flatMap((copy) =>
                AI_MODELS.map((icon) => (
                  <div className='ss-logo-card' key={`${copy}-${icon}`}>
                    {getLobeIcon(icon, 30)}
                    <span>{icon.replace('.Color', '')}</span>
                  </div>
                ))
              )}
            </div>
          </div>

          <div className='ss-stats-grid'>
            {stats.map((stat, index) => (
              <AnimateInView key={stat.description} delay={index * 80}>
                <span className='ss-stat-number'>
                  {stat.value}
                  {stat.suffix}
                </span>
                <span className='ss-stat-label'>{stat.description}</span>
              </AnimateInView>
            ))}
          </div>
        </section>

        <section id='models' className='ss-models' aria-label={t('Models')}>
          {MODEL_SHOWCASE.map((model, index) => (
            <article className='ss-model-panel' key={model.name}>
              <img
                className='ss-model-backdrop'
                src={model.image}
                alt=''
                loading='lazy'
                aria-hidden='true'
              />
              <div className='ss-model-shade' aria-hidden='true' />
              <SectionMarker
                index={`0${index + 1}`}
                label={t('Models').toUpperCase()}
                time={`202${6 - index}`}
              />
              <AnimateInView
                className='ss-model-image-wrap'
                animation='scale-in'
                threshold={0.25}
              >
                <img src={model.image} alt={model.name} loading='lazy' />
                <span className='ss-frame-corner ss-frame-corner--tl' />
                <span className='ss-frame-corner ss-frame-corner--br' />
              </AnimateInView>
              <div className='ss-model-marquee' aria-hidden='true'>
                <div>
                  {Array.from({ length: 4 }, (_, itemIndex) => (
                    <span key={itemIndex}>
                      {model.name} <i>+</i>
                    </span>
                  ))}
                </div>
              </div>
              <div className='ss-model-caption'>
                <span>{t(model.label)}</span>
                <Link to='/pricing'>
                  {t('View Pricing')} <ArrowUpRight aria-hidden='true' />
                </Link>
              </div>
            </article>
          ))}
        </section>

        <section id='integration' className='ss-integration'>
          <SectionMarker
            index='03'
            label={t('How It Works').toUpperCase()}
            time='00:03:00:00'
          />
          <div className='ss-integration-stage'>
            <AnimateInView animation='fade-right' className='ss-one-word'>
              One
            </AnimateInView>
            <AnimateInView animation='scale-in' className='ss-phone'>
              <div className='ss-phone-top'>
                <span>songsong</span>
                <span>API · ONLINE</span>
              </div>
              <div className='ss-phone-screen'>
                <div className='ss-code-window'>
                  <div>
                    <i />
                    <i />
                    <i />
                    <span>request.ts</span>
                  </div>
                  <pre>
                    <code>{`const response = await client.chat
  .completions.create({
    model: "songsong-ai",
    messages: [{
      role: "user",
      content: "Hello"
    }]
  })`}</code>
                  </pre>
                </div>
                <div className='ss-response-card'>
                  <span>200 OK</span>
                  <div />
                  <div />
                  <div />
                </div>
              </div>
              <div className='ss-phone-bottom'>
                <span>OPENAI COMPATIBLE</span>
                <span>v1.0</span>
              </div>
            </AnimateInView>
            <AnimateInView animation='fade-left' className='ss-api-word'>
              API
            </AnimateInView>
          </div>
          <div className='ss-integration-caption'>
            <span>{t('Multi-protocol Compatible')}</span>
            <span>{t('Three steps to get started')}</span>
          </div>
        </section>

        <section id='services' className='ss-services'>
          <SectionMarker
            index='04'
            label={t('Core Features').toUpperCase()}
            time='00:04:00:00'
          />
          <div>
            {selectedFeatures.map((feature, index) => (
              <AnimateInView key={feature.title} className='ss-service-row'>
                <span className='ss-service-number'>0{index + 1}</span>
                <div className='ss-service-image'>
                  <img
                    src={SERVICE_IMAGES[index]}
                    alt=''
                    loading='lazy'
                    aria-hidden='true'
                  />
                </div>
                <div className='ss-service-copy'>
                  <h3>{feature.title}</h3>
                  <p>{feature.description}</p>
                </div>
                <ArrowUpRight aria-hidden='true' />
              </AnimateInView>
            ))}
          </div>
        </section>

        <section id='about' className='ss-about'>
          <SectionMarker
            index='05'
            label={t('About').toUpperCase()}
            time='00:05:00:00'
          />
          <div className='ss-about-grid'>
            <AnimateInView>
              <h2>
                {t('Built for developers,')}
                <br />
                <span>{t('designed for scale')}</span>
              </h2>
              <p>{t('Powerful API Management Platform')}</p>
            </AnimateInView>
            <div className='ss-about-list'>
              {[
                ['Model Access', '100+'],
                ['Load Balancing', 'AUTO'],
                ['Cost Tracking', '24 / 7'],
                ['Rate Limiting', 'RBAC'],
                ['Open Source', 'SELF-HOSTED'],
              ].map(([label, value]) => (
                <div key={label}>
                  <span>{t(label)}</span>
                  <strong>{value}</strong>
                </div>
              ))}
              <small>songsong_master.api · 4K · 24 FPS</small>
            </div>
          </div>
        </section>

        <section className='ss-steps'>
          <SectionMarker
            index='06'
            label={t('How It Works').toUpperCase()}
            time='00:06:00:00'
          />
          <AnimateInView className='ss-steps-heading'>
            <h2>{t('Three steps to get started')}</h2>
          </AnimateInView>
          <div className='ss-steps-list'>
            {steps.map((step, index) => (
              <AnimateInView key={step.title} delay={index * 70}>
                <span>0{index + 1}</span>
                <div>
                  <h3>{step.title}</h3>
                  <p>{step.description}</p>
                </div>
                <Link to={primaryHref} aria-label={primaryLabel}>
                  <ArrowRight aria-hidden='true' />
                </Link>
              </AnimateInView>
            ))}
          </div>
        </section>

        <section className='ss-final-cta'>
          <SectionMarker index='07' label='SONGSONG AI' time='END OF REEL' />
          <AnimateInView animation='scale-in'>
            <p>{t('Ready to simplify')}</p>
            <h2>{t('your AI integration?')}</h2>
            <span>
              {t(
                'Deploy your own gateway and start routing requests through your configured upstream services.'
              )}
            </span>
            <div>
              <Button
                className='ss-orange-button ss-orange-button--large'
                render={<Link to={primaryHref} />}
              >
                {primaryLabel}
                <ArrowUpRight aria-hidden='true' />
              </Button>
              <Button
                variant='ghost'
                className='ss-pricing-button'
                render={<Link to='/pricing' />}
              >
                {t('View Pricing')}
              </Button>
            </div>
          </AnimateInView>
        </section>

        <div className='ss-footer-wordmark' aria-hidden='true'>
          Songsong <em>AI</em>
        </div>
        <div className='ss-back-to-top'>
          <a
            href='#top'
            onClick={() => window.scrollTo({ top: 0, behavior: 'smooth' })}
          >
            <ArrowUp aria-hidden='true' /> TOP
          </a>
        </div>
      </main>

      <Footer name='songsong 松松' className='ss-project-footer' />
    </div>
  )
}
