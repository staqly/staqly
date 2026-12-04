import { HeroDemo } from '@staqly/brand/hero-demo'
import { ProviderTile } from '@staqly/brand/providers'
import { ArrowRight, Check, Plus, Sparkles } from 'lucide-react'
import type { Metadata } from 'next'
import Link from 'next/link'
import type { ReactNode } from 'react'

import { Rotator } from '@/components/rotator'
import { PhoneShot, Shot } from '@/components/shot'
import { Eyebrow, SectionHead, TrialNote } from '@/components/site'
import { TerminalCard } from '@/components/terminal'
import { ToolPreview } from '@/components/tool-preview'
import { ToolCards } from '@/components/tools/tool-cards'
import { UseCaseCards } from '@/components/use-case-cards'
import { CHANNELS } from '@/lib/channels'
import { faqs } from '@/lib/faqs'
import { PLANS } from '@/lib/plans'
import { HOME_TITLE, SITE_LD, ldJson, pageMeta } from '@/lib/seo'
import {
  DESCRIPTION,
  DOCS,
  GITHUB,
  INSTALL,
  SIGNUP,
  SITE_URL,
  arrowLink,
  btnPrimary,
  btnSecondary,
  wrap,
  wrapWide,
} from '@/lib/site'
import { TOOLS } from '@/lib/tools'
import { allCases } from '@/lib/use-cases'

const ROTATING = ['Instagram', 'LinkedIn', 'TikTok', 'YouTube', 'Threads', 'X']

function Hero() {
  return (
    <section className="relative isolate overflow-hidden">
      <div aria-hidden className="sq-grid-bg absolute inset-0 -z-10" />
      <div
        aria-hidden
        className="sq-glow absolute -top-48 left-1/2 -z-10 h-[34rem] w-[min(64rem,160vw)] -translate-x-1/2"
      />
      <div className={`${wrap} flex flex-col items-center pt-14 text-center sm:pt-20`}>
        <p className="inline-flex max-w-full items-center gap-2 rounded-full border border-border bg-card/80 px-3 py-1.5 text-xs font-medium text-muted-foreground shadow-sm backdrop-blur">
          <Sparkles className="size-3.5 shrink-0 text-brand" /> Your AI social media manager
        </p>
        <h1 className="mt-7 max-w-4xl text-[2.6rem] leading-[1.02] font-semibold tracking-[-0.05em] text-balance sm:text-6xl lg:text-[4.6rem]">
          Your social media on autopilot. <span className="sq-gradient-text">You just approve.</span>
        </h1>
        <p className="mt-6 max-w-2xl text-lg leading-relaxed text-pretty text-muted-foreground sm:text-xl">
          Tell Staqly what’s coming up. It writes the posts, makes the pictures and videos, and publishes them on{' '}
          <Rotator words={ROTATING} /> at the right time. Nothing goes out without your OK.
        </p>
        <div className="mt-9 flex flex-wrap justify-center gap-3">
          <a href={SIGNUP} className={`${btnPrimary} h-12 px-6 text-base`}>
            Start free trial <ArrowRight className="size-4" />
          </a>
          <Link href="/#ai" className={`${btnSecondary} h-12 px-6 text-base`}>
            Meet the assistant
          </Link>
        </div>
        <TrialNote className="mt-5" />
      </div>

      {/* The product: the real calendar, with the loop (an agent writes, the schedule publishes) and the phone
          floating over it. Phones get the loop alone; a whole dashboard would be too small to read there. */}
      <div className={`${wrapWide} relative mt-14 pb-16 sm:mt-20 sm:pb-24`}>
        <div aria-hidden className="sq-halo absolute inset-x-0 -top-10 bottom-0 -z-10" />
        <div className="hidden sm:block lg:mr-40 lg:ml-24">
          <Shot
            name="calendar"
            eager
            from="40rem"
            alt="The staqly calendar, week view: a tip at 09:00 every weekday on Threads, X and LinkedIn, a product launch on Monday at 13:00 and a live Q&A on Wednesday at 17:00"
            sizes="(min-width: 80rem) 960px, (min-width: 64rem) calc(100vw - 20rem), calc(100vw - 4rem)"
          />
        </div>
        <div className="mx-auto max-w-md sm:absolute sm:right-8 sm:-bottom-2 sm:w-[25rem] lg:right-8 lg:bottom-6 xl:right-[max(2rem,calc(50%-38rem))]">
          <HeroDemo colorway="dark" />
        </div>
        <div className="absolute bottom-10 left-8 hidden w-44 lg:block xl:left-[max(2rem,calc(50%-38rem))]">
          <PhoneShot sizes="164px" className="sq-float" />
        </div>
      </div>
    </section>
  )
}

