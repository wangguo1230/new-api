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
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, test } from 'vitest'

import { RAINAI_BUSINESS_WECHAT } from '@/components/rain-wechat-badge'

import { EnterpriseCooperation } from '../sections/enterprise-cooperation'

afterEach(() => {
  cleanup()
})

test('renders enterprise & university cooperation banner with corporate transfer, official invoicing, and business WeChat ID', () => {
  render(<EnterpriseCooperation />)

  expect(screen.getByText(RAINAI_BUSINESS_WECHAT)).toBeInTheDocument()
  expect(
    screen.getByRole('heading', {
      name: /Trusted by Enterprises & Universities|服务多家企业与高校团队/,
    })
  ).toBeInTheDocument()
  expect(
    screen.getByRole('button', { name: /Copy WeChat|复制微信号/ })
  ).toBeInTheDocument()
})
