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
import {
  ArrowRight,
  ArrowUpRight,
  Bot,
  Braces,
  Cable,
  ChartNoAxesCombined,
  Check,
  Cloud,
  Code2,
  Gauge,
  Globe2,
  HeartHandshake,
  KeyRound,
  LineChart,
  ShieldCheck,
  Sparkles,
  Terminal,
  Users,
  Zap,
} from 'lucide-react'
import { motion, useReducedMotion } from 'motion/react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'
import { CopyButton } from '@/components/copy-button'
import { Footer } from '@/components/layout/components/footer'
import { Button } from '@/components/ui/button'
import { getLobeIcon } from '@/lib/lobe-icon'

import { getDefaultFeatures, getDefaultStats } from '../constants'
import { SongsongLandingHeader } from './songsong-landing-header'

import '@/styles/songsong-landing.css'

const PROTOCOL_DEMOS = [
  {
    id: 'chat',
    label: 'Chat',
    path: '/v1/chat/completions',
    latency: '86 ms',
    tokens: '28 TOKENS',
    cost: '$0.00042',
    code: `curl -X POST /v1/chat/completions \\
  -H "Authorization: Bearer $SONGSONG_KEY" \\
  -d '{
    "model": "gpt-5.2",
    "messages": [{"role": "user", "content": "Hello"}]
  }'`,
    response: `{
  "content": "Hello! How can I help?",
  "finish_reason": "stop"
}`,
  },
  {
    id: 'responses',
    label: 'Responses',
    path: '/v1/responses',
    latency: '92 ms',
    tokens: '31 TOKENS',
    cost: '$0.00048',
    code: `curl -X POST /v1/responses \\
  -H "Authorization: Bearer $SONGSONG_KEY" \\
  -d '{
    "model": "gpt-5.2",
    "input": "Hello"
  }'`,
    response: `{
  "status": "completed",
  "output_text": "Hello! How can I help?"
}`,
  },
  {
    id: 'claude',
    label: 'Claude',
    path: '/v1/messages',
    latency: '110 ms',
    tokens: '26 TOKENS',
    cost: '$0.00039',
    code: `curl -X POST /v1/messages \\
  -H "x-api-key: $SONGSONG_KEY" \\
  -d '{
    "model": "claude-sonnet-4-6",
    "messages": [{"role": "user", "content": "Hello"}]
  }'`,
    response: `{
  "type": "message",
  "content": [{"type": "text", "text": "Hello!"}]
}`,
  },
  {
    id: 'gemini',
    label: 'Gemini',
    path: '/v1beta/models/gemini:generateContent',
    latency: '104 ms',
    tokens: '24 TOKENS',
    cost: '$0.00035',
    code: `curl -X POST /v1beta/models/gemini:generateContent \\
  -H "x-goog-api-key: $SONGSONG_KEY" \\
  -d '{
    "contents": [{"parts": [{"text": "Hello"}]}]
  }'`,
    response: `{
  "candidates": [{"content": {"text": "Hello!"}}]
}`,
  },
] as const

const FEATURE_MODELS = [
  'OpenAI',
  'Claude.Color',
  'Gemini.Color',
  'DeepSeek.Color',
] as const

interface SongsongLandingProps {
  isAuthenticated: boolean
}