function ChannelStrip() {
  const tiles = CHANNELS.filter(([id]) => id !== 'custom')

  return (
    <section aria-labelledby="strip" className="border-y border-border bg-card/40 py-8">
      <p id="strip" className="px-5 text-center text-sm text-balance text-muted-foreground">
        One post. Every platform your audience scrolls.
      </p>
      <div className="sq-marquee-wrap mt-6 overflow-hidden">
        <ul className="sq-marquee flex w-max gap-3">
          {[...tiles, ...tiles].map(([id, name], i) => (
            <li
              key={`${id}-${i}`}
              aria-hidden={i >= tiles.length || undefined}
              className="flex h-12 items-center gap-2.5 rounded-xl border border-border bg-background px-3.5 text-sm font-medium whitespace-nowrap"
            >
              <ProviderTile id={id} name={name} colorway="dark" className="size-7 shrink-0 rounded-md" />
              {name}
            </li>
          ))}
        </ul>
      </div>
    </section>
  )
}

const stats: { to?: number; text?: string; label: string }[] = [
  { to: CHANNELS.length - 1, label: 'platforms from one calendar' },
  { to: 1, label: 'post written, every channel covered' },
  { text: 'Allow', label: 'on every change the AI wants to make' },
  { text: 'Free', label: 'to run on your own machine: it’s open source' },
]

/** Facts, not testimonials: what you get, counted. */
function Stats() {
  return (
    <section aria-label="Staqly in numbers" className={`${wrap} py-14 sm:py-20`}>
      <dl className="grid grid-cols-2 gap-x-6 gap-y-10 lg:grid-cols-4">
        {stats.map((s) => (
          <div key={s.label} className="sq-reveal border-l-2 border-brand/60 pl-5">
            <dt className="sr-only">{s.label}</dt>
            <dd className="sq-gradient-text text-5xl font-semibold tracking-[-0.04em] tabular-nums sm:text-6xl">
              {s.text ?? (
                <>
                  <span className="sr-only">{s.to}</span>
                  <span aria-hidden className="sq-count" style={{ '--to': s.to } as React.CSSProperties} />
                </>
              )}
            </dd>
            <dd aria-hidden className="mt-2 text-sm leading-snug text-pretty text-muted-foreground">
              {s.label}
            </dd>
          </div>
        ))}
      </dl>
    </section>
  )
}

const audiences: { who: string; title: string; body: string }[] = [
  {
    who: 'Creators',
    title: 'Post every day. Without living in five apps.',
    body: 'Batch the week’s reels and captions on Sunday. Staqly sends one out every evening at 18:00, on Instagram, TikTok and Threads at once.',
  },
  {
    who: 'Agencies and small teams',
    title: 'Every client. Every account. One calendar.',
    body: 'A space per brand, teammates with their own roles, and a preview link clients can comment on, without an account.',
  },
  {
    who: 'Founders',
    title: 'No social media manager? Now you have one.',
    body: 'Ask the assistant for a week of launch posts. Read them over coffee, tap Allow, and get back to building.',
  },
]

function Audiences() {
  return (
    <section className="border-y border-border bg-card/40">
      <div className={`${wrap} py-20 sm:py-28`}>
        <SectionHead eyebrow="Who it’s for" title="For people who post more than they have time for." />
        <div className="mt-12 grid gap-10 md:grid-cols-3 md:gap-8">
          {audiences.map((a, i) => (
            <div key={a.who} className="sq-reveal border-t-2 border-brand/70 pt-6">
              <p className="font-mono text-xs tracking-wider text-brand-strong uppercase">
                0{i + 1} · {a.who}
              </p>
              <h3 className="mt-3 text-xl leading-snug font-semibold tracking-tight text-balance">{a.title}</h3>
              <p className="mt-3 leading-relaxed text-muted-foreground">{a.body}</p>
            </div>
          ))}
        </div>
      </div>
    </section>
  )
}

function Bullets({ items }: { items: ReactNode[] }) {
  return (
    <ul className="mt-6 space-y-3">
      {items.map((b, i) => (
        <li key={i} className="flex gap-3 text-[15px] leading-relaxed">
          <Check className="mt-1 size-4 shrink-0 text-brand" /> <span>{b}</span>
        </li>
      ))}
    </ul>
  )
}

