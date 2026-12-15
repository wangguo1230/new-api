import { useQuery } from '@tanstack/react-query'
import { ImageOff } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Skeleton } from '@/components/ui/skeleton'
import { api } from '@/lib/api'
import { cn } from '@/lib/utils'

type PelicanArtworkProps = {
  resultId: number
  alt: string
  className?: string
}

/**
 * Renders a stored model answer. SVG bytes come through the shared authenticated
 * client and are shown only as an <img> blob: the browser's image mode runs no
 * script and loads no external resource, so model output never touches the DOM.
 */
export function PelicanArtwork(props: PelicanArtworkProps) {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: ['pelican-artwork', props.resultId],
    queryFn: async ({ signal }) => {
      const response = await api.get<Blob>(
        `/api/pelican/artwork/${props.resultId}`,
        {
          responseType: 'blob',
          signal,
          disableDuplicate: true,
          skipErrorHandler: true,
          skipBusinessError: true,
        }
      )
      return response.data.type.startsWith('image/') ? response.data : null
    },
    staleTime: 30 * 60 * 1000,
    gcTime: 60 * 60 * 1000,
    retry: false,
    meta: { errorToast: false },
  })
  const [image, setImage] = useState<{ blob: Blob; src: string } | null>(null)
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    if (!query.data) return
    const src = URL.createObjectURL(query.data)
    setImage({ blob: query.data, src })
    setFailed(false)
    return () => URL.revokeObjectURL(src)
  }, [query.data])

  if (query.isPending) {
    return <Skeleton className={cn('size-full rounded-none', props.className)} />
  }
  const src = image?.blob === query.data ? image?.src : undefined
  if (!src || failed) {
    return (
      <div
        className={cn(
          'text-muted-foreground flex size-full flex-col items-center justify-center gap-2',
          props.className
        )}
      >
        <ImageOff aria-hidden className='size-5' />
        <span className='text-xs'>{t('Preview unavailable')}</span>
      </div>
    )
  }
  return (
    <img
      src={src}
      alt={props.alt}
      draggable={false}
      onError={() => setFailed(true)}
      className={cn('size-full object-contain', props.className)}
    />
  )
}
