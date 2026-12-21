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

/**
 * Upstream billing far above the local consumption usually means the upstream
 * account credits and bills at a multiple that no unit rate compensates yet.
 * Far below usually means the upstream reading is missing or incomplete.
 */
export const LARGE_DIFFERENCE_MAX_SHARE = 3
export const LARGE_DIFFERENCE_MIN_SHARE = 0.05

/** Upstream cost divided by local cost; null when either side is unusable. */
export function upstreamShare(
  localCost: number,
  upstreamCost: number | null
): number | null {
  if (upstreamCost == null || upstreamCost <= 0 || localCost <= 0) return null
  return upstreamCost / localCost
}

/** Local cost divided by upstream cost, shown as a profitability percentage. */
export function localToUpstreamRatio(
  localCost: number,
  upstreamCost: number | null
): number | null {
  const share = upstreamShare(localCost, upstreamCost)
  if (share == null) return null
  return 1 / share
}

export function isLargeDifference(
  localCost: number,
  upstreamCost: number | null
): boolean {
  const share = upstreamShare(localCost, upstreamCost)
  if (share == null) return false
  return share > LARGE_DIFFERENCE_MAX_SHARE || share < LARGE_DIFFERENCE_MIN_SHARE
}
