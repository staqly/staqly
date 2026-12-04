import { cleanup, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { BillingRedirect } from '@/components/settings/billing-redirect'
import { PlanUsagePage } from '@/components/settings/plan-usage-page'
import { afterDiscount, AppShell } from '@/components/shell/app-shell'
import type { Billing, BillingDetails, SubscriptionDiscount, XPosts } from '@/lib/api'
import { qk } from '@/lib/queries'

import { nav } from './navigation'
import { PLANS, UNLOCKED, usage } from './plans-fixtures'
import { makeClient, mockApi, renderWithProviders, sessionFixture } from './utils'

const OFF: BillingDetails = {
  enabled: false,
  subscription: null,
  payment_methods: [],
  invoices: [],
  has_more_invoices: false,
  managed_payments: false,
}

const BILLING_PRO: Billing = {
  enabled: true,
  plan: 'pro',
  subscription_status: 'active',
  plan_expires_at: '2026-11-18T10:00:00Z',
  trial_ends_at: null,
  suspended: false,
  has_customer: true,
  seats: 3,
  trial: 'none',
  trial_review: null,
  trial_revoked: null,
  ended_for: null,
  disputed: false,
}

function invoice(n: number): BillingDetails['invoices'][number] {
  return {
    id: `in_${n}`,
    number: `A-000${n}`,
    created: '2026-10-15T10:00:00Z',
    period_start: null,
    period_end: null,
    total: 3000,
    amount_paid: 3000,
    amount_due: 0,
    currency: 'usd',
    status: 'paid',
    hosted_invoice_url: `https://invoice.stripe.test/${n}`,
    invoice_pdf: `https://invoice.stripe.test/${n}.pdf`,
    amount_refunded: 0,
    disputed: false,
  }
}

const SUBSCRIPTION: NonNullable<BillingDetails['subscription']> = {
  status: 'active',
  current_period_start: '2026-10-15T10:00:00Z',
  current_period_end: '2026-11-15T10:00:00Z',
  cancel_at_period_end: false,
  cancel_at: null,
  canceled_at: null,
  trial_end: null,
  amount: 3000,
  quantity: 3,
  currency: 'usd',
  interval: 'month',
  past_due_for: '',
  discount: null,
}

const DETAILS: BillingDetails = {
  enabled: true,
  subscription: SUBSCRIPTION,
  payment_methods: [{ brand: 'visa', last4: '4242', exp_month: 4, exp_year: 2030, default: true }],
  invoices: [invoice(2)],
  has_more_invoices: true,
  managed_payments: false,
}

const XPOSTS: XPosts = {
  period: '2026-10',
  period_end: '2026-11-01T00:00:00Z',
  unlimited: false,
  included: 100,
  used: 40,
  included_left: 60,
  credits_left: 0,
  credits_expire_at: null,
  left: 60,
  bundles: [{ posts: 200, price: 10 }],
  currency: 'eur',
  link_post_weight: 14,
}

const inDays = (days: number) => new Date(Date.now() + days * 86_400_000 - 60_000).toISOString()

/** Settings, Plan & usage as an owner (cloud) unless a session says otherwise. */
function renderPlan(session: Record<string, unknown> = { role: 'owner', accounts_enabled: true }) {
  const client = makeClient()

  client.setQueryData(qk.session, { ...sessionFixture('cloud'), ...session })

  return renderWithProviders(<PlanUsagePage />, { client })
}

describe('plan & usage', () => {
  beforeEach(() => nav.set('/settings/plan'))

  it('one tab for plan, usage and billing: no Billing tab', async () => {
    mockApi({
      'GET /v1/billing': BILLING_PRO,
      'GET /v1/billing/details': DETAILS,
      'GET /v1/billing/addons': { data: [] },
      'GET /v1/billing/x-posts': XPOSTS,
      'GET /v1/workspace/usage': usage(PLANS[1]),
    })
    renderPlan()
    const tabs = await screen.findByRole('navigation', { name: 'Settings sections' })

    expect(within(tabs).getByRole('link', { name: 'Plan & usage' })).toHaveAttribute('aria-current', 'page')
    expect(within(tabs).queryByRole('link', { name: 'Billing' })).not.toBeInTheDocument()
  })

  it('without online payments: the plan, the usage and a note, no cards or invoices', async () => {
    mockApi({
      'GET /v1/billing': {
        ...BILLING_PRO,
        enabled: false,
        plan: 'starter',
        subscription_status: null,
        has_customer: false,
      },
      'GET /v1/billing/details': OFF,
      'GET /v1/billing/addons': { data: [] },
      'GET /v1/billing/x-posts': XPOSTS,
      'GET /v1/workspace/usage': usage(PLANS[0], { posts_per_month: 12 }),
    })
    renderPlan()

    expect(await screen.findByTestId('billing-off')).toHaveTextContent(/not enabled on this server/)
    expect(screen.getByRole('heading', { level: 2, name: 'Starter plan' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /change plan/i })).toHaveAttribute('href', '/plans')
    expect(screen.getByTestId('usage-meters')).toBeInTheDocument()
    expect(screen.queryByTestId('payments')).not.toBeInTheDocument()
  })

  it('a paying workspace: status, price per user, seats, the next payment, the card, invoices and older pages', async () => {
    const api = mockApi({
      'GET /v1/billing': BILLING_PRO,
      'GET /v1/billing/details': (call: { query: URLSearchParams }) =>
        call.query.get('starting_after') === 'in_2'
          ? { ...DETAILS, subscription: null, payment_methods: [], invoices: [invoice(1)], has_more_invoices: false }
          : DETAILS,
      'GET /v1/billing/addons': { data: [] },
      'GET /v1/billing/x-posts': XPOSTS,
      'GET /v1/workspace/usage': usage(PLANS[1], { posts_per_month: 40 }),
    })
    const user = userEvent.setup()

    renderPlan()
    const summary = await screen.findByTestId('plan-summary')

    await waitFor(() => expect(within(summary).getByTestId('plan-status')).toHaveTextContent('Active'))
    expect(within(summary).getByTestId('plan-facts')).toHaveTextContent('$30 per user / month')
    expect(within(summary).getByTestId('plan-facts')).toHaveTextContent('3 users')
    // The day in this machine's time zone (10:00 UTC is the 16th at UTC+14, the 14th west of UTC-10).
    const due = new Date(SUBSCRIPTION.current_period_end!).toLocaleDateString('en-US', {
      month: 'short',
      day: 'numeric',
      year: 'numeric',
    })

    expect(within(summary).getByTestId('next-payment')).toHaveTextContent(`Next billing date${due}`)
    expect(within(summary).getByTestId('next-payment')).toHaveTextContent(
      'Base plan for 3 users: $90 before add-ons and discounts.',
    )
    expect(within(summary).getByRole('button', { name: /manage billing/i })).toBeInTheDocument()
    expect(within(summary).getByRole('link', { name: 'Change plan' })).toHaveAttribute('href', '/plans')
    expect(screen.getByTestId('payment-methods')).toHaveTextContent('4242')
    expect(screen.getByTestId('payment-methods')).toHaveTextContent('Expires 04/2030')

    const rows = screen.getAllByTestId('invoice-row')

    expect(rows).toHaveLength(1)
    expect(within(rows[0]).getByRole('link', { name: /view/i })).toHaveAttribute(
      'href',
      'https://invoice.stripe.test/2',
    )
    await user.click(screen.getByRole('button', { name: 'Show older invoices' }))
    await waitFor(() => expect(screen.getAllByTestId('invoice-row')).toHaveLength(2))
    expect(screen.queryByRole('button', { name: 'Show older invoices' })).not.toBeInTheDocument()
    expect(api.find('GET', '/v1/billing/details').some((c) => c.query.get('starting_after') === 'in_2')).toBe(true)
  })

  it('an open chargeback shows an alert at the top, and the plan keeps working', async () => {
    mockApi({
      'GET /v1/billing': { ...BILLING_PRO, disputed: true },
      'GET /v1/billing/details': DETAILS,
      'GET /v1/billing/addons': { data: [] },
      'GET /v1/billing/x-posts': XPOSTS,
      'GET /v1/workspace/usage': usage(PLANS[1]),
    })

    renderPlan()

    expect(await screen.findByTestId('payment-disputed')).toHaveTextContent('disputed with the bank')
    expect(screen.getByTestId('payment-disputed')).toHaveTextContent('Everything keeps working')
  })

  it('without a chargeback there is no alert', async () => {
    mockApi({
      'GET /v1/billing': BILLING_PRO,
      'GET /v1/billing/details': DETAILS,
      'GET /v1/billing/addons': { data: [] },
      'GET /v1/billing/x-posts': XPOSTS,
      'GET /v1/workspace/usage': usage(PLANS[1]),
    })

    renderPlan()
    await screen.findByTestId('plan-summary')

    expect(screen.queryByTestId('payment-disputed')).not.toBeInTheDocument()
  })

  it('invoices say Refunded, Partially refunded (with the amount) and Disputed, though Stripe keeps them paid', async () => {
    mockApi({
      'GET /v1/billing': BILLING_PRO,
      'GET /v1/billing/details': {
        ...DETAILS,
        has_more_invoices: false,
        invoices: [
          invoice(1),
          { ...invoice(2), currency: 'eur', total: 1000, amount_paid: 1000, amount_refunded: 1000 },
          { ...invoice(3), amount_refunded: 500 },
          { ...invoice(4), disputed: true },
        ],
      },
      'GET /v1/billing/addons': { data: [] },
      'GET /v1/billing/x-posts': XPOSTS,
      'GET /v1/workspace/usage': usage(PLANS[1]),
    })
    renderPlan()

    await waitFor(() => expect(screen.getAllByTestId('invoice-row')).toHaveLength(4))
    const [paid, refunded, partly, disputed] = screen.getAllByTestId('invoice-row')

    expect(paid).toHaveTextContent('Paid')
    expect(refunded).toHaveTextContent('Refunded')
    expect(refunded).not.toHaveTextContent('Paid')
    expect(within(refunded).queryByTestId('invoice-refunded')).toBeNull()
    expect(partly).toHaveTextContent('Partially refunded')
    expect(within(partly).getByTestId('invoice-refunded')).toHaveTextContent('$5 refunded')
    expect(disputed).toHaveTextContent('Disputed')
  })

  it("platforms with an allowance of their own are lines in one card under the tiles, Buy more next to X's bar", async () => {
    mockApi({
      'GET /v1/billing': BILLING_PRO,
      'GET /v1/billing/details': DETAILS,
      'GET /v1/billing/addons': { data: [] },
      'GET /v1/billing/x-posts': XPOSTS,
      'GET /v1/workspace/usage': usage(PLANS[1], { posts_per_month: 40, x_posts_per_period: 12 }),
    })
    renderPlan()

    const row = await screen.findByTestId('platform-posts')
    const list = within(row).getByRole('list', { name: 'Posts per platform' })
    const x = within(list).getByTestId('platform-posts-x')

    expect(x).toHaveTextContent('Posts')
    expect(x).toHaveTextContent('12 / 100')
    expect(x).toHaveAttribute('data-level', 'ok')
    expect(x).not.toHaveTextContent('Almost full')

    const meter = within(x).getByRole('progressbar', { name: 'X posts' })

    expect(meter).toHaveAttribute('aria-valuenow', '12')
    expect(meter).toHaveAttribute('aria-valuemax', '100')
    expect(meter).toHaveAttribute('aria-valuetext', '12 of 100')
    // Bought posts are bought and explained in X's block, not in a section of their own.
    expect(within(x).getByRole('button', { name: 'Buy more X posts' })).toBeInTheDocument()
    // None bought: nothing about them on the line.
    expect(within(x).queryByTestId('platform-posts-x-bought')).toBeNull()
    expect(within(x).queryByTestId('platform-posts-x-bought-bar')).toBeNull()
    expect(screen.queryByRole('heading', { name: /extra x posts/i })).not.toBeInTheDocument()
    // The tiles stay alike: Posts this month holds no per-platform lines, and no platform has a tile of its own.
    expect(within(screen.getByTestId('meter-Posts this month')).queryByTestId('platform-posts-x')).toBeNull()
    expect(within(screen.getByTestId('usage-meters')).queryByTestId('platform-posts')).toBeNull()
    expect(screen.queryByTestId('meter-X posts this month')).not.toBeInTheDocument()
  })

  it("bought X posts count in the total and show as the bar's muted end, split in a tooltip", async () => {
    mockApi({
      'GET /v1/billing': BILLING_PRO,
      'GET /v1/billing/details': DETAILS,
      'GET /v1/billing/addons': { data: [] },
      'GET /v1/billing/x-posts': {
        ...XPOSTS,
        used: 100,
        included_left: 0,
        credits_left: 200,
        credits_expire_at: '2026-11-24T00:00:00Z',
        left: 200,
      },
      'GET /v1/workspace/usage': usage(PLANS[1], { x_posts_per_period: 100 }),
    })
    const user = userEvent.setup()

    renderPlan()

    const x = await screen.findByTestId('platform-posts-x')
    const bought = await within(x).findByTestId('platform-posts-x-bought')

    expect(bought).toHaveTextContent('100 / 300')
    // The included posts are used up, the bought ones are not: no "Limit reached".
    expect(x).toHaveAttribute('data-level', 'ok')
    expect(x).not.toHaveTextContent('Limit reached')

    const meter = within(x).getByRole('progressbar', { name: 'X posts' })

    expect(meter).toHaveAttribute('aria-valuemax', '300')
    expect(meter).toHaveAttribute('aria-valuetext', '100 of 300 (100 included, 200 bought)')
    expect(within(x).getByTestId('platform-posts-x-bought-bar').style.width).toMatch(/^66\.6/)
    await user.hover(bought)
    expect(await screen.findByRole('tooltip')).toHaveTextContent(
      '100 included in the plan + 200 bought. Included posts are used first; bought ones expire Nov 24.',
    )
  })

  it('LinkedIn is one block with a line for its posts and one for its videos, with the same warnings as X', async () => {
    mockApi({
      'GET /v1/billing': BILLING_PRO,
      'GET /v1/billing/details': DETAILS,
      'GET /v1/billing/addons': { data: [] },
      'GET /v1/billing/x-posts': XPOSTS,
      'GET /v1/workspace/usage': usage(PLANS[1], {
        x_posts_per_period: 12,
        linkedin_posts_per_period: 120,
        linkedin_videos_per_period: 15,
      }),
    })
    renderPlan()

    const list = within(await screen.findByTestId('platform-posts')).getByRole('list', { name: 'Posts per platform' })
    const posts = within(list).getByTestId('platform-posts-linkedin')
    const videos = within(list).getByTestId('platform-posts-linkedin-videos')

    const linkedin = within(list).getByRole('list', { name: 'LinkedIn' })

    expect(within(linkedin).getAllByRole('listitem')).toEqual([posts, videos])
    expect(within(list).getByTestId('platform-linkedin')).toHaveTextContent(/^LinkedIn/)
    expect(posts).toHaveTextContent('Posts')
    expect(within(posts).queryByRole('button')).toBeNull()
    expect(posts).toHaveTextContent('120 / 300')
    expect(posts).toHaveAttribute('data-level', 'ok')
    expect(within(posts).getByRole('progressbar', { name: 'LinkedIn posts' })).toHaveAttribute(
      'aria-valuetext',
      '120 of 300',
    )
    expect(videos).toHaveTextContent('Videos')
    expect(videos).toHaveTextContent('15 / 15')
    expect(videos).toHaveAttribute('data-level', 'full')
    expect(videos).toHaveTextContent('Limit reached')
    expect(within(videos).getByRole('progressbar', { name: 'LinkedIn videos' })).toHaveAttribute('aria-valuemax', '15')
  })

  it('without an X allowance the row says nothing about bought posts', async () => {
    mockApi({
      'GET /v1/billing': BILLING_PRO,
      'GET /v1/billing/details': DETAILS,
      'GET /v1/billing/addons': { data: [] },
      'GET /v1/billing/x-posts': XPOSTS,
      'GET /v1/workspace/usage': usage({ ...PLANS[1], limits: { ...PLANS[1].limits, x_posts_per_period: -1 } }),
    })
    renderPlan()

    const row = await screen.findByTestId('platform-posts')

    expect(within(row).queryByTestId('platform-posts-x')).toBeNull()
    expect(within(row).getByTestId('platform-posts-linkedin')).toHaveTextContent('0 / 300')
    expect(within(row).queryByTestId('x-posts')).toBeNull()
  })

  it('a platform chip warns near its allowance and says when it is used up', async () => {
    mockApi({
      'GET /v1/billing': BILLING_PRO,
      'GET /v1/billing/details': DETAILS,
      'GET /v1/billing/addons': { data: [] },
      'GET /v1/billing/x-posts': XPOSTS,
      'GET /v1/workspace/usage': usage(PLANS[1], { x_posts_per_period: 90 }),
    })
    renderPlan()

    const warn = await screen.findByTestId('platform-posts-x')

    expect(warn).toHaveAttribute('data-level', 'warn')
    expect(warn).toHaveTextContent('90 / 100')
    expect(warn).toHaveTextContent('Almost full')

    cleanup()
    mockApi({
      'GET /v1/billing': BILLING_PRO,
      'GET /v1/billing/details': DETAILS,
      'GET /v1/billing/addons': { data: [] },
      'GET /v1/billing/x-posts': XPOSTS,
      'GET /v1/workspace/usage': usage(PLANS[1], { x_posts_per_period: 100 }),
    })
    renderPlan()

    const full = await screen.findByTestId('platform-posts-x')

    expect(full).toHaveAttribute('data-level', 'full')
    expect(full).toHaveTextContent('Limit reached')
  })

  it('shows no Posts per platform row when no platform has an allowance of its own', async () => {
    mockApi({
      'GET /v1/billing': BILLING_PRO,
      'GET /v1/billing/details': DETAILS,
      'GET /v1/billing/addons': { data: [] },
      'GET /v1/billing/x-posts': XPOSTS,
      'GET /v1/workspace/usage': usage({
        ...PLANS[1],
        limits: {
          ...PLANS[1].limits,
          x_posts_per_period: -1,
          linkedin_posts_per_period: -1,
          linkedin_videos_per_period: -1,
        },
      }),
    })
    renderPlan()

    await screen.findByTestId('meter-Posts this month')
    expect(screen.queryByTestId('platform-posts')).not.toBeInTheDocument()
  })

  it("Stripe's 7-day trial shows 7 days left: it counts to the trial's end, not the plan's end with its grace", async () => {
    const trialEnd = inDays(7)

    mockApi({
      'GET /v1/billing': {
        ...BILLING_PRO,
        plan: 'starter',
        subscription_status: 'trialing',
        plan_expires_at: inDays(10),
        trial_ends_at: trialEnd,
      },
      'GET /v1/billing/details': {
        ...DETAILS,
        subscription: {
          ...SUBSCRIPTION,
          status: 'trialing',
          trial_end: trialEnd,
          current_period_end: trialEnd,
          amount: 1500,
          discount: { code: 'FREE', end: null, percent_off: 100, duration: 'forever' },
        },
        invoices: [],
        has_more_invoices: false,
      },
      'GET /v1/billing/addons': { data: [] },
      'GET /v1/billing/x-posts': XPOSTS,
      'GET /v1/workspace/usage': { ...usage(PLANS[0]), plan_expires_at: inDays(10), trial_ends_at: trialEnd },
    })
    renderPlan()
    const summary = await screen.findByTestId('plan-summary')

    expect(within(summary).getByTestId('plan-status')).toHaveTextContent('Trial · 7 days left')
    expect(within(summary).getByTestId('plan-message')).toHaveTextContent('Any amount due then is charged to your card')
    await waitFor(() =>
      expect(within(summary).getByTestId('next-payment')).toHaveTextContent(
        'Base plan for 3 users: $45 before add-ons and discounts.',
      ),
    )
    expect(await screen.findByText('No invoices yet')).toBeInTheDocument()
    expect(screen.getByText(/not charged until it ends/)).toBeInTheDocument()
  })

  it('during the trial an add-on cannot be bought yet, and the page says why', async () => {
    mockApi({
      'GET /v1/billing': { ...BILLING_PRO, plan: 'starter', subscription_status: 'trialing', trial_ends_at: inDays(5) },
      'GET /v1/billing/details': { ...DETAILS, subscription: { ...SUBSCRIPTION, status: 'trialing' } },
      'GET /v1/billing/addons': {
        data: [
          {
            id: 'channels_pack',
            name: 'Channels pack',
            description: '10 more channels',
            features: [],
            price_month: 9,
            price_year: 86,
            currency: 'eur',
            active: false,
          },
        ],
      },
      'GET /v1/billing/x-posts': XPOSTS,
      'GET /v1/billing/pending-payment': { pending: false },
      'GET /v1/workspace/usage': { ...usage(PLANS[0]), trial_ends_at: inDays(5) },
    })

    renderPlan()

    expect(await screen.findByText('Add-ons come with a paid plan. Choose a plan first.')).toBeInTheDocument()
    expect(within(await screen.findByTestId('addons')).getByRole('button', { name: /add/i })).toHaveAttribute(
      'aria-disabled',
      'true',
    )
  })

  it('the 7-day trial of a server without billing shows 7 days left and Choose a plan', async () => {
    const end = inDays(7)

    mockApi({
      'GET /v1/billing': {
        ...BILLING_PRO,
        enabled: false,
        plan: 'starter',
        subscription_status: null,
        has_customer: false,
        plan_expires_at: end,
        trial_ends_at: end,
      },
      'GET /v1/billing/details': OFF,
      'GET /v1/billing/addons': { data: [] },
      'GET /v1/billing/x-posts': XPOSTS,
      'GET /v1/workspace/usage': { ...usage(PLANS[0]), plan_expires_at: end, trial_ends_at: end },
    })
    renderPlan()
    const summary = await screen.findByTestId('plan-summary')

    expect(within(summary).getByTestId('plan-status')).toHaveTextContent('Trial · 7 days left')
    expect(within(summary).getByRole('link', { name: /choose a plan/i })).toHaveAttribute('href', '/plans')
  })

  it('Managed Payments: no invoices here says Link sends them', async () => {
    mockApi({
      'GET /v1/billing': BILLING_PRO,
      'GET /v1/billing/details': { ...DETAILS, invoices: [], has_more_invoices: false, managed_payments: true },
      'GET /v1/billing/addons': { data: [] },
      'GET /v1/billing/x-posts': XPOSTS,
      'GET /v1/workspace/usage': usage(PLANS[1]),
    })
    renderPlan()

    expect(await screen.findByText('No invoices yet')).toBeInTheDocument()
    expect(screen.getByText(/emails from Link/)).toBeInTheDocument()
  })

  it('people who do not manage the workspace see the plan and usage, no billing', async () => {
    const api = mockApi({
      'GET /v1/billing/x-posts': XPOSTS,
      'GET /v1/workspace/usage': usage(PLANS[1], { posts_per_month: 40 }),
    })

    renderPlan({ role: 'editor', accounts_enabled: true })
    expect(await screen.findByRole('heading', { level: 2, name: 'Plus plan' })).toBeInTheDocument()
    expect(screen.getByText('Owners and admins of this workspace change the plan.')).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: /change plan/i })).not.toBeInTheDocument()
    expect(screen.queryByTestId('payments')).not.toBeInTheDocument()
    expect(await screen.findByTestId('x-posts')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Buy more X posts' })).not.toBeInTheDocument()
    expect(api.find('GET', '/v1/billing')).toHaveLength(0)
    expect(api.find('GET', '/v1/billing/details')).toHaveLength(0)
    expect(api.find('GET', '/v1/billing/addons')).toHaveLength(0)
  })

  it('local: unlocked, no billing at all', async () => {
    const api = mockApi({ 'GET /v1/workspace/usage': usage(UNLOCKED) })

    renderWithProviders(<PlanUsagePage />, { mode: 'local' })
    expect(await screen.findByRole('heading', { level: 2, name: 'Community Edition' })).toBeInTheDocument()
    expect(screen.queryByTestId('plan-facts')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /manage billing/i })).not.toBeInTheDocument()
    expect(api.calls.filter((c) => c.path.startsWith('/v1/billing'))).toHaveLength(0)
  })

  it.each(['checkout', 'credits'])('a %s return acknowledges checkout before payment is confirmed', async (key) => {
    window.history.replaceState(null, '', `/settings/plan?${key}=success`)
    mockApi({
      'GET /v1/billing': BILLING_PRO,
      'GET /v1/billing/details': DETAILS,
      'GET /v1/billing/addons': { data: [] },
      'GET /v1/billing/x-posts': XPOSTS,
      'GET /v1/workspace/usage': usage(PLANS[1]),
    })
    renderPlan()

    expect(await screen.findByText('Checkout complete')).toBeInTheDocument()
    expect(screen.queryByText('Payment received')).not.toBeInTheDocument()
    expect(window.location.search).toBe('')
  })

  it('/settings/billing forwards to Plan & usage with its query (old links, Stripe return URLs)', async () => {
    window.history.replaceState(null, '', '/settings/billing?checkout=switched')
    renderWithProviders(<BillingRedirect />)
    await waitFor(() => expect(nav.replace.mock.calls[0]?.[0]).toBe('/settings/plan?checkout=switched'))
    window.history.replaceState(null, '', '/')
  })
})

