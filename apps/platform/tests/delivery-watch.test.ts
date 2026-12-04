import { toast } from 'sonner'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Delivery } from '@/lib/api'
import { TEST_WORDS, deliveryOutcome, watchDelivery } from '@/lib/delivery-watch'

import { mockApi } from './utils'

function delivery(over: Partial<Delivery> = {}): Delivery {
  return {
    id: 'dlv_1',
    webhook_id: 'wh_1',
    event_id: 'evt_1',
    event_type: 'webhook.test',
    status: 'pending',
    attempts: 0,
    next_attempt_at: null,
    last_status_code: null,
    last_error: '',
    last_response: '',
    last_attempt_at: null,
    delivered_at: null,
    created_at: '2026-10-13T12:00:00Z',
    ...over,
  }
}

describe('watchDelivery', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('reads a failed attempt that will be retried as failed', () => {
    expect(deliveryOutcome(delivery())).toBeUndefined()
    expect(deliveryOutcome(delivery({ attempts: 1 }))).toBeUndefined()
    expect(deliveryOutcome(delivery({ attempts: 1, last_error: 'timeout' }))).toBe('failed')
    expect(deliveryOutcome(delivery({ status: 'succeeded' }))).toBe('done')
  })

  it('replaces the spinner with the outcome once the delivery leaves pending', async () => {
    let row = delivery()

    mockApi({ 'GET /v1/webhook-deliveries': () => ({ data: [row] }) })
    const loading = vi.spyOn(toast, 'loading').mockImplementation(() => 1)
    const error = vi.spyOn(toast, 'error').mockImplementation(() => 1)
    const settled = vi.fn<() => void>()

    watchDelivery(row, TEST_WORDS, settled)
    expect(loading).toHaveBeenCalledWith('Sending test event…', { id: 'wh-delivery:dlv_1' })
    await vi.advanceTimersByTimeAsync(2100)
    expect(error).not.toHaveBeenCalled()
    row = delivery({ status: 'failed', attempts: 8, last_status_code: 500, last_error: 'server error' })
    await vi.advanceTimersByTimeAsync(2100)
    expect(error).toHaveBeenCalledWith('Test event failed', {
      id: 'wh-delivery:dlv_1',
      description: 'server error · HTTP 500',
    })
    expect(settled).toHaveBeenCalledOnce()
  })

  it('reports success with the HTTP status', async () => {
    mockApi({
      'GET /v1/webhook-deliveries': { data: [delivery({ status: 'succeeded', attempts: 1, last_status_code: 204 })] },
    })
    vi.spyOn(toast, 'loading').mockImplementation(() => 1)
    const success = vi.spyOn(toast, 'success').mockImplementation(() => 1)

    watchDelivery(delivery(), TEST_WORDS)
    await vi.advanceTimersByTimeAsync(2100)
    expect(success).toHaveBeenCalledWith('Test event delivered', { id: 'wh-delivery:dlv_1', description: 'HTTP 204' })
  })

  it('gives up waiting after a minute and points to Deliveries', async () => {
    mockApi({ 'GET /v1/webhook-deliveries': { data: [delivery()] } })
    vi.spyOn(toast, 'loading').mockImplementation(() => 1)
    const info = vi.spyOn(toast, 'info').mockImplementation(() => 1)

    watchDelivery(delivery(), TEST_WORDS)
    await vi.advanceTimersByTimeAsync(59_000)
    expect(info).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(3000)
    expect(info).toHaveBeenCalledWith('Still sending…', expect.objectContaining({ id: 'wh-delivery:dlv_1' }))
  })
})
