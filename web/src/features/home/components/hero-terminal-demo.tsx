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
import { useState, useEffect, useMemo, useRef, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { cn } from '@/lib/utils'

type AccentTone = 'blue' | 'mint' | 'indigo' | 'cyan'

interface ApiDemoConfig {
  id: string
  label: string
  method: 'POST' | 'GET'
  endpoint: string
  headers: string[]
  request: string[]
  response: string[]
  tokens: number
  latency: number
  accent: AccentTone
}

const ACCENT_CLASSES: Record<
  AccentTone,
  {
    activeText: string
    activeBorder: string
    badge: string
  }
> = {
  blue: {
    activeText: 'text-[#2864e8] dark:text-[#6698ff]',
    activeBorder: 'border-[#2864e8] dark:border-[#6698ff]',
    badge:
      'bg-[#2864e8]/10 text-[#2864e8] dark:bg-[#2864e8]/20 dark:text-[#7da8ff]',
  },
  mint: {
    activeText: 'text-[#0e9f8e] dark:text-[#30d3be]',
    activeBorder: 'border-[#15b8a6] dark:border-[#30d3be]',
    badge:
      'bg-[#30d3be]/14 text-[#0d9488] dark:bg-[#30d3be]/16 dark:text-[#30d3be]',
  },
  indigo: {
    activeText: 'text-[#4e47e5] dark:text-[#9c97ff]',
    activeBorder: 'border-[#4e47e5] dark:border-[#9c97ff]',
    badge:
      'bg-[#4e47e5]/10 text-[#4e47e5] dark:bg-[#4e47e5]/22 dark:text-[#a8a4ff]',
  },
  cyan: {
    activeText: 'text-[#0284c7] dark:text-[#38bdf8]',
    activeBorder: 'border-[#0284c7] dark:border-[#38bdf8]',
    badge:
      'bg-[#0284c7]/10 text-[#0284c7] dark:bg-[#38bdf8]/16 dark:text-[#38bdf8]',
  },
}

const API_DEMOS: ApiDemoConfig[] = [
  {
    id: 'gpt-chat',
    label: 'Chat',
    method: 'POST',
    endpoint: '/v1/chat/completions',
    headers: ['"Authorization: Bearer sk-rain-••••"'],
    request: [
      '"model": "gpt-5.4",',
      '"messages": [',
      '  { "role": "user", "content": "..." }',
      ']',
    ],
    response: [
      '{',
      '  "choices": [{ "message": { "content": <text> } }],',
      '  "usage": { "total_tokens": <tokens> }',
      '}',
    ],
    tokens: 27,
    latency: 114,
    accent: 'blue',
  },
  {
    id: 'responses',
    label: 'Responses',
    method: 'POST',
    endpoint: '/v1/responses',
    headers: ['"Authorization: Bearer sk-rain-••••"'],
    request: ['"model": "gpt-5.4",', '"input": "..."'],
    response: [
      '{',
      '  "output": [{ "type": "output_text", "text": <text> }],',
      '  "usage": { "total_tokens": <tokens> }',
      '}',
    ],
    tokens: 31,
    latency: 126,
    accent: 'mint',
  },
  {
    id: 'claude',
    label: 'Claude',
    method: 'POST',
    endpoint: '/v1/messages',
    headers: ['"x-api-key: sk-rain-••••"', '"anthropic-version: 2023-06-01"'],
    request: [
      '"model": "claude-sonnet-4-6",',
      '"max_tokens": 1024,',
      '"messages": [',
      '  { "role": "user", "content": "..." }',
      ']',
    ],
    response: [
      '{',
      '  "content": [{ "type": "text", "text": <text> }],',
      '  "usage": { "input_tokens": <in>, "output_tokens": <out> }',
      '}',
    ],
    tokens: 29,
    latency: 118,
    accent: 'indigo',
  },
  {
    id: 'gemini',
    label: 'Gemini',
    method: 'POST',
    endpoint: '/v1beta/models/gemini-3.1-pro:generateContent',
    headers: ['"x-goog-api-key: sk-rain-••••"'],
    request: [
      '"contents": [',
      '  { "role": "user",',
      '    "parts": [{ "text": "..." }] }',
      ']',
    ],
    response: [
      '{',
      '  "candidates": [{ "content": { "parts": [{ "text": <text> }] } }],',
      '  "usageMetadata": { "totalTokenCount": <tokens> }',
      '}',
    ],
    tokens: 25,
    latency: 93,
    accent: 'cyan',
  },
]

const CYCLE_INTERVAL = 4800
const TRANSITION_MS = 200

interface HeroTerminalDemoProps {
  className?: string
  baseUrl?: string
}

function buildCurlText(demo: ApiDemoConfig, baseUrl: string): string {
  const fullUrl = `${baseUrl}${demo.endpoint}`
  const headerLines = demo.headers.map((h) => `  -H ${h} \\`).join('\n')
  const bodyLines = demo.request.map((l) => `    ${l}`).join('\n')
  return `curl -X ${demo.method} "${fullUrl}" \\\n${headerLines}\n  -d '{\n${bodyLines}\n  }'`
}

export function HeroTerminalDemo(props: HeroTerminalDemoProps) {
  const { t } = useTranslation()
  const [activeIndex, setActiveIndex] = useState(0)
  const [transitioning, setTransitioning] = useState(false)
  const intervalRef = useRef<ReturnType<typeof setInterval>>(undefined)
  const timeoutRef = useRef<ReturnType<typeof setTimeout>>(undefined)

  useEffect(() => {
    const mq = window.matchMedia('(prefers-reduced-motion: reduce)')
    if (mq.matches) return

    intervalRef.current = setInterval(() => {
      setTransitioning(true)
      timeoutRef.current = setTimeout(() => {
        setActiveIndex((prev) => (prev + 1) % API_DEMOS.length)
        setTransitioning(false)
      }, TRANSITION_MS)
    }, CYCLE_INTERVAL)

    return () => {
      if (intervalRef.current) clearInterval(intervalRef.current)
      if (timeoutRef.current) clearTimeout(timeoutRef.current)
    }
  }, [])

  const handleSelect = (index: number) => {
    if (index === activeIndex) return
    if (intervalRef.current) clearInterval(intervalRef.current)
    if (timeoutRef.current) clearTimeout(timeoutRef.current)
    setTransitioning(true)
    timeoutRef.current = setTimeout(() => {
      setActiveIndex(index)
      setTransitioning(false)
    }, TRANSITION_MS)
  }

  const demo = API_DEMOS[activeIndex]
  const accent = ACCENT_CLASSES[demo.accent]
  const resolvedBaseUrl = props.baseUrl || 'https://smartrainai.xyz'
  const fullCurlText = useMemo(
    () => buildCurlText(demo, resolvedBaseUrl),
    [demo, resolvedBaseUrl]
  )

  return (
    <div className={cn('mx-auto w-full max-w-2xl', props.className)}>
      <div className='rain-glass-card overflow-hidden rounded-3xl'>
        {/* Protocol Tab Strip */}
        <div className='border-border/50 flex items-center gap-1 border-b px-3 sm:gap-1.5 sm:px-4'>
          {API_DEMOS.map((item, index) => {
            const tone = ACCENT_CLASSES[item.accent]
            const isActive = index === activeIndex
            return (
              <button
                key={item.id}
                type='button'
                onClick={() => handleSelect(index)}
                className={cn(
                  'relative -mb-px flex items-center gap-1.5 border-b-2 px-3 py-3 font-mono text-xs font-semibold tracking-wide transition-colors',
                  isActive
                    ? `${tone.activeBorder} ${tone.activeText}`
                    : 'text-muted-foreground hover:text-foreground border-transparent'
                )}
              >
                {item.label}
              </button>
            )
          })}
          <div className='ml-auto flex items-center gap-2 pr-2'>
            <span className='inline-block size-2 rounded-full bg-[#30d3be] shadow-[0_0_10px_rgba(48,211,190,0.55)]' />
            <span className='text-muted-foreground font-mono text-xs tracking-wider uppercase'>
              200 OK
            </span>
          </div>
        </div>

        {/* Endpoint + 1-Click Copy cURL Row */}
        <div className='border-border/45 bg-muted/25 flex items-center justify-between gap-2.5 border-b px-5 py-2.5'>
          <div className='flex min-w-0 items-center gap-2.5'>
            <span
              className={cn(
                'shrink-0 rounded-md px-2 py-0.5 font-mono text-xs font-semibold tracking-wider',
                accent.badge
              )}
            >
              {demo.method}
            </span>
            <code
              className={cn(
                'text-foreground/85 truncate font-mono text-xs transition-opacity duration-200',
                transitioning ? 'opacity-0' : 'opacity-100'
              )}
            >
              {demo.endpoint}
            </code>
          </div>
          <CopyButton
            value={fullCurlText}
            variant='ghost'
            size='sm'
            tooltip={t('Copy to clipboard')}
            successTooltip={t('Copied!')}
            className='text-muted-foreground hover:text-foreground h-7 rounded-lg px-2 font-mono text-xs'
            iconClassName='size-3.5'
          />
        </div>

        {/* Request & Response Panes */}
        <div className='grid h-[400px] grid-rows-[235px_minmax(0,1fr)] font-mono text-[12.5px] leading-[1.55]'>
          <RequestBlock
            demo={demo}
            baseUrl={resolvedBaseUrl}
            transitioning={transitioning}
          />
          <ResponseBlock demo={demo} transitioning={transitioning} />
        </div>

        {/* Legible WCAG AA Telemetry Footer */}
        <div className='border-border/45 bg-muted/30 flex items-center justify-between border-t px-5 py-3'>
          <div className='text-muted-foreground flex items-center gap-3 font-mono text-xs tabular-nums'>
            <span>
              TTFT{' '}
              <strong className='text-foreground font-semibold'>
                {demo.latency} ms
              </strong>
            </span>
            <span className='bg-foreground/20 size-1 rounded-full' />
            <span>{demo.tokens} TOKENS</span>
            <span className='bg-foreground/20 size-1 rounded-full' />
            <span>${(demo.tokens * 0.00003).toFixed(5)}</span>
          </div>
          <span className='text-muted-foreground font-mono text-xs tracking-wider uppercase'>
            STREAM · SSE
          </span>
        </div>
      </div>
    </div>
  )
}

function RequestBlock(props: {
  demo: ApiDemoConfig
  baseUrl: string
  transitioning: boolean
}) {
  return (
    <div className='relative overflow-x-auto px-5 py-4'>
      <SectionLabel>Request</SectionLabel>
      <div
        className={cn(
          'mt-2 transition-opacity duration-200',
          props.transitioning ? 'opacity-0' : 'opacity-100'
        )}
      >
        <CodeLine>
          <Command>curl</Command> <Flag>-X</Flag> <Flag>POST</Flag>{' '}
          <StringText>
            &quot;{props.baseUrl}
            {props.demo.endpoint}&quot;
          </StringText>{' '}
          <Muted>{'\\'}</Muted>
        </CodeLine>
        {props.demo.headers.map((header) => (
          <CodeLine key={header} indent={2}>
            <Flag>-H</Flag> <StringText>{header}</StringText>{' '}
            <Muted>{'\\'}</Muted>
          </CodeLine>
        ))}
        <CodeLine indent={2}>
          <Flag>-d</Flag> <StringText>&apos;{'{'}</StringText>
        </CodeLine>
        {props.demo.request.map((line) => (
          <CodeLine key={`${props.demo.id}-req-${line}`} indent={4}>
            {renderJsonLine(line)}
          </CodeLine>
        ))}
        <CodeLine indent={2}>
          <StringText>{'}'}&apos;</StringText>
        </CodeLine>
      </div>
    </div>
  )
}

function ResponseBlock(props: { demo: ApiDemoConfig; transitioning: boolean }) {
  return (
    <div className='border-border/45 bg-muted/20 relative overflow-x-auto border-t px-5 py-4'>
      <SectionLabel>Response</SectionLabel>
      <div
        className={cn(
          'mt-2 transition-opacity duration-200',
          props.transitioning ? 'opacity-0' : 'opacity-100'
        )}
      >
        {props.demo.response.map((line) => (
          <CodeLine key={`${props.demo.id}-res-${line}`}>
            {renderResponseLine(line, props.demo)}
          </CodeLine>
        ))}
      </div>
    </div>
  )
}

function SectionLabel(props: { children: ReactNode }) {
  return (
    <span className='text-muted-foreground/80 font-mono text-[11px] font-semibold tracking-[0.16em] uppercase'>
      {props.children}
    </span>
  )
}

const STRING_RE = /"[^"]*"/g
const PLACEHOLDER_RE = /<[a-z]+>/gi

