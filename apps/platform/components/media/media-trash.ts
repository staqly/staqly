import type { QueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'

import { findMedia, restoreInCache, trashInCache } from '@/components/media/media-cache'
import { api, errorMessage } from '@/lib/api'
import { toastApiError } from '@/lib/notify'

/**
 * Brings files back from Deleted, each on its own: the ones that came back leave Deleted even when others fail, and
 * the toast (`id`, to replace one already shown) says how many. Returns the ids that failed.
 */
export async function restoreFiles(
  qc: QueryClient,
  ids: string[],
  { known, id, title }: { known?: ReturnType<typeof findMedia>; id?: string | number; title?: string } = {},
) {
  const results = await Promise.allSettled(ids.map((m) => api.restoreMedia(m)))
  const restored = results.flatMap((r) => (r.status === 'fulfilled' ? [r.value] : []))
  const failed = ids.filter((_, i) => results[i]!.status === 'rejected')
  const first = results.find((r) => r.status === 'rejected')?.reason

  if (restored.length) {
    restoreInCache(qc, restored, known)
  }

  if (!failed.length) {
    toast.success(title ?? 'Restored', { id })
  } else if (restored.length) {
    toast.warning(`Restored ${restored.length}, ${failed.length} failed`, { id, description: errorMessage(first) })
  } else {
    if (id !== undefined) {
      toast.dismiss(id)
    }

    toastApiError(first)
  }

  return failed
}

/**
 * Files moved to Deleted: a toast with Undo (restores them) for 7 seconds. Used by the drawer and the action bar.
 * One file is named in the title; label (a count, or what happened) is the line under it.
 */
export function deletedToast(qc: QueryClient, ids: string[], label?: string, name?: string) {
  // Their use counts, for when Undo brings them back.
  const known = findMedia(qc, ids)
  const one = ids.length === 1 ? (name ?? known.get(ids[0]!)?.original_name) : undefined

  trashInCache(qc, ids)
  const id = toast.success(one ? `“${one}” moved to Deleted` : 'Moved to Deleted', {
    description: label,
    duration: 7000,
    action: {
      label: 'Undo',
      onClick: (e) => {
        // Keep the toast open: the outcome replaces it instead of stacking a second one.
        e.preventDefault()
        toast.loading('Restoring...', { id, description: undefined, action: undefined })
        void restoreFiles(qc, ids, { known, id })
      },
    },
  })
}