function Chip({ children }: { children: ReactNode }) {
  return (
    <span className="inline-flex items-center rounded-full border border-border bg-card px-3 py-1 font-mono text-xs text-muted-foreground">
      {children}
    </span>
  )
}

const steps: { title: string; body: string; bullets: ReactNode[]; chips?: string[]; shot: ReactNode }[] = [
  {
    title: 'Write it once. Fit it everywhere.',
    body: 'One text for every channel, or let the assistant draft it. Shorten it for X, add a title for YouTube, and a check before publishing catches anything a platform would refuse. No more “why did this get cut off?”.',
    bullets: [
      'Pictures, videos and a thread of comments under the post',
      'Design and Video right under the text, for the visual',
      'Tags that become hashtags where the platform has none',
    ],
    shot: (
      <Shot
        name="composer"
        alt="The post composer: a title, four channels (Bluesky, a newsletter, LinkedIn and X) with a tab each for its own text, the shared text with a 145/300 counter, and Upload, From library, Design and Video under it"
        sizes="(min-width: 64rem) 640px, calc(100vw - 2.5rem)"
        crop="aspect-[1060/715] object-top"
      />
    ),
  },
  {
    title: 'Set the rhythm. Forget the alarm.',
    body: 'Drop a post on a day, or set a pace once: every weekday at 09:00, every evening at 18:00. Staqly picks the next waiting post each time. Plans changed? Drag it, from your desk or your phone.',
    bullets: [
      'Day, week, month and list views, in your time zone',
      'Schedules per collection that survive daylight saving',
      'Repeat a post every week or every month',
    ],
    chips: ['Weekdays at 09:00', 'next waiting post', 'LinkedIn · X · Threads'],
    shot: (
      <>
        <Shot
          name="calendar-week"
          alt="The calendar's week view with a scheduled tip at 09:00 every weekday and two product posts"
          sizes="(min-width: 64rem) 640px, calc(100vw - 2.5rem)"
          className="hidden sm:block"
        />
        <PhoneShot sizes="228px" className="mx-auto w-60 sm:hidden" />
      </>
    ),
  },
  {
    title: 'It goes out. You get on with your day.',
    body: 'At its time every channel publishes on its own. If a platform says no, Staqly retries, tells you why, and the other channels still go out. You find out from a ping, not from an angry client.',
    bullets: [
      'Failed channels retry on their own first',
      'Alerts on Telegram, Slack, Discord, ntfy or email',
      'The full history of every post: who wrote it, where it went',
    ],
    shot: (
      <Shot
        name="posts"
        alt="A collection of posts: 8 scheduled, 4 drafts, 20 published and 2 failed, the failed ones under Needs attention, the upcoming ones with their channels and times"
        sizes="(min-width: 64rem) 640px, calc(100vw - 2.5rem)"
        crop="aspect-[1060/620] object-top"
      />
    ),
  },
]

function HowItWorks() {
  return (
    <section id="how" className="scroll-mt-16">
      <div className={`${wrap} py-20 sm:py-28`}>
        <SectionHead eyebrow="How it works" title="From idea to everywhere in three steps." center>
          No pasting the same post into five apps. No alarm for 9 am. This is the real app, not a mockup.
        </SectionHead>
        <ol className="mt-16 space-y-20 sm:mt-20 sm:space-y-28">
          {steps.map((s, i) => (
            <li
              key={s.title}
              className="grid items-center gap-10 lg:grid-cols-[minmax(0,0.85fr)_minmax(0,1.15fr)] lg:gap-14"
            >
              <div className={i % 2 ? 'lg:order-2' : ''}>
                <span className="sq-gradient-text font-mono text-5xl font-semibold tracking-tight">0{i + 1}</span>
                <h3 className="mt-3 text-3xl font-semibold tracking-[-0.03em] text-balance">{s.title}</h3>
                <p className="mt-4 text-lg leading-relaxed text-pretty text-muted-foreground">{s.body}</p>
                {s.chips && (
                  <div className="mt-5 flex flex-wrap gap-2">
                    {s.chips.map((c) => (
                      <Chip key={c}>{c}</Chip>
                    ))}
                  </div>
                )}
                <Bullets items={s.bullets} />
              </div>
              <div className={`sq-reveal min-w-0 ${i % 2 ? 'lg:order-1' : ''}`}>{s.shot}</div>
            </li>
          ))}
        </ol>
      </div>
    </section>
  )
}