function renderJsonLine(line: string): ReactNode {
  if (!line.trim()) return <Muted> </Muted>
  return tokenize(line)
}

function renderResponseLine(line: string, demo: ApiDemoConfig): ReactNode {
  if (!line.trim()) return <Muted> </Muted>

  const segments: ReactNode[] = []
  let cursor = 0
  const matches = [...line.matchAll(PLACEHOLDER_RE)]

  if (matches.length === 0) return tokenize(line)

  for (const match of matches) {
    const start = match.index ?? 0
    if (start > cursor) {
      segments.push(
        <span key={`pre-${cursor}-${start}`}>
          {tokenize(line.slice(cursor, start))}
        </span>
      )
    }
    const placeholder = match[0]
    const phKey = `ph-${start}-${placeholder}`
    if (placeholder === '<text>') {
      segments.push(
        <Accent key={phKey} accent={demo.accent}>
          {`"${truncateResponse(demo)}"`}
        </Accent>
      )
    } else if (placeholder === '<tokens>') {
      segments.push(<NumberText key={phKey}>{demo.tokens}</NumberText>)
    } else if (placeholder === '<in>') {
      segments.push(
        <NumberText key={phKey}>{Math.floor(demo.tokens * 0.4)}</NumberText>
      )
    } else if (placeholder === '<out>') {
      segments.push(
        <NumberText key={phKey}>{Math.ceil(demo.tokens * 0.6)}</NumberText>
      )
    } else {
      segments.push(<Muted key={phKey}>{placeholder}</Muted>)
    }
    cursor = start + placeholder.length
  }

  if (cursor < line.length) {
    segments.push(<span key='tail'>{tokenize(line.slice(cursor))}</span>)
  }

  return segments
}