export function SongsongLanding(props: SongsongLandingProps) {
  const { t } = useTranslation()
  const reduceMotion = useReducedMotion()
  const [activeProtocol, setActiveProtocol] = useState(0)
  const [demoPaused, setDemoPaused] = useState(false)
  const stats = getDefaultStats(t)
  const features = getDefaultFeatures(t)
  const primaryHref = props.isAuthenticated ? '/dashboard' : '/sign-up'
  const primaryLabel = props.isAuthenticated
    ? t('Go to Dashboard')
    : t('Get Started')
  const activeDemo = PROTOCOL_DEMOS[activeProtocol]
  const endpoint = `${window.location.origin}/v1`
  const coreFeatures = features.slice(0, 4)
  const supportFeatures = features.slice(4)
  const featureIcons = [Zap, ShieldCheck, Globe2, Code2]
  const supportIcons = [Gauge, LineChart, Users, HeartHandshake]
  const applicationIcons = [Sparkles, Braces, Code2, Terminal]
  const applicationNames = [
    'Cherry Studio',
    'CC Switch',
    'Claude Code',
    'Cursor · Codex',
  ]
  const trustItems = [
    { label: t('Secure & Reliable'), icon: ShieldCheck },
    { label: t('Transparent Billing'), icon: LineChart },
    { label: t('Global Coverage'), icon: Zap },
  ]
  const steps = [
    {
      title: t('Configure'),
      description: t(
        'Add your API keys, set up channels and configure access permissions'
      ),
      icon: KeyRound,
    },
    {
      title: t('Connect'),
      description: t(
        'Connect through OpenAI, Claude, Gemini, and other compatible API routes'
      ),
      icon: Cable,
    },
    {
      title: t('Monitor'),
      description: t(
        'Track usage, costs and performance with real-time analytics'
      ),
      icon: ChartNoAxesCombined,
    },
  ]
  const teamFeatures = [
    {
      title: t('Self-hosted deployment'),
      description: t('Keep your gateway and data under your control.'),
      icon: Cloud,
    },
    {
      title: t('Flexible access control'),
      description: t('Give every member the right level of access.'),
      icon: Users,
    },
    {
      title: t('Real-time usage insights'),
      description: t('Understand usage, latency and cost as they happen.'),
      icon: ChartNoAxesCombined,
    },
  ]

  useEffect(() => {
    if (reduceMotion || demoPaused) return
    const timer = window.setInterval(() => {
      setActiveProtocol((current) => (current + 1) % PROTOCOL_DEMOS.length)
    }, 5000)
    return () => window.clearInterval(timer)
  }, [demoPaused, reduceMotion])

  return (
    <div id='top' className='songsong-landing'>
      <div className='ss-page-atmosphere' aria-hidden='true'>
        <i className='ss-aurora' />
        <i className='ss-beam' />
        <i className='ss-particles' />
        <i className='ss-orb ss-orb--one' />
        <i className='ss-orb ss-orb--two' />
        <i className='ss-orb ss-orb--three' />
        <i className='ss-orb ss-orb--four' />
        <svg
          className='ss-fluid'
          viewBox='0 0 1440 1000'
          fill='none'
          preserveAspectRatio='xMidYMid slice'
        >
          <defs>
            <linearGradient
              id='ss-veil'
              x1='-80'
              y1='960'
              x2='1520'
              y2='300'
              gradientUnits='userSpaceOnUse'
            >
              <stop offset='0%' stopColor='#4E47E5' stopOpacity='0' />
              <stop offset='26%' stopColor='#4E47E5' stopOpacity='0.1' />
              <stop offset='58%' stopColor='#2864E8' stopOpacity='0.13' />
              <stop offset='86%' stopColor='#30D3BE' stopOpacity='0.16' />
              <stop offset='100%' stopColor='#30D3BE' stopOpacity='0' />
            </linearGradient>
            <linearGradient
              id='ss-flow-a'
              x1='-80'
              y1='900'
              x2='1520'
              y2='300'
              gradientUnits='userSpaceOnUse'
            >
              <stop offset='0%' stopColor='#4E47E5' stopOpacity='0' />
              <stop offset='22%' stopColor='#4E47E5' stopOpacity='0.26' />
              <stop offset='54%' stopColor='#2864E8' stopOpacity='0.56' />
              <stop offset='82%' stopColor='#30D3BE' stopOpacity='0.68' />
              <stop offset='100%' stopColor='#30D3BE' stopOpacity='0' />
            </linearGradient>
            <linearGradient
              id='ss-flow-b'
              x1='-60'
              y1='800'
              x2='1520'
              y2='230'
              gradientUnits='userSpaceOnUse'
            >
              <stop offset='0%' stopColor='#30D3BE' stopOpacity='0' />
              <stop offset='30%' stopColor='#30D3BE' stopOpacity='0.24' />
              <stop offset='64%' stopColor='#2864E8' stopOpacity='0.4' />
              <stop offset='100%' stopColor='#4E47E5' stopOpacity='0' />
            </linearGradient>
            <linearGradient
              id='ss-flow-c'
              x1='-40'
              y1='980'
              x2='1520'
              y2='360'
              gradientUnits='userSpaceOnUse'
            >
              <stop offset='0%' stopColor='#FFFFFF' stopOpacity='0' />
              <stop offset='34%' stopColor='#7FD8FF' stopOpacity='0.26' />
              <stop offset='72%' stopColor='#FFFFFF' stopOpacity='0.32' />
              <stop offset='100%' stopColor='#FFFFFF' stopOpacity='0' />
            </linearGradient>
            <linearGradient
              id='ss-pulse'
              x1='-60'
              y1='800'
              x2='1520'
              y2='230'
              gradientUnits='userSpaceOnUse'
            >
              <stop offset='0%' stopColor='#30D3BE' stopOpacity='0' />
              <stop offset='40%' stopColor='#5EEAD4' stopOpacity='0.75' />
              <stop offset='76%' stopColor='#FFFFFF' stopOpacity='0.9' />
              <stop offset='100%' stopColor='#FFFFFF' stopOpacity='0' />
            </linearGradient>
            <radialGradient id='ss-node-core' cx='35%' cy='30%' r='70%'>
              <stop offset='0%' stopColor='#FFFFFF' stopOpacity='0.8' />
              <stop offset='48%' stopColor='#30D3BE' stopOpacity='0.26' />
              <stop offset='100%' stopColor='#2864E8' stopOpacity='0.3' />
            </radialGradient>
          </defs>
          {/* 底层柔光面：左侧宽、向右收窄，暗示多路流量汇聚 */}
          <path
            d='M -80 900 C 200 820, 420 880, 700 700 C 960 530, 1180 420, 1520 300 L 1520 402 C 1180 522, 960 632, 700 802 C 420 982, 200 922, -80 1002 Z'
            fill='url(#ss-veil)'
          />
          {/* 三条等距流线 */}
          <path
            d='M -80 900 C 200 820, 420 880, 700 700 C 960 530, 1180 420, 1520 300'
            stroke='url(#ss-flow-a)'
            strokeWidth='2.2'
            strokeLinecap='round'
          />
          <path
            d='M -60 800 C 240 720, 480 790, 740 600 C 1000 420, 1220 320, 1520 230'
            stroke='url(#ss-flow-b)'
            strokeWidth='1.5'
            strokeLinecap='round'
          />
          <path
            d='M -40 980 C 280 900, 520 940, 800 760 C 1040 600, 1260 480, 1520 360'
            stroke='url(#ss-flow-c)'
            strokeWidth='1'
            strokeLinecap='round'
          />
          {/* 流动光点：沿中间流线滑动，表示实时请求 */}
          <path
            className='ss-fluid-pulse'
            d='M -60 800 C 240 720, 480 790, 740 600 C 1000 420, 1220 320, 1520 230'
            stroke='url(#ss-pulse)'
            strokeWidth='2.6'
            strokeLinecap='round'
            strokeDasharray='1.5 26'
            fill='none'
          />
          {/* 汇聚节点 */}
          <circle cx='700' cy='700' r='2.6' fill='#30D3BE' opacity='0.7' />
          <circle className='ss-fluid-node' cx='960' cy='530' r='3.2' fill='#30D3BE' />
          <circle className='ss-fluid-node' cx='1220' cy='404' r='2.4' fill='#5EEAD4' />
          <circle
            className='ss-fluid-node'
            cx='1340'
            cy='352'
            r='7'
            fill='url(#ss-node-core)'
            stroke='#30D3BE'
            strokeOpacity='0.32'
            strokeWidth='1'
          />
        </svg>
      </div>
      <SongsongLandingHeader isAuthenticated={props.isAuthenticated} />

      <main>
        <section className='ss-hero' aria-labelledby='ss-hero-title'>
          <div className='ss-shell ss-hero-grid'>
            <motion.div
              className='ss-hero-copy'
              initial={reduceMotion ? false : { opacity: 0, y: 24 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ duration: 0.75, ease: [0.16, 1, 0.3, 1] }}
            >
              <span className='ss-eyebrow'>
                <Sparkles aria-hidden='true' /> {t('AI API GATEWAY')}
              </span>
              <h1 id='ss-hero-title'>
                {t('One connection,')}
                <span>{t('Global models, smoothly connected')}</span>
              </h1>
              <p className='ss-hero-description'>
                {t(
                  'Connect OpenAI, Claude and Gemini through their native protocols with zero refactoring. Access clear, stable, low-latency model capacity like a utility.'
                )}
              </p>

              <div className='ss-endpoint'>
                <span>ENDPOINT</span>
                <code title={endpoint}>{endpoint}</code>
                <CopyButton
                  value={endpoint}
                  size='sm'
                  className='ss-copy-button'
                  iconClassName='size-3.5'
                  tooltip={t('Copy URL')}
                  aria-label={t('Copy URL')}
                />
              </div>

              <div className='ss-hero-actions'>
                <Button
                  className='ss-primary-button ss-primary-button--large'
                  render={<Link to={primaryHref} />}
                >
                  {primaryLabel}
                  <ArrowRight aria-hidden='true' />
                </Button>
                <Button
                  variant='outline'
                  className='ss-secondary-button ss-primary-button--large'
                  render={<Link to='/pricing' />}
                >
                  {t('View Pricing')}
                </Button>
              </div>

              <div className='ss-trust-row'>
                {trustItems.map((item) => {
                  const Icon = item.icon
                  return (
                    <span key={item.label}>
                      <Icon aria-hidden='true' />
                      {item.label}
                    </span>
                  )
                })}
              </div>

              <div className='ss-applications'>
                <div>
                  <strong>{t('Supported Applications')}</strong>
                  <span>{t('One integration for your favorite AI tools')}</span>
                </div>
                <div className='ss-application-list'>
                  {applicationNames.map((name, index) => {
                    const Icon = applicationIcons[index]
                    return (
                      <span key={name}>
                        <Icon aria-hidden='true' /> {name}
                      </span>
                    )
                  })}
                </div>
              </div>
            </motion.div>

            <motion.div
              className='ss-demo-wrap'
              initial={
                reduceMotion ? false : { opacity: 0, y: 28, scale: 0.98 }
              }
              animate={{ opacity: 1, y: 0, scale: 1 }}
              transition={{
                duration: 0.85,
                delay: reduceMotion ? 0 : 0.16,
                ease: [0.16, 1, 0.3, 1],
              }}
            >
              <div className='ss-demo-glow' aria-hidden='true' />
              <div
                className='ss-api-demo'
                aria-label={t('API Request Preview')}
                onMouseEnter={() => setDemoPaused(true)}
                onMouseLeave={() => setDemoPaused(false)}
                onFocusCapture={() => setDemoPaused(true)}
                onBlurCapture={() => setDemoPaused(false)}
              >
                <div className='ss-demo-header'>
                  <div
                    className='ss-demo-tabs'
                    role='tablist'
                    aria-label='API protocols'
                  >
                    {PROTOCOL_DEMOS.map((demo, index) => (
                      <Button
                        key={demo.id}
                        id={`ss-protocol-tab-${demo.id}`}
                        type='button'
                        variant='ghost'
                        role='tab'
                        aria-selected={activeProtocol === index}
                        aria-controls='ss-protocol-panel'
                        tabIndex={activeProtocol === index ? 0 : -1}
                        className='ss-demo-tab'
                        onClick={() => setActiveProtocol(index)}
                        onKeyDown={(event) => {
                          if (
                            event.key !== 'ArrowRight' &&
                            event.key !== 'ArrowLeft'
                          ) {
                            return
                          }
                          event.preventDefault()
                          const direction = event.key === 'ArrowRight' ? 1 : -1
                          const next =
                            (index + direction + PROTOCOL_DEMOS.length) %
                            PROTOCOL_DEMOS.length
                          setActiveProtocol(next)
                          document
                            .querySelector<HTMLElement>(
                              `#ss-protocol-tab-${PROTOCOL_DEMOS[next].id}`
                            )
                            ?.focus()
                        }}
                      >
                        {demo.label}
                      </Button>
                    ))}
                  </div>
                  <span className='ss-demo-status'>
                    <i aria-hidden='true' /> 200 OK
                  </span>
                </div>

                <div className='ss-demo-endpoint'>
                  <span>POST</span>
                  <code>{activeDemo.path}</code>
                  <Bot aria-hidden='true' />
                </div>

                <motion.div
                  key={activeDemo.id}
                  id='ss-protocol-panel'
                  role='tabpanel'
                  aria-labelledby={`ss-protocol-tab-${activeDemo.id}`}
                  className='ss-demo-panel'
                  initial={reduceMotion ? false : { opacity: 0, y: 5 }}
                  animate={{ opacity: 1, y: 0 }}
                  transition={{ duration: 0.25 }}
                >
                  <span className='ss-code-label'>REQUEST</span>
                  <pre className='ss-demo-code'>
                    <code>{activeDemo.code}</code>
                  </pre>
                  <span className='ss-code-label'>RESPONSE</span>
                  <pre className='ss-demo-response'>
                    <code>{activeDemo.response}</code>
                  </pre>
                </motion.div>

                <div className='ss-demo-metrics'>
                  <span>
                    TTFT <strong>{activeDemo.latency}</strong>
                  </span>
                  <span>{activeDemo.tokens}</span>
                  <span>{activeDemo.cost}</span>
                  <span className='ss-stream-status'>
                    <i aria-hidden='true' /> STREAM · SSE
                  </span>
                </div>
              </div>
            </motion.div>
          </div>
        </section>

        <section
          id='models'
          className='ss-stats-section'
          aria-label='Gateway statistics'
        >
          <div className='ss-shell ss-stats-grid'>
            {stats.map((stat, index) => (
              <AnimateInView key={stat.description} delay={index * 80}>
                <span className='ss-stat-number'>
                  {stat.value}
                  <em>{stat.suffix}</em>
                </span>
                <span className='ss-stat-label'>{stat.description}</span>
                <i aria-hidden='true'>0{index + 1}</i>
              </AnimateInView>
            ))}
          </div>
        </section>

        <section id='services' className='ss-section'>
          <div className='ss-shell'>
            <AnimateInView className='ss-section-heading'>
              <span className='ss-section-kicker'>{t('Core Features')}</span>
              <h2>
                {t('Built for developers,')}
                <br />
                <span>{t('designed for scale')}</span>
              </h2>
              <p>
                {t(
                  'Everything you need to route, observe and scale AI workloads from one place.'
                )}
              </p>
            </AnimateInView>

            <div className='ss-feature-grid'>
              {coreFeatures.map((feature, index) => {
                const Icon = featureIcons[index]
                return (
                  <AnimateInView
                    key={feature.title}
                    className={`ss-feature-card ss-feature-card--${index + 1}`}
                    delay={index * 70}
                  >
                    <div className='ss-feature-topline'>
                      <span>0{index + 1}</span>
                      <Icon aria-hidden='true' />
                    </div>
                    <h3>{feature.title}</h3>
                    <p>{feature.description}</p>

                    {index === 0 && (
                      <div className='ss-model-cloud' aria-hidden='true'>
                        {FEATURE_MODELS.map((model) => (
                          <span key={model}>
                            {getLobeIcon(model, 22)}
                            {model.replace('.Color', '')}
                          </span>
                        ))}
                      </div>
                    )}
                    {index === 1 && (
                      <div className='ss-security-visual' aria-hidden='true'>
                        <div>
                          <ShieldCheck />
                        </div>
                        <span>
                          <Check /> RBAC
                        </span>
                        <span>
                          <Check /> TLS
                        </span>
                      </div>
                    )}
                    {index === 2 && (
                      <div className='ss-route-visual' aria-hidden='true'>
                        <span>SGP</span>
                        <i />
                        <Globe2 />
                        <i />
                        <span>SFO</span>
                      </div>
                    )}
                    {index === 3 && (
                      <pre className='ss-feature-code' aria-hidden='true'>
                        <code>{`const client = new OpenAI({
  baseURL: "${endpoint}",
  apiKey: process.env.SONGSONG_KEY
})`}</code>
                      </pre>
                    )}
                  </AnimateInView>
                )
              })}
            </div>

            <div className='ss-support-grid'>
              {supportFeatures.map((feature, index) => {
                const Icon = supportIcons[index]
                return (
                  <AnimateInView key={feature.title} delay={index * 70}>
                    <Icon aria-hidden='true' />
                    <h3>{feature.title}</h3>
                    <p>{feature.description}</p>
                  </AnimateInView>
                )
              })}
            </div>
          </div>
        </section>

        <section id='integration' className='ss-section ss-steps-section'>
          <div className='ss-shell'>
            <AnimateInView className='ss-section-heading ss-section-heading--center'>
              <span className='ss-section-kicker'>{t('How It Works')}</span>
              <h2>{t('Three steps to get started')}</h2>
              <p>{t('From first key to production traffic in minutes.')}</p>
            </AnimateInView>
            <div className='ss-steps-grid'>
              {steps.map((step, index) => {
                const Icon = step.icon
                return (
                  <AnimateInView key={step.title} delay={index * 90}>
                    <div className='ss-step-topline'>
                      <span>
                        <Icon aria-hidden='true' />
                      </span>
                      <i>0{index + 1}</i>
                    </div>
                    <h3>{step.title}</h3>
                    <p>{step.description}</p>
                    <Link
                      to={primaryHref}
                      className='ss-step-link'
                      aria-label={`${primaryLabel}: ${step.title}`}
                    >
                      <ArrowUpRight aria-hidden='true' />
                    </Link>
                  </AnimateInView>
                )
              })}
            </div>
          </div>
        </section>

        <section id='about' className='ss-section ss-team-section'>
          <div className='ss-shell'>
            <AnimateInView className='ss-team-panel' animation='scale-in'>
              <div className='ss-team-copy'>
                <span className='ss-section-kicker'>
                  {t('For teams building with AI')}
                </span>
                <h2>{t('A reliable foundation for every AI product')}</h2>
                <p>
                  {t(
                    'Deploy your way, manage access with confidence, and give every team a clear view of usage and cost.'
                  )}
                </p>
                <Button
                  className='ss-primary-button ss-primary-button--large'
                  render={<Link to={primaryHref} />}
                >
                  {primaryLabel}
                  <ArrowRight aria-hidden='true' />
                </Button>
              </div>
              <div className='ss-team-features'>
                {teamFeatures.map((feature) => {
                  const Icon = feature.icon
                  return (
                    <div key={feature.title}>
                      <span>
                        <Icon aria-hidden='true' />
                      </span>
                      <div>
                        <h3>{feature.title}</h3>
                        <p>{feature.description}</p>
                      </div>
                    </div>
                  )
                })}
              </div>
            </AnimateInView>
          </div>
        </section>

        <section className='ss-final-cta'>
          <div className='ss-shell'>
            <AnimateInView animation='scale-in'>
              <span className='ss-eyebrow'>
                <Sparkles aria-hidden='true' /> SONGSONG AI
              </span>
              <h2>
                {t('Ready to simplify')}
                <span>{t('your AI integration?')}</span>
              </h2>
              <p>
                {t(
                  'Deploy your own gateway and start routing requests through your configured upstream services.'
                )}
              </p>
              <div>
                <Button
                  className='ss-primary-button ss-primary-button--large'
                  render={<Link to={primaryHref} />}
                >
                  {primaryLabel}
                  <ArrowRight aria-hidden='true' />
                </Button>
                <Button
                  variant='outline'
                  className='ss-secondary-button ss-primary-button--large'
                  render={<Link to='/pricing' />}
                >
                  {t('View Pricing')}
                </Button>
              </div>
            </AnimateInView>
          </div>
        </section>
      </main>

      <Footer name='songsong 松松' className='ss-project-footer' />
    </div>
  )
}
