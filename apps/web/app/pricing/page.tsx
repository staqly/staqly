import { ArrowRight, Check } from 'lucide-react'
import type { Metadata } from 'next'
import Link from 'next/link'

import { AddonCards, PricingCards } from '@/components/pricing'
import { PageHero, SectionHead } from '@/components/site'
import { TerminalCard } from '@/components/terminal'
import { FAQ, TRIAL_DAYS } from '@/lib/plans'
import { pageMeta } from '@/lib/seo'
import { DOCS, INSTALL, arrowLink, wrap } from '@/lib/site'

export const metadata: Metadata = pageMeta(
  'Pricing',
  `Simple per-user pricing, tax included: Starter 15, Plus 29, Pro 59, Business 99 a month (CHF, EUR or USD by country), 20 % or more off yearly. Every plan has the editors, analytics and AI assistant; Starter has a 7-day free trial.`,
  '/pricing',
)

// What no plan leaves out (lib/plans.ts, apps/docs/content/docs/plans.mdx).
const included = [
  'Calendar, queues and recurring schedules',
  'One composer, a tailored version and preview for every channel',
  'Design, video and audio editors, media library',
  'The AI assistant, from a shared monthly AI allowance',
  'Preview links your clients can comment on',
  'Publishing and performance analytics',
  'Hook up your own AI agents (MCP), REST API, SDKs and CLI',
  'The full history of every post, plus signed webhooks',
]

// Worries answered up front; every line is a fact from lib/plans.ts FAQ and plans.mdx.
const worries: [string, string][] = [
  [
    'Cancel whenever',
    'From Settings → Plan & usage, any time. You keep your plan until the end of the period you paid for.',
  ],
  [
    'Trial without surprises',
    `Starter is free for ${TRIAL_DAYS} days. Nothing is charged until the trial ends, and you can cancel before.`,
  ],
  [
    'Hit your limit? No surprise bill',
    'We never bill overages automatically. When the AI allowance runs out, new AI requests pause until the monthly reset, an AI pack or an upgrade; manual editing keeps working.',
  ],
  [
    'Your work stays yours',
    'If a trial ends and no plan is paid for, the workspace turns read-only: you can still read and export everything, and nothing is deleted.',
  ],
]

export default function PricingPage() {
  return (
    <main id="main" className="flex-1">
      <PageHero
        eyebrow="Pricing"
        title={
          <>
            Try Starter free for {TRIAL_DAYS} days. <span className="sq-gradient-text">Then grow at your pace.</span>
          </>
        }
      >
        <p className="mt-6 max-w-2xl text-lg leading-relaxed text-muted-foreground">
          Write once, publish everywhere, see what worked. Pick the room your workspace needs; prices are per user, tax
          included, and no plan hides a feature.
        </p>
      </PageHero>
      <section aria-labelledby="plans" className={`${wrap} py-14 sm:py-20`}>
        <h2 id="plans" className="sr-only">
          Plans
        </h2>
        <PricingCards />
        <aside className="mx-auto mt-12 max-w-3xl rounded-2xl border border-border bg-card p-6">
          <h2 className="font-semibold">Coming soon: turn what worked into your next post</h2>
          <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
            Planned: AI performance summaries and recommendations on Plus and above, scheduled reports on Pro and above,
            and client-ready exports on Business. These features are not available yet; timing and plan allocation may
            change. Choose your plan for what you can use today.
          </p>
        </aside>
      </section>

      <section aria-labelledby="addons" className={`${wrap} pb-14 sm:pb-20`}>
        <SectionHead eyebrow="Add-ons" title={<span id="addons">Need more of one thing? Add it.</span>}>
          Per workspace, on any paid plan, billed with it monthly or yearly. Remove one whenever you like.
        </SectionHead>
        <AddonCards />
      </section>

      <section aria-labelledby="worries" className={`${wrap} pb-6 sm:pb-10`}>
        <h2 id="worries" className="sr-only">
          Good to know before you start
        </h2>
        <ul className="mx-auto grid max-w-6xl gap-3 sm:grid-cols-2 lg:grid-cols-4">
          {worries.map(([t, d]) => (
            <li key={t} className="rounded-2xl border border-border bg-card p-5">
              <p className="flex gap-2 font-semibold">
                <Check className="mt-1 size-4 shrink-0 text-brand" aria-hidden /> {t}
              </p>
              <p className="mt-2 text-sm leading-relaxed text-muted-foreground">{d}</p>
            </li>
          ))}
        </ul>
      </section>

      <section className="border-y border-border bg-card/40">
        <div className={`${wrap} grid gap-12 py-20 sm:py-24 lg:grid-cols-[minmax(0,0.8fr)_minmax(0,1.2fr)]`}>
          <SectionHead eyebrow="On every plan" title="Every tool, on every plan.">
            No feature paywalls. Bigger plans simply add room: channels, new posts a month, AI allowance, X and LinkedIn
            posts, and storage.
          </SectionHead>
          <ul className="grid content-start gap-x-8 gap-y-4 sm:grid-cols-2">
            {included.map((f) => (
              <li key={f} className="flex gap-3 text-[15px] leading-relaxed">
                <Check className="mt-1 size-4 shrink-0 text-brand" /> {f}
              </li>
            ))}
          </ul>
        </div>
      </section>

      <section aria-labelledby="faq" className={`${wrap} py-20 sm:py-24`}>
        <div className="flex flex-wrap items-end justify-between gap-4">
          <SectionHead eyebrow="FAQ" title={<span id="faq">Good questions</span>} />
          <Link href="/pricing/compare" className={arrowLink}>
            Compare every feature <ArrowRight className="size-4" />
          </Link>
        </div>
        <div className="mt-10 grid gap-3 md:grid-cols-2">
          {FAQ.slice(0, 6).map(([q, a]) => (
            <div key={q} className="rounded-2xl border border-border bg-card p-6">
              <h3 className="font-semibold">{q}</h3>
              <p className="mt-2 text-sm leading-relaxed text-muted-foreground">{a}</p>
            </div>
          ))}
        </div>
      </section>

      <section className={`${wrap} pb-20 sm:pb-24`}>
        <div className="grid gap-10 rounded-3xl border border-dashed border-border p-7 sm:p-10 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)] lg:items-center">
          <div>
            <p className="text-sm font-semibold text-brand-strong">Community Edition</p>
            <h2 className="mt-3 text-2xl font-semibold tracking-tight">Prefer to tinker? Run it yourself, free.</h2>
            <p className="mt-3 leading-relaxed text-muted-foreground">
              Staqly is open source (AGPL-3.0). Run it on your own computer or server with no plan limits; you take care
              of backups and updates.
            </p>
            <a href={`${DOCS}/quickstart`} className={`mt-6 ${arrowLink} pointer-coarse:mt-3.5`}>
              Self-hosting quickstart <ArrowRight className="size-4" />
            </a>
          </div>
          <TerminalCard code={`$ ${INSTALL}`} />
        </div>
      </section>
    </main>
  )
}
