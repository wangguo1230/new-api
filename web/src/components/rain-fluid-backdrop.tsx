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
import { useId } from 'react'

import { cn } from '@/lib/utils'

export interface RainFluidBackdropProps {
  className?: string
  variant?: 'canvas' | 'hero' | 'page' | 'panel'
}

/**
 * RainAI signature seamless fluid canvas:
 * Continuous, feather-masked translucent silk waves, glowing data filaments,
 * and soft 2D water-droplet light refractions with zero hard section seams.
 */
export function RainFluidBackdrop(props: RainFluidBackdropProps) {
  const rawId = useId().replaceAll(':', '')
  const variant = props.variant ?? 'canvas'
  const ribbonPrimaryId = `rain-ribbon-p-${rawId}`
  const ribbonSecondaryId = `rain-ribbon-s-${rawId}`
  const streamStroke1Id = `rain-stream-1-${rawId}`
  const streamStroke2Id = `rain-stream-2-${rawId}`
  const midRibbonId = `rain-mid-ribbon-${rawId}`
  const midStrokeId = `rain-mid-stroke-${rawId}`
  const dropletGradId = `rain-droplet-${rawId}`

  if (variant === 'panel') {
    return (
      <div
        aria-hidden='true'
        className={cn(
          'pointer-events-none absolute inset-0 -z-10 overflow-hidden select-none',
          props.className
        )}
      >
        <div
          className='absolute -top-24 -right-16 h-72 w-96 rounded-full opacity-25 blur-[90px] dark:opacity-35'
          style={{
            background: 'radial-gradient(circle, #30d3be 0%, transparent 72%)',
          }}
        />
        <div
          className='absolute -bottom-28 -left-16 h-72 w-96 rounded-full opacity-20 blur-[95px] dark:opacity-30'
          style={{
            background: 'radial-gradient(circle, #2864e8 0%, transparent 72%)',
          }}
        />
        <svg
          className='absolute inset-0 h-full w-full [mask-image:radial-gradient(ellipse_85%_80%_at_55%_55%,black_25%,transparent_95%)] opacity-75 dark:opacity-85'
          viewBox='0 0 1200 420'
          fill='none'
          preserveAspectRatio='xMidYMid slice'
        >
          <defs>
            <linearGradient
              id={ribbonPrimaryId}
              x1='40'
              y1='340'
              x2='1160'
              y2='80'
              gradientUnits='userSpaceOnUse'
            >
              <stop offset='0%' stopColor='#4E47E5' stopOpacity='0' />
              <stop offset='28%' stopColor='#4E47E5' stopOpacity='0.12' />
              <stop offset='62%' stopColor='#2864E8' stopOpacity='0.18' />
              <stop offset='88%' stopColor='#30D3BE' stopOpacity='0.14' />
              <stop offset='100%' stopColor='#30D3BE' stopOpacity='0' />
            </linearGradient>
            <linearGradient
              id={streamStroke1Id}
              x1='40'
              y1='340'
              x2='1160'
              y2='80'
              gradientUnits='userSpaceOnUse'
            >
              <stop offset='0%' stopColor='#4E47E5' stopOpacity='0' />
              <stop offset='30%' stopColor='#2864E8' stopOpacity='0.38' />
              <stop offset='72%' stopColor='#30D3BE' stopOpacity='0.55' />
              <stop offset='100%' stopColor='#30D3BE' stopOpacity='0' />
            </linearGradient>
          </defs>
          <path
            d='M -40 350 C 240 270, 470 365, 730 250 C 930 160, 1080 95, 1240 110 L 1240 175 C 1075 162, 920 228, 725 312 C 460 422, 235 330, -40 405 Z'
            fill={`url(#${ribbonPrimaryId})`}
          />
          <path
            d='M -40 352 C 240 272, 470 365, 730 250 C 930 160, 1080 95, 1240 110'
            stroke={`url(#${streamStroke1Id})`}
            strokeWidth='1.5'
            strokeLinecap='round'
          />
        </svg>
      </div>
    )
  }

  const isFullCanvas = variant === 'canvas'

  return (
    <div
      aria-hidden='true'
      className={cn(
        'pointer-events-none absolute inset-0 z-0 overflow-hidden select-none',
        props.className
      )}
    >
      {/* Whisper-soft feathered architectural coordinate mesh — fades long before any boundary */}
      <div className='absolute inset-x-0 top-0 h-[1080px] bg-[linear-gradient(to_right,var(--border)_1px,transparent_1px),linear-gradient(to_bottom,var(--border)_1px,transparent_1px)] [mask-image:radial-gradient(ellipse_88%_68%_at_52%_20%,black_12%,transparent_86%)] bg-[size:3.75rem_3.75rem] opacity-40 dark:opacity-30' />

      {/* Continuous Ambient Refraction Light Pools (Top → Mid → Horizon) */}
      <div
        className='rain-fluid-drift absolute -top-24 -right-[8%] h-[520px] w-[640px] rounded-full opacity-22 blur-[125px] dark:opacity-32'
        style={{
          background:
            'radial-gradient(circle, rgba(48,211,190,0.75) 0%, rgba(40,100,232,0.35) 45%, transparent 72%)',
        }}
      />
      <div
        className='absolute top-32 -left-[10%] h-[460px] w-[540px] rounded-full opacity-14 blur-[130px] dark:opacity-22'
        style={{
          background:
            'radial-gradient(circle, rgba(78,71,229,0.65) 0%, transparent 72%)',
        }}
      />

      {isFullCanvas && (
        <>
          <div
            className='absolute top-[38%] -left-[8%] h-[540px] w-[620px] rounded-full opacity-14 blur-[135px] dark:opacity-22'
            style={{
              background:
                'radial-gradient(circle, rgba(40,100,232,0.65) 0%, rgba(48,211,190,0.28) 48%, transparent 74%)',
            }}
          />
          <div
            className='absolute top-[64%] -right-[8%] h-[540px] w-[620px] rounded-full opacity-15 blur-[135px] dark:opacity-24'
            style={{
              background:
                'radial-gradient(circle, rgba(78,71,229,0.58) 0%, rgba(48,211,190,0.32) 48%, transparent 74%)',
            }}
          />
        </>
      )}

      {/* Upper Seamless Silk Wave Layer: Spans smoothly across Header + Hero + Stats and feathers to 0% alpha */}
      <svg
        className='rain-fluid-drift absolute inset-x-0 top-0 h-[1060px] w-full [mask-image:linear-gradient(to_bottom,transparent_0%,black_8%,black_54%,transparent_94%)] opacity-85 dark:opacity-95'
        viewBox='0 0 1440 1000'
        fill='none'
        preserveAspectRatio='xMidYMid slice'
      >
        <defs>
          <linearGradient
            id={ribbonPrimaryId}
            x1='60'
            y1='760'
            x2='1400'
            y2='180'
            gradientUnits='userSpaceOnUse'
          >
            <stop offset='0%' stopColor='#4E47E5' stopOpacity='0' />
            <stop offset='22%' stopColor='#4E47E5' stopOpacity='0.09' />
            <stop offset='54%' stopColor='#2864E8' stopOpacity='0.16' />
            <stop offset='82%' stopColor='#30D3BE' stopOpacity='0.18' />
            <stop offset='100%' stopColor='#30D3BE' stopOpacity='0' />
          </linearGradient>
          <linearGradient
            id={ribbonSecondaryId}
            x1='180'
            y1='830'
            x2='1420'
            y2='290'
            gradientUnits='userSpaceOnUse'
          >
            <stop offset='0%' stopColor='#2864E8' stopOpacity='0' />
            <stop offset='28%' stopColor='#2864E8' stopOpacity='0.07' />
            <stop offset='62%' stopColor='#30D3BE' stopOpacity='0.15' />
            <stop offset='88%' stopColor='#4E47E5' stopOpacity='0.1' />
            <stop offset='100%' stopColor='#4E47E5' stopOpacity='0' />
          </linearGradient>
          <linearGradient
            id={streamStroke1Id}
            x1='80'
            y1='760'
            x2='1400'
            y2='185'
            gradientUnits='userSpaceOnUse'
          >
            <stop offset='0%' stopColor='#4E47E5' stopOpacity='0' />
            <stop offset='24%' stopColor='#4E47E5' stopOpacity='0.24' />
            <stop offset='56%' stopColor='#2864E8' stopOpacity='0.44' />
            <stop offset='84%' stopColor='#30D3BE' stopOpacity='0.58' />
            <stop offset='100%' stopColor='#30D3BE' stopOpacity='0' />
          </linearGradient>
          <linearGradient
            id={streamStroke2Id}
            x1='220'
            y1='830'
            x2='1420'
            y2='300'
            gradientUnits='userSpaceOnUse'
          >
            <stop offset='0%' stopColor='#30D3BE' stopOpacity='0' />
            <stop offset='32%' stopColor='#30D3BE' stopOpacity='0.2' />
            <stop offset='66%' stopColor='#2864E8' stopOpacity='0.36' />
            <stop offset='90%' stopColor='#FFFFFF' stopOpacity='0.35' />
            <stop offset='100%' stopColor='#FFFFFF' stopOpacity='0' />
          </linearGradient>
          <radialGradient id={dropletGradId} cx='35%' cy='30%' r='70%'>
            <stop offset='0%' stopColor='#FFFFFF' stopOpacity='0.78' />
            <stop offset='50%' stopColor='#30D3BE' stopOpacity='0.24' />
            <stop offset='100%' stopColor='#2864E8' stopOpacity='0.32' />
          </radialGradient>
        </defs>

        {/* Sweeping Organic S-Curve Translucent Silk Ribbons */}
        <path
          d='M -60 760 C 240 640, 520 770, 840 615 C 1095 492, 1265 305, 1500 205 L 1500 295 C 1275 395, 1105 578, 845 696 C 520 844, 240 720, -60 835 Z'
          fill={`url(#${ribbonPrimaryId})`}
        />
        <path
          d='M 80 835 C 380 735, 650 815, 955 668 C 1175 562, 1325 415, 1500 330 L 1500 402 C 1330 486, 1180 628, 960 732 C 655 876, 385 798, 80 895 Z'
          fill={`url(#${ribbonSecondaryId})`}
        />

        {/* Specular Light Filaments */}
        <path
          d='M -60 762 C 240 642, 520 770, 840 615 C 1095 492, 1265 305, 1500 205'
          stroke={`url(#${streamStroke1Id})`}
          strokeWidth='1.75'
          strokeLinecap='round'
        />
        <path
          d='M 80 836 C 380 736, 650 815, 955 668 C 1175 562, 1325 415, 1500 330'
          stroke={`url(#${streamStroke2Id})`}
          strokeWidth='1.35'
          strokeLinecap='round'
        />

        {/* Subtle Data Nodes & Refractive Water Droplets */}
        <circle cx='840' cy='615' r='3' fill='#30D3BE' opacity='0.75' />
        <circle cx='1165' cy='408' r='3.4' fill='#30D3BE' opacity='0.8' />
        <circle cx='955' cy='668' r='2.5' fill='#2864E8' opacity='0.7' />

        <ellipse
          cx='1085'
          cy='525'
          rx='8.5'
          ry='11'
          transform='rotate(22 1085 525)'
          fill={`url(#${dropletGradId})`}
          stroke='#30D3BE'
          strokeOpacity='0.3'
          strokeWidth='1'
        />
        <circle
          cx='1275'
          cy='345'
          r='6.5'
          fill={`url(#${dropletGradId})`}
          stroke='#30D3BE'
          strokeOpacity='0.3'
          strokeWidth='1'
        />
      </svg>

      {/* Mid-to-Lower Echo Silk Stream (for continuous vertical scroll harmony on full pages) */}
      {isFullCanvas && (
        <svg
          className='absolute inset-x-0 top-[44%] h-[900px] w-full [mask-image:linear-gradient(to_bottom,transparent_0%,black_22%,black_78%,transparent_100%)] opacity-70 dark:opacity-80'
          viewBox='0 0 1440 900'
          fill='none'
          preserveAspectRatio='xMidYMid slice'
        >
          <defs>
            <linearGradient
              id={midRibbonId}
              x1='40'
              y1='240'
              x2='1400'
              y2='640'
              gradientUnits='userSpaceOnUse'
            >
              <stop offset='0%' stopColor='#30D3BE' stopOpacity='0' />
              <stop offset='25%' stopColor='#30D3BE' stopOpacity='0.09' />
              <stop offset='58%' stopColor='#2864E8' stopOpacity='0.11' />
              <stop offset='85%' stopColor='#4E47E5' stopOpacity='0.08' />
              <stop offset='100%' stopColor='#4E47E5' stopOpacity='0' />
            </linearGradient>
            <linearGradient
              id={midStrokeId}
              x1='40'
              y1='240'
              x2='1400'
              y2='640'
              gradientUnits='userSpaceOnUse'
            >
              <stop offset='0%' stopColor='#30D3BE' stopOpacity='0' />
              <stop offset='28%' stopColor='#30D3BE' stopOpacity='0.28' />
              <stop offset='62%' stopColor='#2864E8' stopOpacity='0.3' />
              <stop offset='88%' stopColor='#4E47E5' stopOpacity='0.2' />
              <stop offset='100%' stopColor='#4E47E5' stopOpacity='0' />
            </linearGradient>
          </defs>
          <path
            d='M -60 250 C 260 390, 590 230, 930 395 C 1185 518, 1345 585, 1500 555 L 1500 630 C 1340 658, 1175 592, 922 468 C 585 305, 255 462, -60 322 Z'
            fill={`url(#${midRibbonId})`}
          />
          <path
            d='M -60 252 C 260 392, 590 232, 930 396 C 1185 518, 1345 585, 1500 555'
            stroke={`url(#${midStrokeId})`}
            strokeWidth='1.4'
            strokeLinecap='round'
          />
        </svg>
      )}
    </div>
  )
}