const prompts = [
  'Write three posts for next week’s launch and schedule them',
  'Post a tip every weekday at 09:00 on LinkedIn and X',
  'Make a 9:16 video of our new product for TikTok',
  'Which posts failed this week, and why?',
]

function Ai() {
  return (
    <section id="ai" className="scroll-mt-16 border-y border-border bg-card/40">
      <div className={`${wrap} grid items-center gap-12 py-20 sm:py-28 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]`}>
        <div>
          <SectionHead
            eyebrow="Your AI social media manager"
            title={
              <>
                Just ask. <span className="sq-gradient-text">It does the rest.</span>
              </>
            }
          >
            The assistant writes the posts, makes the pictures and videos, fills the calendar and tells you what failed.
            Every change waits for your Allow, so it never posts behind your back.
          </SectionHead>
          <ul className="mt-8 grid gap-2.5">
            {prompts.map((p) => (
              <li
                key={p}
                className="sq-reveal flex items-center gap-3 rounded-2xl border border-border bg-background px-4 py-3 text-[15px]"
              >
                <Sparkles className="size-4 shrink-0 text-brand" />
                <span>“{p}”</span>
              </li>
            ))}
          </ul>
          <p className="mt-5 inline-flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
            Then:
            <span className="rounded-lg bg-brand px-2.5 py-1 text-xs font-semibold text-background">Allow</span>
            <span className="rounded-lg border border-border px-2.5 py-1 text-xs font-semibold">Deny</span>
            Your call, every time.
          </p>
        </div>
        <div className="sq-reveal min-w-0">
          <Shot
            name="assistant"
            alt="The AI Assistant panel beside the dashboard with suggestions such as 'Which days next week have nothing scheduled?' and 'Draft three posts to fill the empty days'"
            sizes="(min-width: 64rem) 620px, calc(100vw - 2.5rem)"
          />
        </div>
      </div>
    </section>
  )
}

function Create() {
  return (
    <section className="border-y border-border bg-card/40">
      <div className={`${wrap} grid items-center gap-12 py-20 sm:py-28 lg:grid-cols-[minmax(0,0.8fr)_minmax(0,1.2fr)]`}>
        <div>
          <SectionHead eyebrow="Create" title="Scroll-stopping visuals. No design degree.">
            Templates, your brand kit, AI pictures and a video editor, right next to the post. Make it, drop it in,
            schedule it. No exporting, no extra tab.
          </SectionHead>
          <Bullets
            items={[
              'Templates for quotes, announcements, carousels and thumbnails, in a size for every channel',
              'Your brand kit: colours, fonts and logos for everyone on the team',
              'One-click background removal, plus AI for new pictures, edits and upscaling',
              'Videos from your clips and pictures, with music and automatic captions',
            ]}
          />
          <a href={`${DOCS}/dashboard/design-editor`} className={`mt-7 ${arrowLink} pointer-coarse:mt-4.5`}>
            See the editors <ArrowRight className="size-4" />
          </a>
        </div>
        <div className="sq-reveal min-w-0">
          <Shot
            name="design-editor"
            alt="The design editor with the template list on the left and a 'Big news' announcement on the page"
            sizes="(min-width: 64rem) 660px, calc(100vw - 2.5rem)"
          />
        </div>
      </div>
    </section>
  )
}