function truncateResponse(demo: ApiDemoConfig): string {
  const map: Record<string, string> = {
    'gpt-chat': 'Chat request routed.',
    responses: 'Response stream ready.',
    claude: 'Claude message routed.',
    gemini: 'Gemini request served.',
  }
  return map[demo.id] ?? '...'
}

function tokenize(input: string): ReactNode {
  const segments: ReactNode[] = []
  let cursor = 0
  const matches = [...input.matchAll(STRING_RE)]

  for (const match of matches) {
    const start = match.index ?? 0
    if (start > cursor) {
      segments.push(
        <Muted key={`m-${cursor}-${start}`}>{input.slice(cursor, start)}</Muted>
      )
    }
    const text = match[0]
    const after = input.slice(start + text.length).trimStart()
    const isKey = after.startsWith(':')
    if (isKey) {
      segments.push(<Key key={`k-${start}-${text}`}>{text}</Key>)
    } else {
      segments.push(<StringText key={`s-${start}-${text}`}>{text}</StringText>)
    }
    cursor = start + text.length
  }

  if (cursor < input.length) {
    segments.push(<Muted key='tail'>{input.slice(cursor)}</Muted>)
  }

  return segments
}

function CodeLine(props: { children: ReactNode; indent?: number }) {
  return (
    <div className='break-words whitespace-pre-wrap'>
      {props.indent ? (
        <span
          aria-hidden
          className='inline-block'
          style={{ width: `${props.indent}ch` }}
        />
      ) : null}
      {props.children}
    </div>
  )
}

function Command(props: { children: ReactNode }) {
  return (
    <span className='font-semibold text-[#0d9488] dark:text-[#30d3be]'>
      {props.children}
    </span>
  )
}

function Flag(props: { children: ReactNode }) {
  return (
    <span className='text-[#2864e8] dark:text-[#6e9eff]'>{props.children}</span>
  )
}

function Key(props: { children: ReactNode }) {
  return (
    <span className='text-[#0e152b] dark:text-[#9ec5ff]'>{props.children}</span>
  )
}

function StringText(props: { children: ReactNode }) {
  return (
    <span className='text-[#4e47e5] dark:text-[#a8a4ff]'>{props.children}</span>
  )
}

function NumberText(props: { children: ReactNode }) {
  return (
    <span className='font-semibold text-[#0d9488] dark:text-[#30d3be]'>
      {props.children}
    </span>
  )
}

function Muted(props: { children: ReactNode }) {
  return <span className='text-muted-foreground'>{props.children}</span>
}

function Accent(props: { children: ReactNode; accent: AccentTone }) {
  const tone = ACCENT_CLASSES[props.accent]
  return (
    <span className={cn('font-semibold', tone.activeText)}>
      {props.children}
    </span>
  )
}