// The banner shows once the usage is in; a moment more lets a wrong subscription read show.
const settled = () => new Promise((resolve) => setTimeout(resolve, 50))
const withDiscount = (discount: SubscriptionDiscount | null): BillingDetails => ({
  ...DETAILS,
  subscription: { ...SUBSCRIPTION, status: 'trialing', amount: 1500, quantity: 2, discount },
})
const FRIENDS: SubscriptionDiscount = { code: 'FRIENDS', end: null, percent_off: 100, duration: 'forever' }
const SPRING20: SubscriptionDiscount = {
  code: 'SPRING20',
  end: null,
  percent_off: 20,
  duration: 'repeating',
  duration_in_months: 3,
}

// In the free Starter trial (an end date, no subscription) unless a billing state is given.
function shell(
  plan = PLANS[0],
  billing: unknown = { ...BILLING_PRO, plan: 'starter', subscription_status: null },
  onboarded = true,
  {
    details,
    role = 'owner',
    discount = null,
  }: { details?: unknown; role?: string; discount?: SubscriptionDiscount | null } = {},
) {
  const client = makeClient()
  const status = (billing as { subscription_status: string | null }).subscription_status
  const trial = status === null || status === 'trialing'

  client.setQueryData(qk.session, { ...sessionFixture('cloud'), role, accounts_enabled: true, onboarded })
  mockApi({
    ...(details ? { 'GET /v1/billing/details': details } : {}),
    'GET /v1/collections': { data: [] },
    'GET /v1/workspace/usage': {
      ...usage(plan),
      plan_expires_at: trial ? '2026-10-27T10:00:00Z' : null,
      trial_ends_at: trial ? inDays(3) : null,
      trial_discount: discount,
    },
    'GET /v1/billing': billing,
    'GET /v1/plans': { data: PLANS },
  })
  nav.set('/schedule')
  renderWithProviders(
    <AppShell>
      <div>page</div>
    </AppShell>,
    { client },
  )
}

