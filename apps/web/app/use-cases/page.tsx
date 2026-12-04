import type { Metadata } from 'next'

import { CtaButtons, PageHero } from '@/components/site'
import { UseCaseCards } from '@/components/use-case-cards'
import { pageMeta } from '@/lib/seo'
import { DOCS, wrap } from '@/lib/site'
import { allCases } from '@/lib/use-cases'

export const metadata: Metadata = pageMeta(
  'Use cases: less copy-paste, more posting',
  'How people use staqly: write once and post everywhere, run your calendar from your phone, get pinged when a post goes out, let an AI fill a week of posts, and reach channels nobody supports.',
  '/use-cases',
)

export default function UseCasesPage() {
  return (
    <main id="main" className="flex-1">
      <PageHero
        eyebrow="Use cases"
        title={
          <>
            Less copy-paste. <span className="sq-gradient-text">More posting.</span>
          </>
        }
      >
        <p className="mt-6 max-w-2xl text-lg leading-relaxed text-muted-foreground">
          Six ways to get your posts out without the tab juggling, from solo creators to busy teams. Each one comes with
          the exact setup.
        </p>
      </PageHero>
      <section aria-labelledby="all-cases" className={`${wrap} py-14 sm:py-20`}>
        <h2 id="all-cases" className="sr-only">
          All use cases
        </h2>
        <UseCaseCards items={allCases} />
      </section>
      <section className="border-t border-border">
        <div className={`${wrap} flex flex-col items-center py-16 text-center sm:py-20`}>
          <h2 className="text-3xl font-semibold tracking-[-0.03em] sm:text-4xl">Not seeing your case?</h2>
          <p className="mt-4 max-w-xl text-muted-foreground">
            The pattern is always the same: write, schedule, relax. The{' '}
            <a href={`${DOCS}/concepts`} className="font-medium text-foreground underline-offset-4 hover:underline">
              concepts guide
            </a>{' '}
            shows how to fit it to anything.
          </p>
          <CtaButtons center />
        </div>
      </section>
    </main>
  )
}
