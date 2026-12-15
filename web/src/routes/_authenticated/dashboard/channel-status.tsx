import { createFileRoute } from '@tanstack/react-router'

import { Main } from '@/components/layout'
import { ChannelStatusPage } from '@/features/channel-status'

export const Route = createFileRoute(
  '/_authenticated/dashboard/channel-status'
)({
  component: () => (
    <Main className='overflow-auto px-3 sm:px-4'>
      <ChannelStatusPage />
    </Main>
  ),
})