describe('user menu', () => {
  it('Getting started comes first while the welcome is unfinished, and is gone once it is done', async () => {
    shell(PLANS[0], undefined, false)
    const user = userEvent.setup()

    await user.click((await screen.findAllByTestId('user-menu-trigger'))[0])
    let menu = await screen.findByRole('menu')
    const items = within(menu).getAllByRole('menuitem')
    const first = items.findIndex((i) => i.textContent?.includes('Getting started'))

    expect(first).toBeGreaterThanOrEqual(0)
    expect(items.findIndex((i) => i.textContent?.includes('Choose a plan'))).toBeGreaterThan(first)
    expect(items.findIndex((i) => i.textContent?.includes('Workspace settings'))).toBeGreaterThan(first)
    await user.keyboard('{Escape}')
    cleanup()

    shell(PLANS[0], undefined, true)
    await user.click((await screen.findAllByTestId('user-menu-trigger'))[0])
    menu = await screen.findByRole('menu')
    expect(within(menu).queryByTestId('menu-getting-started')).not.toBeInTheDocument()
  })

  it('in the trial: the sidebar counts the days down and leads to the plans', async () => {
    shell()

    const banner = await screen.findByTestId('trial-banner')

    expect(banner).toHaveTextContent('3 days left in your trial')
    expect(within(banner).getByRole('link', { name: /Upgrade/ })).toHaveAttribute('href', '/plans')
  })

  describe('in a Stripe trial with a promotion code', () => {
    const trialing = { ...BILLING_PRO, plan: 'starter', subscription_status: 'trialing' }

    it('100% off forever: free forever with the code, and View plan instead of Upgrade', async () => {
      shell(PLANS[0], trialing, true, { discount: FRIENDS, details: withDiscount(FRIENDS) })

      const banner = await screen.findByTestId('trial-banner')

      await waitFor(() =>
        expect(within(banner).getByTestId('trial-message')).toHaveTextContent(
          /^Starter until .+, then free forever with code FRIENDS\.$/,
        ),
      )
      expect(within(banner).getByRole('link', { name: 'View plan' })).toHaveAttribute('href', '/settings/plan')
      expect(within(banner).queryByRole('link', { name: /Upgrade/ })).not.toBeInTheDocument()
    })

    it('20% off for 3 months: the discounted charge and the code', async () => {
      shell(PLANS[0], trialing, true, { discount: SPRING20, details: withDiscount(SPRING20) })

      const banner = await screen.findByTestId('trial-banner')

      await waitFor(() =>
        expect(within(banner).getByTestId('trial-message')).toHaveTextContent(
          'then $24 / month with code SPRING20 (20% off for 3 months).',
        ),
      )
      expect(within(banner).getByRole('link', { name: 'View plan' })).toHaveAttribute('href', '/settings/plan')
    })

    it('no discount in the usage (none, or set to cancel): unchanged, Upgrade, the subscription not read', async () => {
      const details = vi.fn<() => BillingDetails>(() => withDiscount(FRIENDS))

      shell(PLANS[0], trialing, true, { details })
      const banner = await screen.findByTestId('trial-banner')

      await settled()

      expect(within(banner).getByTestId('trial-message')).toHaveTextContent('Pick a plan to keep posting')
      expect(within(banner).getByRole('link', { name: /Upgrade/ })).toHaveAttribute('href', '/plans')
      expect(details).not.toHaveBeenCalled()
    })

    it.each([
      [FRIENDS, /^Starter until .+, then free forever with code FRIENDS\.$/],
      [SPRING20, /^Starter until .+, then code SPRING20 \(20% off for 3 months\) applies\.$/],
    ])('a member learns the code %#: no price, no button, no billing details read', async (discount, message) => {
      const details = vi.fn<() => BillingDetails>(() => withDiscount(discount))

      shell(PLANS[0], trialing, true, { role: 'editor', discount, details })
      const banner = await screen.findByTestId('trial-banner')

      await waitFor(() => expect(within(banner).getByTestId('trial-message')).toHaveTextContent(message))
      expect(within(banner).queryByRole('link')).not.toBeInTheDocument()
      expect(screen.getByTestId('trial-icon').tagName).not.toBe('A')
      expect(details).not.toHaveBeenCalled()
    })

    it('a member without a discount: still asks an owner or admin', async () => {
      shell(PLANS[0], trialing, true, { role: 'viewer' })
      const banner = await screen.findByTestId('trial-banner')

      await settled()

      expect(within(banner).getByTestId('trial-message')).toHaveTextContent('Ask an owner or admin')
      expect(within(banner).queryByRole('link')).not.toBeInTheDocument()
    })

    it('what the trial turns into: free when an amount covers the price, no price when it is unknown', () => {
      const sub = { ...SUBSCRIPTION, amount: 1500, quantity: 2 }

      expect(
        afterDiscount(sub, { code: 'BIG', end: null, amount_off: 5000, currency: 'usd', duration: 'forever' }),
      ).toBe('free forever with code BIG')
      expect(afterDiscount(sub, { code: 'TEN', end: null, amount_off: 1000, currency: 'usd', duration: 'once' })).toBe(
        '$20 / month with code TEN ($10 off the first payment)',
      )
      expect(
        afterDiscount(sub, { code: 'ALL', end: null, percent_off: 100, duration: 'repeating', duration_in_months: 2 }),
      ).toBe('$0 / month with code ALL (100% off for 2 months)')
      expect(
        afterDiscount({ ...sub, amount: 0 }, { code: 'HALF', end: null, percent_off: 50, duration: 'forever' }),
      ).toBe('code HALF (50% off) applies')
      expect(afterDiscount(undefined, FRIENDS)).toBe('free forever with code FRIENDS')
      expect(
        afterDiscount(undefined, { code: 'BIG', end: null, amount_off: 5000, currency: 'usd', duration: 'forever' }),
      ).toBe('code BIG ($50 off) applies')
    })
  })

  it('in the trial: a highlighted Choose a plan, no Plan & usage (it is in the workspace menu)', async () => {
    shell()
    const user = userEvent.setup()

    await user.click((await screen.findAllByTestId('user-menu-trigger'))[0])
    const menu = await screen.findByRole('menu')

    expect(await within(menu).findByTestId('menu-upgrade')).toHaveTextContent('Choose a plan')
    expect(within(menu).queryByRole('menuitem', { name: 'Plan & usage' })).not.toBeInTheDocument()
  })

  it('paying for Plus: Upgrade to the next plan, Pro', async () => {
    shell(PLANS[1], { ...BILLING_PRO, plan: 'plus' })
    const user = userEvent.setup()

    await user.click((await screen.findAllByTestId('user-menu-trigger'))[0])
    const menu = await screen.findByRole('menu')

    expect(await within(menu).findByTestId('menu-upgrade')).toHaveTextContent('Upgrade to Pro')
  })

  it('on the top plan (Business): no upgrade and no Plan & usage', async () => {
    shell(PLANS[3], { ...BILLING_PRO, plan: 'business' })
    const user = userEvent.setup()

    await user.click((await screen.findAllByTestId('user-menu-trigger'))[0])
    const menu = await screen.findByRole('menu')

    expect(within(menu).queryByRole('menuitem', { name: 'Plan & usage' })).not.toBeInTheDocument()
    await waitFor(() => expect(within(menu).queryByTestId('menu-upgrade')).not.toBeInTheDocument())
  })
})
