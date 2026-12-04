'use client'

import { toast } from 'sonner'

import { api, type Delivery } from './api'

type Words = { pending: string; done: string; failed: string }

export const TEST_WORDS: Words = {
  pending: 'Sending test event…',
  done: 'Test event delivered',
  failed: 'Test event failed',
}

export const RETRY_WORDS: Words = {
  pending: 'Sending delivery again…',
  done: 'Delivery succeeded',
  failed: 'Delivery failed',
}

const POLL_MS = 2000
const GIVE_UP_MS = 60_000

// Deliveries this tab sent (Send test, Retry), by id, until their first attempt settles. Polled here, not read from
// the deliveries table, so the toast settles wherever the person went meanwhile.
const watched = new Map<string, symbol>()

export const deliveryToastId = (deliveryId: string) => `wh-delivery:${deliveryId}`

/** How a delivery's latest attempt went; undefined while none has finished. A failed attempt that will be retried stays pending. */
export function deliveryOutcome(d: Delivery): 'done' | 'failed' | undefined {
  if (d.status === 'succeeded') {
    return 'done'
  }

  if (d.status === 'failed' || (d.attempts > 0 && d.last_error)) {
    return 'failed'
  }

  return undefined
}

function detail(d: Delivery) {
  const status = d.last_status_code ? `HTTP ${d.last_status_code}` : ''

  if (d.status === 'succeeded') {
    return status || undefined
  }

  const parts = [d.last_error, status && !d.last_error.includes(String(d.last_status_code)) ? status : '']
  const why = parts.filter(Boolean).join(' · ')

  return d.status === 'pending' ? `${why || 'No answer'}. staqly tries again.` : why || undefined
}

/** Show a spinner for a delivery just queued and replace it with how its attempt went. */
export function watchDelivery(d: Delivery, words: Words, onSettled?: () => void) {
  const id = deliveryToastId(d.id)
  const token = Symbol(d.id)
  const started = Date.now()

  watched.set(d.id, token)
  toast.loading(words.pending, { id })

  const poll = async () => {
    let now: Delivery | undefined

    try {
      now = (await api.deliveries({ webhook_id: d.webhook_id, limit: 50 })).data?.find((x) => x.id === d.id)
    } catch {
      // A failed poll tries again on the next tick.
    }

    // Watched again meanwhile (a second Retry): that watch owns the toast.
    if (watched.get(d.id) !== token) {
      return
    }

    const outcome = now && deliveryOutcome(now)

    if (!outcome && Date.now() - started < GIVE_UP_MS) {
      setTimeout(poll, POLL_MS)

      return
    }

    watched.delete(d.id)
    onSettled?.()

    if (outcome === 'done') {
      toast.success(words.done, { id, description: detail(now!) })
    } else if (outcome === 'failed') {
      toast.error(words.failed, { id, description: detail(now!) })
    } else {
      toast.info('Still sending…', { id, description: 'See Deliveries for how it goes.' })
    }
  }

  setTimeout(poll, POLL_MS)
}
