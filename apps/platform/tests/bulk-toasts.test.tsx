import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { PostSelectionBar } from '@/components/posts/post-list'

import { post } from './fixtures'
import { mockApi, renderWithProviders } from './utils'

const expired = {
  status: 402,
  body: { error: { code: 'plan_expired', message: 'the plan of this workspace has ended' } },
}
const broken = { status: 500, body: { error: { code: 'internal', message: 'the database is busy' } } }

describe('bulk post actions say how they went', () => {
  afterEach(() => vi.restoreAllMocks())

  it('shows only the API error when no post was duplicated, never a success', async () => {
    const success = vi.spyOn(toast, 'success')
    const warning = vi.spyOn(toast, 'warning')

    mockApi({ 'POST /v1/posts/pst_1/duplicate': expired, 'POST /v1/posts/pst_2/duplicate': expired })
    renderWithProviders(<PostSelectionBar selected={[post(), post({ id: 'pst_2' })]} canWrite onClear={() => {}} />)
    await userEvent.click(screen.getByRole('button', { name: 'Duplicate' }))
    await waitFor(() =>
      expect(warning).toHaveBeenCalledWith(
        'This workspace is read-only',
        expect.objectContaining({ id: 'plan-expired' }),
      ),
    )
    expect(warning).toHaveBeenCalledTimes(1)
    expect(success).not.toHaveBeenCalled()
  })

  it('warns with the first error when some failed', async () => {
    const success = vi.spyOn(toast, 'success')
    const warning = vi.spyOn(toast, 'warning')

    mockApi({ 'POST /v1/posts/pst_1/duplicate': post({ id: 'pst_3' }), 'POST /v1/posts/pst_2/duplicate': broken })
    renderWithProviders(<PostSelectionBar selected={[post(), post({ id: 'pst_2' })]} canWrite onClear={() => {}} />)
    await userEvent.click(screen.getByRole('button', { name: 'Duplicate' }))
    await waitFor(() =>
      expect(warning).toHaveBeenCalledWith('1 post duplicated as drafts', {
        description: expect.stringContaining('1 failed: The database is busy'),
      }),
    )
    expect(success).not.toHaveBeenCalled()
  })

  it('warns when Delete deleted nothing, and says why', async () => {
    const success = vi.spyOn(toast, 'success')
    const warning = vi.spyOn(toast, 'warning')

    mockApi({ 'POST /v1/posts/delete': { deleted: [], kept: ['pst_1'], missing: ['pst_2'] } })
    renderWithProviders(<PostSelectionBar selected={[post(), post({ id: 'pst_2' })]} canWrite onClear={() => {}} />)
    await userEvent.click(screen.getByTestId('posts-bulk-delete'))
    await userEvent.click(await screen.findByRole('button', { name: 'Delete 2 posts' }))
    await waitFor(() =>
      expect(warning).toHaveBeenCalledWith('0 posts deleted', {
        description: '1 post kept: they went out, 1 post already deleted',
      }),
    )
    expect(success).not.toHaveBeenCalled()
  })
})