function Duo() {
  return (
    <section className={`${wrap} py-20 sm:py-28`}>
      <div className="grid gap-6 lg:grid-cols-2 [&>*]:min-w-0">
        <article className="sq-reveal flex flex-col overflow-hidden rounded-3xl border border-border bg-card">
          <div className="p-7 sm:p-9">
            <Eyebrow>Share a preview</Eyebrow>
            <h3 className="mt-3 text-2xl font-semibold tracking-tight text-balance">Client approval in one link.</h3>
            <p className="mt-3 leading-relaxed text-muted-foreground">
              Send a link that shows the post exactly as each platform will. Clients comment right on the words: no
              account, no email ping-pong, no “final_v3_FINAL.png”.
            </p>
          </div>
          <div className="mt-auto pl-7 sm:pl-9">
            <Shot
              name="preview-link"
              alt="A shared preview: the post as Bluesky, X, LinkedIn and a newsletter will show it, with a client's comment on the words '120 new components'"
              sizes="(min-width: 64rem) 540px, calc(100vw - 4rem)"
              className="max-h-96 rounded-r-none rounded-b-none border-r-0 border-b-0 sm:rounded-r-none sm:rounded-b-none"
            />
          </div>
        </article>
        <article className="sq-reveal flex flex-col overflow-hidden rounded-3xl border border-border bg-card">
          <div className="p-7 sm:p-9">
            <Eyebrow>Analytics</Eyebrow>
            <h3 className="mt-3 text-2xl font-semibold tracking-tight text-balance">
              Know what worked. Do more of it.
            </h3>
            <p className="mt-3 leading-relaxed text-muted-foreground">
              Views and engagement per channel, what went out and what didn’t, and the hours your audience actually
              shows up.
            </p>
          </div>
          <div className="mt-auto pl-7 sm:pl-9">
            <Shot
              name="analytics"
              alt="Analytics for 30 days: 21 posts published, 96.8% success rate, 2 failures, 16 upcoming, a chart of published and failed per day and a table per channel"
              sizes="(min-width: 64rem) 540px, calc(100vw - 4rem)"
              className="max-h-96 rounded-r-none rounded-b-none border-r-0 border-b-0 sm:rounded-r-none sm:rounded-b-none"
            />
          </div>
        </article>
      </div>
    </section>
  )
}

function Channels() {
  return (
    <section id="channels" className="scroll-mt-16">
      <div className={`${wrap} py-20 sm:py-28`}>
        <SectionHead eyebrow="Channels" title="Wherever your audience scrolls, you’re there.">
          Connect each account once. From then on it’s one click on any post, from the big networks to Discord, Telegram
          and your blog.
        </SectionHead>
        {/* Icons only; hovering one grows it into a card with the name, over its neighbours so the row never reflows.
            Touch screens can't hover: there every card shows its name. */}
        <ul className="mt-10 flex flex-wrap gap-3 sm:mt-12">
          {CHANNELS.map(([id, name]) => (
            <li key={id} className="relative size-14 hover:z-10 pointer-coarse:size-auto">
              <div className="group absolute top-0 left-0 flex h-14 items-center rounded-2xl border border-[color-mix(in_oklch,var(--brand)_40%,transparent)] bg-card px-3 font-semibold tracking-tight transition-shadow hover:shadow-lg pointer-coarse:static">
                <ProviderTile id={id} name={name} colorway="dark" className="size-8 shrink-0 rounded-lg" />
                <span
                  aria-hidden
                  className="max-w-0 overflow-hidden whitespace-nowrap opacity-0 transition-all duration-300 ease-out group-hover:ml-3 group-hover:max-w-48 group-hover:opacity-100 motion-reduce:transition-none pointer-coarse:ml-3 pointer-coarse:max-w-48 pointer-coarse:opacity-100"
                >
                  {name}
                </span>
              </div>
            </li>
          ))}
        </ul>
        <a href={`${DOCS}/channels`} className={`mt-6 ${arrowLink} pointer-coarse:mt-3.5`}>
          All channels and what each supports <ArrowRight className="size-4" />
        </a>
      </div>
    </section>
  )
}

const safety: [string, string][] = [
  [
    'Nothing posts behind your back',
    'AI can draft all day. Only you, your schedule, or someone you trust can publish.',
  ],
  [
    'Your logins stay locked',
    'Account connections are encrypted, and nobody, not even an API call, can read them back.',
  ],
  ['Every post on record', 'Who wrote it, when it was scheduled, where it went, and why one didn’t.'],
  ['Leave whenever you like', 'Open source to the last line. Take your data, or run Staqly on your own machine.'],
]

function Trust() {
  return (
    <section className="border-y border-border bg-card/40">
      <div className={`${wrap} py-20 sm:py-28`}>
        <SectionHead eyebrow="Safe by design" title="Your accounts. Your call.">
          Handing your brand to an AI is a big deal. So Staqly is built to make “oops” impossible.
        </SectionHead>
        <dl className="mt-12 grid gap-x-8 gap-y-8 sm:grid-cols-2 lg:grid-cols-4">
          {safety.map(([t, b]) => (
            <div key={t} className="border-l-2 border-brand/60 pl-5">
              <dt className="font-semibold tracking-tight">{t}</dt>
              <dd className="mt-1.5 text-sm leading-relaxed text-muted-foreground">{b}</dd>
            </div>
          ))}
        </dl>
      </div>
    </section>
  )
}

