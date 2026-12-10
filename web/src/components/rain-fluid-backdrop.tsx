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
  variant?: 'hero' | 'page' | 'panel'
}

/**
 * RainAI signature background layer:
 * Translucent fluid wave ribbons, glowing data light-filaments, and subtle
 * 2D water droplet refractions over a fine architectural grid.
 */
export function RainFluidBackdrop(props: RainFluidBackdropProps) {
  const rawId = useId().replaceAll(':', '')
  const variant = props.variant ?? 'hero'
  const ribbonPrimaryId = `rain-ribbon-p-${rawId}`
  const ribbonSecondaryId = `rain-ribbon-s-${rawId}`
  const streamStroke1Id = `rain-stream-1-${rawId}`
  const streamStroke2Id = `rain-stream-2-${rawId}`
  const dropletGradId = `rain-droplet-${rawId}`

  return (
    <div
      aria-hidden='true'
      className={cn(
        'pointer-events-none absolute inset-0 -z-10 overflow-hidden select-none',
        props.className
      )}
    >
      {/* Fine architectural coordinate grid */}
      <div
        className={cn(
          'absolute inset-0 bg-[linear-gradient(to_right,var(--border)_1px,transparent_1px),linear-gradient(to_bottom,var(--border)_1px,transparent_1px)] bg-[size:3.5rem_3.5rem]',
          variant === 'page'
            ? '[mask-image:radial-gradient(ellipse_85%_60%_at_50%_15%,black_25%,transparent_100%)] opacity-45 dark:opacity-35'
            : '[mask-image:radial-gradient(ellipse_90%_75%_at_55%_25%,black_30%,transparent_100%)] opacity-55 dark:opacity-45'
        )}
      />

      {/* Soft ambient refraction glows (#2864E8 Electric Blue & #30D3BE Aqua Mint) */}
      <div
        className='absolute -right-24 -bottom-32 h-[440px] w-[560px] rounded-full opacity-25 blur-[110px] dark:opacity-35'
        style={{
          background: 'radial-gradient(circle, #2864e8 0%, transparent 70%)',
        }}
      />
      <div
        className='absolute top-16 -right-24 h-[380px] w-[440px] rounded-full opacity-20 blur-[100px] dark:opacity-30'
        style={{
          background: 'radial-gradient(circle, #30d3be 0%, transparent 72%)',
        }}
      />

      {/* Translucent fluid wave ribbons, glowing data streams & refractive droplets */}
      <svg
        className={cn(
          'absolute right-0 bottom-0 h-full w-full',
          variant === 'page'
            ? 'opacity-65 dark:opacity-75'
            : 'opacity-90 dark:opacity-95'
        )}
        viewBox='0 0 1440 900'
        fill='none'
        preserveAspectRatio='xMidYMax slice'
      >
        <defs>
          <linearGradient
            id={ribbonPrimaryId}
            x1='380'
            y1='880'
            x2='1420'
            y2='180'
            gradientUnits='userSpaceOnUse'
          >
            <stop offset='0%' stopColor='#4E47E5' stopOpacity='0.14' />
            <stop offset='52%' stopColor='#2864E8' stopOpacity='0.22' />
            <stop offset='100%' stopColor='#30D3BE' stopOpacity='0.26' />
          </linearGradient>
          <linearGradient
            id={ribbonSecondaryId}
            x1='520'
            y1='900'
            x2='1440'
            y2='300'
            gradientUnits='userSpaceOnUse'
          >
            <stop offset='0%' stopColor='#2864E8' stopOpacity='0.08' />
            <stop offset='55%' stopColor='#30D3BE' stopOpacity='0.2' />
            <stop offset='100%' stopColor='#4E47E5' stopOpacity='0.16' />
          </linearGradient>
          <linearGradient
            id={streamStroke1Id}
            x1='360'
            y1='880'
            x2='1420'
            y2='190'
            gradientUnits='userSpaceOnUse'
          >
            <stop offset='0%' stopColor='#4E47E5' stopOpacity='0.35' />
            <stop offset='50%' stopColor='#2864E8' stopOpacity='0.58' />
            <stop offset='100%' stopColor='#30D3BE' stopOpacity='0.78' />
          </linearGradient>
          <linearGradient
            id={streamStroke2Id}
            x1='540'
            y1='900'
            x2='1440'
            y2='330'
            gradientUnits='userSpaceOnUse'
          >
            <stop offset='0%' stopColor='#30D3BE' stopOpacity='0.22' />
            <stop offset='55%' stopColor='#2864E8' stopOpacity='0.46' />
            <stop offset='100%' stopColor='#FFFFFF' stopOpacity='0.52' />
          </linearGradient>
          <radialGradient id={dropletGradId} cx='35%' cy='30%' r='70%'>
            <stop offset='0%' stopColor='#FFFFFF' stopOpacity='0.75' />
            <stop offset='48%' stopColor='#30D3BE' stopOpacity='0.25' />
            <stop offset='100%' stopColor='#2864E8' stopOpacity='0.36' />
          </radialGradient>
        </defs>

        <path
          d='M 460 920 C 620 710, 790 670, 960 715 C 1130 760, 1270 590, 1470 220 L 1470 330 C 1290 670, 1140 835, 955 785 C 785 740, 650 785, 535 920 Z'
          fill={`url(#${ribbonPrimaryId})`}
        />
        <path
          d='M 620 930 C 780 760, 910 600, 1090 615 C 1240 628, 1345 495, 1465 340 L 1465 425 C 1345 575, 1235 695, 1080 680 C 920 665, 815 805, 700 930 Z'
          fill={`url(#${ribbonSecondaryId})`}
        />

        <path
          d='M 455 915 C 625 705, 795 668, 965 714 C 1135 760, 1275 585, 1465 215'
          stroke={`url(#${streamStroke1Id})`}
          strokeWidth='2'
          strokeLinecap='round'
        />
        <path
          d='M 595 925 C 765 745, 905 595, 1090 612 C 1245 626, 1350 490, 1465 335'
          stroke={`url(#${streamStroke2Id})`}
          strokeWidth='1.5'
          strokeLinecap='round'
        />
        <path
          d='M 760 920 C 905 780, 1050 770, 1195 695 C 1310 635, 1390 520, 1465 445'
          stroke={`url(#${streamStroke1Id})`}
          strokeWidth='1.3'
          strokeDasharray='3 6'
          strokeLinecap='round'
        />

        <circle cx='965' cy='714' r='3.2' fill='#30D3BE' opacity='0.85' />
        <circle cx='1225' cy='542' r='3.8' fill='#30D3BE' opacity='0.9' />
        <circle cx='1090' cy='612' r='2.8' fill='#2864E8' opacity='0.8' />

        <ellipse
          cx='1155'
          cy='655'
          rx='10'
          ry='13'
          transform='rotate(24 1155 655)'
          fill={`url(#${dropletGradId})`}
          stroke='#30D3BE'
          strokeOpacity='0.35'
          strokeWidth='1'
        />
        <ellipse
          cx='865'
          cy='710'
          rx='6.5'
          ry='8.5'
          transform='rotate(-18 865 710)'
          fill={`url(#${dropletGradId})`}
          stroke='#2864E8'
          strokeOpacity='0.3'
          strokeWidth='1'
        />
        <circle
          cx='1310'
          cy='445'
          r='7.5'
          fill={`url(#${dropletGradId})`}
          stroke='#30D3BE'
          strokeOpacity='0.35'
          strokeWidth='1'
        />
      </svg>
    </div>
  )
}
