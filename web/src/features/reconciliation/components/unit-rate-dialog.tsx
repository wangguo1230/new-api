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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Loader2, Plus } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import {
  NativeSelect,
  NativeSelectOption,
} from '@/components/ui/native-select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { getServerErrorMessage } from '@/lib/server-error-message'

import {
  getReconciliationUnitRateChannels,
  getReconciliationUnitRates,
  saveReconciliationUnitRates,
} from '../api'

const QUERY_ROOT_KEY = ['channel-reconciliation'] as const

interface DraftRate {
  channelId: number
  channelName: string
  baseUrl: string
  rate: string
}

interface UnitRateDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

function isValidRate(value: string): boolean {
  if (value.trim() === '') return false
  const parsed = Number(value)
  return Number.isFinite(parsed) && parsed > 0
}

export function UnitRateDialog(props: UnitRateDialogProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [drafts, setDrafts] = useState<DraftRate[]>([])
  const [keyword, setKeyword] = useState('')
  const [batchBaseUrl, setBatchBaseUrl] = useState('')
  const [batchRate, setBatchRate] = useState('')
  const initialized = useRef(false)

  const ratesQuery = useQuery({
    queryKey: [...QUERY_ROOT_KEY, 'unit-rates'],
    enabled: props.open,
    retry: false,
    meta: { errorToast: false },
    queryFn: ({ signal }) => getReconciliationUnitRates(signal),
  })

  const channelsQuery = useQuery({
    queryKey: [...QUERY_ROOT_KEY, 'unit-rate-channels'],
    enabled: props.open,
    retry: false,
    meta: { errorToast: false },
    queryFn: ({ signal }) => getReconciliationUnitRateChannels(signal),
  })

  // Every channel is listed with its stored factor, defaulting to 1, so the
  // operator only edits the few that differ. Built once per opening so a
  // background refetch cannot discard edits in progress.
  useEffect(() => {
    if (!props.open) {
      initialized.current = false
      return
    }
    if (initialized.current) return
    if (channelsQuery.data == null || ratesQuery.data == null) return
    initialized.current = true

    const configured = new Map(
      ratesQuery.data.map((item) => [item.channel_id, item.rate])
    )
    setDrafts(
      channelsQuery.data.map((channel) => ({
        channelId: channel.channel_id,
        channelName: channel.channel_name,
        baseUrl: channel.base_url,
        rate: String(configured.get(channel.channel_id) ?? 1),
      }))
    )
    setKeyword('')
    setBatchBaseUrl('')
    setBatchRate('')
  }, [props.open, channelsQuery.data, ratesQuery.data])

  const visibleDrafts = useMemo(() => {
    const query = keyword.trim().toLowerCase()
    if (query === '') return drafts
    return drafts.filter(
      (item) =>
        item.channelName.toLowerCase().includes(query) ||
        String(item.channelId).includes(query) ||
        item.baseUrl.toLowerCase().includes(query)
    )
  }, [drafts, keyword])

  // One upstream account is usually reached through several channels, so a
  // factor can be filled in for every channel sharing the selected address.
  const baseUrlOptions = useMemo(() => {
    const counts = new Map<string, number>()
    for (const item of drafts) {
      if (item.baseUrl === '') continue
      counts.set(item.baseUrl, (counts.get(item.baseUrl) ?? 0) + 1)
    }
    return [...counts.entries()].sort(
      (left, right) => right[1] - left[1] || left[0].localeCompare(right[0])
    )
  }, [drafts])

  const batchChannels = useMemo(
    () => drafts.filter((item) => item.baseUrl === batchBaseUrl),
    [drafts, batchBaseUrl]
  )

  const hasInvalidRate = drafts.some((item) => !isValidRate(item.rate))

  const saveMutation = useMutation({
    mutationFn: () =>
      saveReconciliationUnitRates(
        drafts.map((item) => ({
          channel_id: item.channelId,
          channel_name: item.channelName,
          rate: Number(item.rate),
        }))
      ),
    onSuccess: () => {
      toast.success(t('Face value factors saved'))
      void queryClient.invalidateQueries({ queryKey: QUERY_ROOT_KEY })
    },
    onError: (error) => {
      toast.error(
        getServerErrorMessage(error, t('Failed to save face value factors'))
      )
    },
  })

  const updateRate = (channelId: number, rate: string) => {
    setDrafts((current) =>
      current.map((item) =>
        item.channelId === channelId ? { ...item, rate } : item
      )
    )
  }

  const applyBatch = () => {
    if (!isValidRate(batchRate) || batchChannels.length === 0) return
    const rate = batchRate.trim()
    const targets = new Set(batchChannels.map((item) => item.channelId))
    setDrafts((current) =>
      current.map((item) =>
        targets.has(item.channelId) ? { ...item, rate } : item
      )
    )
    toast.success(
      t('Filled {{count}} channels, save to apply', {
        count: batchChannels.length,
      })
    )
  }

  const loading = channelsQuery.isPending || ratesQuery.isPending

  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent className='sm:max-w-3xl'>
        <DialogHeader>
          <DialogTitle>{t('Upstream face value factor settings')}</DialogTitle>
          <DialogDescription>
            {t(
              'One upstream dollar is recorded as N credit units, so upstream cost and balance are divided by this factor. This is rare; channels without a factor default to 1. Example: a top-up of 1000 credited as 10000 means 10.'
            )}
          </DialogDescription>
        </DialogHeader>

        <Input
          className='h-8 w-56'
          value={keyword}
          placeholder={t('Search')}
          aria-label={t('Search')}
          onChange={(event) => setKeyword(event.target.value)}
        />

        {loading && <Loader2 className='size-4 animate-spin' />}

        {!loading && drafts.length === 0 && (
          <p className='text-muted-foreground text-sm'>{t('No data')}</p>
        )}

        {!loading && drafts.length > 0 && (
          <div className='max-h-[50vh] overflow-y-auto'>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('Channel')}</TableHead>
                  <TableHead>{t('Upstream URL')}</TableHead>
                  <TableHead>{t('Upstream face value factor')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {visibleDrafts.map((item) => (
                  <TableRow key={item.channelId}>
                    <TableCell>
                      <div className='font-medium'>{item.channelName}</div>
                      <div className='text-muted-foreground text-xs'>
                        #{item.channelId}
                      </div>
                    </TableCell>
                    <TableCell className='text-muted-foreground max-w-64 truncate text-xs'>
                      {item.baseUrl === '' ? '—' : item.baseUrl}
                    </TableCell>
                    <TableCell>
                      <Input
                        className='h-8 w-28'
                        inputMode='decimal'
                        value={item.rate}
                        aria-label={t('Upstream face value factor')}
                        onChange={(event) =>
                          updateRate(item.channelId, event.target.value)
                        }
                      />
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}

        <div className='space-y-2'>
          <h3 className='text-sm font-medium'>
            {t('Apply by upstream address')}
          </h3>
          <div className='flex flex-wrap items-center gap-2'>
            <NativeSelect
              size='sm'
              value={batchBaseUrl}
              aria-label={t('Select an upstream address')}
              onChange={(event) => setBatchBaseUrl(event.target.value)}
            >
              <NativeSelectOption value=''>
                {t('Select an upstream address')}
              </NativeSelectOption>
              {baseUrlOptions.map(([baseUrl, count]) => (
                <NativeSelectOption key={baseUrl} value={baseUrl}>
                  {`${baseUrl} (${count})`}
                </NativeSelectOption>
              ))}
            </NativeSelect>
            <Input
              className='h-8 w-28'
              inputMode='decimal'
              value={batchRate}
              aria-label={t('Upstream face value factor')}
              onChange={(event) => setBatchRate(event.target.value)}
            />
            <Button
              type='button'
              size='sm'
              variant='outline'
              disabled={batchChannels.length === 0 || !isValidRate(batchRate)}
              onClick={applyBatch}
            >
              <Plus className='size-4' />
              {t('Apply to {{count}} channels', {
                count: batchChannels.length,
              })}
            </Button>
          </div>
        </div>

        {hasInvalidRate && (
          <p className='text-destructive text-xs'>
            {t('Factor must be greater than 0')}
          </p>
        )}
        <p className='text-muted-foreground text-xs'>
          {t('Reconcile again to apply the new factors')}
        </p>

        <div className='flex justify-end gap-2'>
          <Button
            type='button'
            variant='outline'
            onClick={() => props.onOpenChange(false)}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='button'
            disabled={hasInvalidRate || saveMutation.isPending}
            onClick={() => saveMutation.mutate()}
          >
            {saveMutation.isPending && (
              <Loader2 className='size-4 animate-spin' />
            )}
            {t('Save')}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}