/** The developer pitch, kept off the top of the page: agents over MCP, the API, open source and self-hosting. */
function Builders() {
  return (
    <section id="open-source" className="scroll-mt-16">
      <div className={`${wrap} py-20 sm:py-28`}>
        <SectionHead eyebrow="For builders" title="Bring your own agent. Or your own server.">
          Staqly speaks MCP and REST, so Claude Code, Codex, Cursor or n8n can write into your calendar. And the whole
          thing is open source.
        </SectionHead>
        <div className="mt-12 grid gap-6 lg:grid-cols-2 [&>*]:min-w-0">
          <article className="sq-reveal flex flex-col rounded-3xl border border-border bg-card p-7 sm:p-9">
            <Eyebrow>Your own agent</Eyebrow>
            <h3 className="mt-3 text-2xl font-semibold tracking-tight text-balance">Connected in one line.</h3>
            <p className="mt-3 leading-relaxed text-muted-foreground">
              It writes posts, puts them on the calendar and refills a collection when a schedule runs dry. Let it write
              but not publish, and nothing goes out you didn’t schedule.
            </p>
            <div className="min-w-0 text-left">
              <ToolPreview agents />
            </div>
            <Link href="/agents" className={`mt-6 ${arrowLink} pointer-coarse:mt-3.5`}>
              Connect your agent <ArrowRight className="size-4" />
            </Link>
          </article>
          <article className="sq-reveal flex flex-col rounded-3xl border border-border bg-card p-7 sm:p-9">
            <Eyebrow>Open source</Eyebrow>
            <h3 className="mt-3 text-2xl font-semibold tracking-tight">AGPL-3.0, self-hostable, no lock-in.</h3>
            <p className="mt-3 leading-relaxed text-muted-foreground">
              Prefer your own machine? Run the free Community Edition: one binary or one Docker container, no plan
              limits, your data on your disk.
            </p>
            <div className="mt-6 min-w-0">
              <TerminalCard
                code={`$ ${INSTALL}
$ staqly service install   # runs in the background, starts with your computer`}
              />
            </div>
            <div className="mt-6 flex flex-wrap gap-x-6 gap-y-2">
              <a href={`${DOCS}/quickstart`} className={arrowLink}>
                Community Edition quickstart <ArrowRight className="size-4" />
              </a>
              <a href={GITHUB} className={arrowLink}>
                Source on GitHub <ArrowRight className="size-4" />
              </a>
            </div>
          </article>
        </div>
      </div>
    </section>
  )
}

function Explore() {
  return (
    <section className="border-y border-border bg-card/40">
      <div className={`${wrap} py-20 sm:py-28`}>
        <div className="flex flex-wrap items-end justify-between gap-4">
          <SectionHead eyebrow="Use cases" title="See it applied." />
          <Link href="/use-cases" className={arrowLink}>
            All use cases <ArrowRight className="size-4" />
          </Link>
        </div>
        <div className="mt-10">
          <UseCaseCards items={allCases.slice(0, 3)} />
        </div>

        <div className="mt-24 flex flex-wrap items-end justify-between gap-4">
          <SectionHead eyebrow="Free tools" title="Try a piece of it now, no sign-up." />
          <Link href="/tools" className={arrowLink}>
            All free tools <ArrowRight className="size-4" />
          </Link>
        </div>
        <div className="mt-10">
          {/* Six fill two rows; the rest are a click away. */}
          <ToolCards items={TOOLS.slice(0, 6)} />
        </div>
      </div>
    </section>
  )
}

