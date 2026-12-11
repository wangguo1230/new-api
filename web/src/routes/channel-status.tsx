import { createFileRoute } from '@tanstack/react-router'

import { PublicLayout } from '@/components/layout'
import { ChannelStatusPage } from '@/features/channel-status'

export const Route = createFileRoute('/channel-status')({
  component: () => (
    <PublicLayout>
      <ChannelStatusPage />
    </PublicLayout>
  ),
})
