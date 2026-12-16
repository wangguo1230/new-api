import { createFileRoute } from '@tanstack/react-router'

import { Main } from '@/components/layout'
import { ChannelStatusConfigPage } from '@/features/channel-status/config'

export const Route = createFileRoute('/_authenticated/channel-status-config')({
  component: () => (
    <Main className='overflow-auto px-3 sm:px-4'>
      <ChannelStatusConfigPage />
    </Main>
  ),
})