function Faq() {
  const more: [string, string, string][] = [
    ['Docs', DOCS, 'Setup, every feature, the API and MCP'],
    ['Pricing', '/pricing', 'Plans, the trial and the Community Edition'],
    ['GitHub', GITHUB, 'The source, issues and releases'],
  ]

  return (
    <section id="faq" className="scroll-mt-16 border-t border-border bg-card/40">
      <div className={`${wrap} grid gap-12 py-20 sm:py-28 lg:grid-cols-[minmax(0,0.75fr)_minmax(0,1.25fr)] lg:gap-16`}>
        <div className="lg:sticky lg:top-28 lg:self-start">
          <SectionHead eyebrow="FAQ" title="Skeptical? Good.">
            The questions people ask before they hand their socials to Staqly.
          </SectionHead>
          <ul className="mt-8 grid gap-2">
            {more.map(([label, href, what]) => (
              <li key={label}>
                <a
                  href={href}
                  className="group flex items-center justify-between gap-4 rounded-xl border border-border bg-background/60 px-4 py-3 transition-colors hover:border-[color-mix(in_oklch,var(--brand)_40%,transparent)]"
                >
                  <span>
                    <span className="block text-sm font-semibold">{label}</span>
                    <span className="block text-sm text-muted-foreground">{what}</span>
                  </span>
                  <ArrowRight className="size-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5 group-hover:text-brand" />
                </a>
              </li>
            ))}
          </ul>
        </div>
        <div className="grid gap-3">
          {faqs.map(([q, a], i) => (
            <details
              key={q}
              open={i === 0}
              className="group rounded-2xl border border-border bg-background transition-colors open:border-[color-mix(in_oklch,var(--brand)_35%,transparent)] open:bg-card"
            >
              <summary className="flex min-h-14 cursor-pointer list-none items-center gap-4 px-5 py-4 sm:px-6 [&::-webkit-details-marker]:hidden">
                <span className="font-mono text-xs text-muted-foreground group-open:text-brand">
                  {String(i + 1).padStart(2, '0')}
                </span>
                <h3 className="flex-1 text-[17px] font-medium tracking-tight">{q}</h3>
                <span className="flex size-8 shrink-0 items-center justify-center rounded-full border border-border text-muted-foreground transition group-open:rotate-45 group-open:border-transparent group-open:bg-brand group-open:text-background">
                  <Plus className="size-4" />
                </span>
              </summary>
              <p className="-mt-1 px-5 pb-6 pl-[3.25rem] leading-relaxed text-pretty text-muted-foreground sm:px-6 sm:pl-[3.5rem]">
                {a}
              </p>
            </details>
          ))}
        </div>
      </div>
    </section>
  )
}

// Structured data for search engines: who publishes the site, the product and its plans (per user a month, tax
// included, the same number in CHF, EUR and USD, as on /pricing and in apps/api/internal/app/plans.go). No ratings or reviews: there are none to show.
// One script per entity, each with its own @context and @type: some crawlers read only a top-level @type, not @graph.
const jsonLd = [
  ...SITE_LD,
  {
    '@type': 'SoftwareApplication',
    '@id': `${SITE_URL}/#software`,
    name: 'staqly',
    description: DESCRIPTION,
    url: SITE_URL,
    applicationCategory: 'BusinessApplication',
    applicationSubCategory: 'Social media scheduler',
    operatingSystem: 'Web, macOS, Linux',
    license: 'https://www.gnu.org/licenses/agpl-3.0.html',
    isAccessibleForFree: false,
    publisher: { '@id': `${SITE_URL}/#organization` },
    sameAs: [GITHUB],
    offers: PLANS.flatMap((p) =>
      ['CHF', 'EUR', 'USD'].map((currency) => ({
        '@type': 'Offer',
        name: p.name,
        url: `${SITE_URL}/pricing`,
        price: String(p.month),
        priceCurrency: currency,
        // Google's software rich result rejects a UnitPriceSpecification here: the unit goes in the description.
        priceSpecification: {
          '@type': 'PriceSpecification',
          price: String(p.month),
          priceCurrency: currency,
          valueAddedTaxIncluded: true,
        },
        description: 'Per user per month, tax included',
      })),
    ),
  },
  {
    '@type': 'FAQPage',
    mainEntity: faqs.map(([q, a]) => ({
      '@type': 'Question',
      name: q,
      acceptedAnswer: { '@type': 'Answer', text: a },
    })),
  },
].map((entity) => ({ '@context': 'https://schema.org', ...entity }))

export const metadata: Metadata = {
  ...pageMeta(HOME_TITLE, DESCRIPTION, '/'),
  title: { absolute: HOME_TITLE },
}

export default function HomePage() {
  return (
    <main id="main" className="flex flex-1 flex-col">
      {jsonLd.map((entity) => (
        <script key={entity['@type']} type="application/ld+json" dangerouslySetInnerHTML={{ __html: ldJson(entity) }} />
      ))}
      <Hero />
      <ChannelStrip />
      <Stats />
      <Ai />
      <HowItWorks />
      <Create />
      <Duo />
      <Audiences />
      <Channels />
      <Trust />
      <Builders />
      <Explore />
      <Faq />
    </main>
  )
}
