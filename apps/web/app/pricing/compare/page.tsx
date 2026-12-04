import type { Metadata } from 'next'

import { ComparePicker, CompareTable } from '@/components/compare-table'
import { Breadcrumb, CtaButtons, PageHero } from '@/components/site'
import { FAQ } from '@/lib/plans'
import { ldJson, pageMeta } from '@/lib/seo'
import { wrap } from '@/lib/site'

export const metadata: Metadata = pageMeta(
  'Compare plans',
  'Starter, Plus, Pro and Business side by side, per user: channels, posts, AI, storage, team tools and support. Every plan includes the editors, analytics and AI assistant; yearly billing saves 20 % or more.',
  '/pricing/compare',
)

const faqLd = {
  '@context': 'https://schema.org',
  '@type': 'FAQPage',
  mainEntity: FAQ.map(([q, a]) => ({ '@type': 'Question', name: q, acceptedAnswer: { '@type': 'Answer', text: a } })),
}

export default function ComparePage() {
  return (
    <main id="main" className="flex-1">
      <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: ldJson(faqLd) }} />
      <PageHero eyebrow={<Breadcrumb items={[['Pricing', '/pricing']]} />} title="Every plan, side by side">
        <p className="mt-6 max-w-2xl text-lg leading-relaxed text-muted-foreground">
          Every plan has every tool. What changes is the room: channels, posts, AI and storage. The nerdy details are in
          the table.
        </p>
        <CtaButtons />
      </PageHero>

      <section aria-labelledby="matrix" className={`${wrap} py-12 sm:py-16`}>
        <h2 id="matrix" className="sr-only">
          Features by plan
        </h2>
        <div className="grid gap-6">
          <CompareTable />
          <ComparePicker />
        </div>
      </section>

      <section aria-labelledby="faq" className="border-t border-border bg-card/40">
        <div className={`${wrap} py-16 sm:py-20`}>
          <h2 id="faq" className="text-2xl font-semibold tracking-[-0.03em]">
            Good questions
          </h2>
          <div className="mt-6 grid gap-3 md:grid-cols-2">
            {FAQ.map(([q, a]) => (
              <div key={q} className="rounded-2xl border border-border bg-background p-5">
                <h3 className="font-semibold">{q}</h3>
                <p className="mt-2 text-sm leading-relaxed text-muted-foreground">{a}</p>
              </div>
            ))}
          </div>
        </div>
      </section>
    </main>
  )
}
