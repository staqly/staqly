import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { RetryFailedTargets } from '@/components/posts/target-status'
import { isAwaited, progressOf } from '@/lib/publish-outcome'

import { post, target } from './fixtures'
import { mockApi, renderWithProviders } from './utils'

describe('Retry failed channels', () => {
  afterEach(() => vi.restoreAllMocks())

  it('follows the channels it queued and names the ones it could not retry', async () => {
    const success = vi.spyOn(toast, 'success')
    const info = vi.spyOn(toast, 'info')
    const error = vi.spyOn(toast, 'error')
    const failed = [1, 2, 3].map((i) => target({ channel_id: `ch_${i}`, status: 'failed' }))
    const p = post({ id: 'pst_r', status: 'failed', targets: failed })

    mockApi({
      'POST /v1/posts/pst_r/targets/ch_1/retry': { ...p, status: 'publishing' },
      'POST /v1/posts/pst_r/targets/ch_2/retry': { ...p, status: 'publishing' },
      'POST /v1/posts/pst_r/targets/ch_3/retry': {
        status: 409,
        body: { error: { code: 'conflict', message: 'only a failed target can be retried' } },
      },
    })
    renderWithProviders(<RetryFailedTargets post={p} targets={failed} />, { role: 'editor' })
    await userEvent.click(screen.getByTestId('retry-failed'))
    // One publishing toast that LiveUpdates turns into the outcome, not a success while it's only queued.
    await waitFor(() =>
      expect(info).toHaveBeenCalledWith(
        expect.anything(),
        expect.objectContaining({ id: 'publish:pst_r', duration: Infinity }),
      ),
    )
    expect(isAwaited('pst_r')).toBe(true)
    expect(progressOf('pst_r')).toEqual({ done: 0, failed: 0, total: 2 })
    expect(error).toHaveBeenCalledWith("Couldn't retry 1 channel", expect.anything())
    expect(success).not.toHaveBeenCalled()
  })
})
