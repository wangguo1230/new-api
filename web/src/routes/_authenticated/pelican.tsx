import { createFileRoute } from '@tanstack/react-router'

import { Main } from '@/components/layout'
import { PelicanPage } from '@/features/pelican'

export const Route = createFileRoute('/_authenticated/pelican')({
  component: () => (
    <Main className='overflow-auto px-3 sm:px-4'>
      <PelicanPage />
    </Main>
  ),
})
