import { createFileRoute } from '@tanstack/react-router'

import { Main } from '@/components/layout'
import { PelicanConfigPage } from '@/features/pelican/config'

export const Route = createFileRoute('/_authenticated/pelican-config')({
  component: () => (
    <Main className='overflow-auto px-3 sm:px-4'>
      <PelicanConfigPage />
    </Main>
  ),
})
