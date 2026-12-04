import { ProviderTile } from '@staqly/brand/providers'
import { ArrowRight, Check, Plus, Sparkles } from 'lucide-react'
import type { Metadata } from 'next'
import Link from 'next/link'
import type { ReactNode } from 'react'

import { Rotator } from '@/components/rotator'
import { Shot } from '@/components/shot'
import { Eyebrow, SectionHead, TrialNote } from '@/components/site'
import { HeroStage, PostWall } from '@/components/social'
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
      <div aria-hidden className="sq-pastel-bg absolute inset-0 -z-10" />
      <div aria-hidden className="sq-grid-bg absolute inset-0 -z-10" />
      <div
        className={`${wrapWide} grid items-center gap-6 pt-12 pb-8 sm:pt-16 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.05fr)] lg:gap-4 lg:pt-14 lg:pb-12`}
      >
        <div className="flex flex-col items-center text-center lg:items-start lg:text-left">
          <p className="inline-flex max-w-full items-center gap-2 rounded-full border border-border bg-card/80 px-3 py-1.5 text-xs font-medium text-muted-foreground backdrop-blur">
            <Sparkles className="size-3.5 shrink-0 text-violet-600" /> Your AI social media manager
          </p>
          <h1 className="mt-6 max-w-3xl text-[2.6rem] leading-[1.02] font-semibold tracking-[-0.05em] text-balance sm:text-6xl lg:text-[4.1rem]">
            Your social media on autopilot. <span className="sq-gradient-text">You just approve.</span>
          </h1>
          <p className="mt-6 max-w-xl text-lg leading-relaxed text-pretty text-muted-foreground">
            Tell Staqly what’s coming up. It writes the posts, makes the pictures and videos, and publishes them on{' '}
            <Rotator words={ROTATING} /> at the right time. Nothing goes out without your OK.
          </p>
          <div className="mt-8 flex flex-wrap justify-center gap-3 lg:justify-start">
            <a href={SIGNUP} className={`${btnPrimary} h-12 px-6 text-base`}>
              Start free trial <ArrowRight className="size-4" />
            </a>
            <Link href="/#ai" className={`${btnSecondary} h-12 px-6 text-base`}>
              Meet the assistant
            </Link>
          </div>
          <TrialNote className="mt-5" />
        </div>
        <HeroStage />
      </div>
    </section>
  )
}

function ChannelStrip() {
  const tiles = CHANNELS.filter(([id]) => id !== 'custom')

  return (
    <section aria-labelledby="strip" className="border-y border-border bg-card py-8">
      <p id="strip" className="px-5 text-center text-sm text-balance text-muted-foreground">
        One post. Every platform your audience scrolls.
      </p>
      <div className="sq-marquee-wrap mt-6 overflow-hidden">
        <ul className="sq-marquee flex w-max gap-3">
          {[...tiles, ...tiles].map(([id, name], i) => (
            <li
              key={`${id}-${i}`}
              aria-hidden={i >= tiles.length || undefined}
              className="flex h-12 items-center gap-2.5 rounded-full border border-border bg-background px-4 text-sm font-medium whitespace-nowrap"
            >
              <ProviderTile id={id} name={name} className="size-6 shrink-0" />
              {name}
            </li>
          ))}
        </ul>
      </div>
    </section>
  )
}

const stats: { to?: number; text?: string; label: string; tile: string }[] = [
  { to: CHANNELS.length - 1, label: 'platforms from one calendar', tile: 'bg-mint' },
  { to: 1, label: 'post written, every channel covered', tile: 'bg-lavender' },
  { text: 'Allow', label: 'on every change the AI wants to make', tile: 'bg-peach' },
  { text: 'Free', label: 'to run on your own machine: it’s open source', tile: 'bg-sky' },
]

/** Facts, not testimonials: what you get, counted. */
function Stats() {
  return (
    <section aria-label="Staqly in numbers" className={`${wrap} py-14 sm:py-20`}>
      <dl className="grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-4">
        {stats.map((s) => (
          <div key={s.label} className={`sq-reveal rounded-3xl p-5 sm:p-7 ${s.tile}`}>
            <dt className="sr-only">{s.label}</dt>
            <dd className="text-5xl font-semibold tracking-[-0.04em] tabular-nums sm:text-6xl">
              {s.text ?? (
                <>
                  <span className="sr-only">{s.to}</span>
                  <span aria-hidden className="sq-count" style={{ '--to': s.to } as React.CSSProperties} />
                </>
              )}
            </dd>
            <dd aria-hidden className="mt-2 text-sm leading-snug text-pretty text-foreground/70">
              {s.label}
            </dd>
          </div>
        ))}
      </dl>
    </section>
  )
}

const drafts: [string, string[], string][] = [
  ['Mon 09:00', ['instagram', 'tiktok'], 'Sneak peek: something new lands Wednesday 👀'],
  ['Wed 09:00', ['instagram', 'linkedin', 'x'], 'It’s here. Meet the autumn collection 🍂'],
  ['Fri 17:00', ['instagram', 'threads'], 'Last call: launch week ends Sunday ⏳'],
]

/** The assistant answering a request, drawn in HTML: drafts, then the Allow card. */
function ChatMock() {
  return (
    <figure className="min-w-0 rounded-3xl border border-border bg-card p-4 shadow-[0_30px_70px_-30px_rgb(60_40_120/0.3)] sm:p-6">
      <figcaption className="sr-only">
        An example chat: asked for three launch posts, the assistant drafts them for Monday, Wednesday and Friday and
        waits for Allow before scheduling.
      </figcaption>
      <div aria-hidden>
        <div className="flex items-center gap-2 border-b border-border pb-3 text-sm font-semibold">
          <span className="flex size-7 items-center justify-center rounded-full bg-lavender">
            <Sparkles className="size-4 text-violet-600" />
          </span>
          Assistant
        </div>
        <p className="mt-4 ml-auto w-fit max-w-[85%] rounded-2xl rounded-br-md bg-foreground px-4 py-2.5 text-sm text-background">
          Write three posts for next week’s launch and schedule them
        </p>
        <p className="mt-4 max-w-[90%] text-sm text-muted-foreground">Here are three drafts, spread over the week:</p>
        <ul className="mt-3 grid min-w-0 grid-cols-1 gap-2">
          {drafts.map(([when, channels, text]) => (
            <li key={when} className="flex items-center gap-3 rounded-2xl border border-border bg-background p-3">
              <span className="shrink-0 rounded-lg bg-mint px-2 py-1 font-mono text-[11px] font-semibold">{when}</span>
              <span className="min-w-0 flex-1 truncate text-sm">{text}</span>
              <span className="hidden shrink-0 gap-1 sm:flex">
                {channels.map((c) => (
                  <ProviderTile key={c} id={c} className="size-5 rounded-full bg-card ring-2 ring-card" />
                ))}
              </span>
            </li>
          ))}
        </ul>
        <div className="mt-4 flex flex-wrap items-center gap-3 rounded-2xl bg-lavender/60 p-3.5">
          <span className="text-sm font-medium">Schedule 3 posts on 5 channels?</span>
          <span className="ml-auto flex gap-2">
            <span className="rounded-lg border border-border bg-card px-3 py-1.5 text-xs font-semibold">Deny</span>
            <span className="rounded-lg bg-foreground px-3 py-1.5 text-xs font-semibold text-background">Allow</span>
          </span>
        </div>
      </div>
    </figure>
  )
}

const prompts = [
  'Post a tip every weekday at 09:00 on LinkedIn and X',
  'Make a 9:16 video of our new product for TikTok',
  'Which posts failed this week, and why?',
]

function Ai() {
  return (
    <section
      id="ai"
      className="scroll-mt-16 bg-[linear-gradient(180deg,transparent,var(--lavender)_30%,var(--lavender)_70%,transparent)]"
    >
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
          <p className="mt-8 text-sm font-semibold text-muted-foreground">Or try:</p>
          <ul className="mt-3 flex flex-wrap gap-2">
            {prompts.map((p) => (
              <li key={p} className="rounded-full border border-border bg-card px-3.5 py-2 text-sm">
                “{p}”
              </li>
            ))}
          </ul>
        </div>
        <div className="sq-reveal min-w-0">
          <ChatMock />
        </div>
      </div>
    </section>
  )
}

function Tile({
  className = '',
  title,
  body,
  children,
}: {
  className?: string
  title: string
  body: string
  children: ReactNode
}) {
  return (
    <article className={`sq-reveal flex flex-col overflow-hidden rounded-3xl p-6 sm:p-8 ${className}`}>
      <h3 className="text-2xl font-semibold tracking-tight text-balance">{title}</h3>
      <p className="mt-2 max-w-md leading-relaxed text-foreground/70">{body}</p>
      <div aria-hidden className="mt-6 flex flex-1 items-end">
        {children}
      </div>
    </article>
  )
}

function Counter({ id, name, used, max }: { id: string; name: string; used: number; max: number }) {
  const share = Math.min(1, used / max)

  return (
    <li className="flex items-center gap-2.5 text-xs">
      <ProviderTile id={id} name={name} className="size-5" />
      <span className="w-16 font-medium">{name}</span>
      <span className="h-1.5 flex-1 overflow-hidden rounded-full bg-foreground/10">
        <span
          className={`block h-full rounded-full ${share > 0.85 ? 'bg-amber-500' : 'bg-emerald-500'}`}
          style={{ width: `${share * 100}%` }}
        />
      </span>
      <span className="w-16 text-right font-mono text-muted-foreground tabular-nums">
        {used}/{max.toLocaleString('en')}
      </span>
    </li>
  )
}

/** What Staqly does, as pastel tiles with a small drawing each (the "how it works"). */
function Bento() {
  const week = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']

  return (
    <section id="how" className={`${wrap} scroll-mt-16 py-20 sm:py-28`}>
      <SectionHead eyebrow="How it works" title="Everything between “idea” and “posted”." center>
        No pasting the same post into five apps. No alarm for 9 am. No “did that go out?”.
      </SectionHead>
      <div className="mt-14 grid gap-4 lg:grid-cols-3">
        <Tile
          className="bg-mint lg:col-span-2"
          title="Write it once. Fit it everywhere."
          body="One text for every channel, or let the assistant draft it. A check before publishing catches anything a platform would cut off or refuse."
        >
          <div className="w-full rounded-2xl bg-card p-4">
            <p className="text-sm">Our autumn collection is here 🍂 Cosy knits, warm tones and a little surprise…</p>
            <ul className="mt-4 grid gap-2.5">
              <Counter id="x" name="X" used={262} max={280} />
              <Counter id="linkedin" name="LinkedIn" used={262} max={3000} />
              <Counter id="instagram" name="Instagram" used={262} max={2200} />
            </ul>
          </div>
        </Tile>
        <Tile
          className="bg-lavender"
          title="Set the rhythm."
          body="Every weekday at 09:00, every evening at 18:00. Staqly picks the next post each time."
        >
          <div className="grid w-full grid-cols-7 gap-1.5">
            {week.map((d, i) => (
              <div key={d} className="flex flex-col items-center gap-1.5 rounded-xl bg-card py-2.5 text-[11px]">
                <span className="text-muted-foreground">{d}</span>
                <span className={`size-2.5 rounded-full ${i < 5 ? 'bg-violet-500' : 'bg-foreground/10'}`} />
              </div>
            ))}
          </div>
        </Tile>
        <Tile
          className="bg-peach"
          title="Scroll-stopping visuals."
          body="Templates, your brand kit, AI pictures and a video editor, right next to the post."
        >
          <div className="grid w-full grid-cols-3 gap-2">
            {[
              ['bg-[linear-gradient(160deg,var(--rose),var(--lavender))]', 'Big news'],
              ['bg-[linear-gradient(160deg,var(--butter),var(--mint))]', '5 tips'],
              ['bg-[linear-gradient(160deg,var(--sky),var(--lavender))]', 'Quote'],
            ].map(([bg, t]) => (
              <div key={t} className={`flex aspect-[4/5] items-end rounded-xl p-2 text-xs font-semibold ${bg}`}>
                {t}
              </div>
            ))}
          </div>
        </Tile>
        <Tile
          className="bg-sky lg:col-span-2"
          title="Client approval in one link."
          body="Send a link that shows the post exactly as each platform will. Clients comment right on the words: no account, no email ping-pong."
        >
          <div className="flex w-full flex-col gap-3 sm:flex-row sm:items-end">
            <div className="flex-1 rounded-2xl bg-card p-4 text-sm">
              Meet our new <mark className="rounded bg-butter px-0.5">autumn collection</mark>, made to be worn all
              season.
            </div>
            <div className="rounded-2xl rounded-bl-md bg-card p-3 text-xs sm:w-56">
              <p className="font-semibold">Client</p>
              <p className="mt-1 text-muted-foreground">Love it! Can we say “fall” for the US accounts?</p>
              <p className="mt-2 inline-flex items-center gap-1 font-semibold text-emerald-700">
                <Check className="size-3.5" /> Approved
              </p>
            </div>
          </div>
        </Tile>
        <Tile
          className="bg-butter"
          title="Know what worked."
          body="Views and engagement per channel, and the hours your audience shows up."
        >
          <div className="flex h-24 w-full items-end gap-2">
            {[35, 55, 40, 80, 60, 95, 70].map((h, i) => (
              <span key={i} className="flex-1 rounded-t-lg bg-amber-400/80" style={{ height: `${h}%` }} />
            ))}
          </div>
        </Tile>
        <Tile
          className="bg-rose lg:col-span-2"
          title="It goes out. You get on with your day."
          body="Every channel publishes on its own. If a platform hiccups, Staqly retries, tells you why, and the others still go out."
        >
          <div className="grid w-full gap-2 sm:grid-cols-2">
            <div className="flex items-center gap-2.5 rounded-2xl bg-card p-3 text-sm">
              <ProviderTile id="instagram" className="size-6" />
              <span className="flex-1">Instagram was busy. Retried.</span>
              <Check className="size-4 text-emerald-600" />
            </div>
            <div className="flex items-center gap-2.5 rounded-2xl bg-card p-3 text-sm">
              <ProviderTile id="linkedin" className="size-6" />
              <span className="flex-1">Published at 09:00</span>
              <Check className="size-4 text-emerald-600" />
            </div>
          </div>
        </Tile>
      </div>
    </section>
  )
}

/** The real dashboard, so the drawings above are not all there is. */
function RealApp() {
  return (
    <section className="relative isolate overflow-hidden">
      <div aria-hidden className="sq-pastel-bg absolute inset-0 -z-10 opacity-70" />
      <div className={`${wrap} py-20 sm:py-28`}>
        <SectionHead eyebrow="The real thing" title="One calendar for every channel." center>
          Drag posts around, from your desk or your phone. This is the actual app, not a mockup.
        </SectionHead>
        <div className="sq-reveal mt-12">
          <Shot
            name="calendar"
            alt="The staqly calendar, week view: a tip at 09:00 every weekday on Threads, X and LinkedIn, a product launch on Monday at 13:00 and a live Q&A on Wednesday at 17:00"
            sizes="(min-width: 72rem) 1088px, calc(100vw - 2.5rem)"
          />
        </div>
      </div>
    </section>
  )
}

function Posts() {
  return (
    <section className="py-20 sm:py-28">
      <div className={wrap}>
        <SectionHead eyebrow="Made for the feed" title="What will you post this week?" center>
          Reels, carousels, threads and launch posts, each in the shape its platform loves.
        </SectionHead>
      </div>
      <div className="mt-12">
        <PostWall />
      </div>
    </section>
  )
}

const audiences: { who: string; title: string; body: string; emoji: string; tile: string }[] = [
  {
    who: 'Creators',
    emoji: '🎬',
    tile: 'bg-peach',
    title: 'Post every day. Without living in five apps.',
    body: 'Batch the week’s reels and captions on Sunday. Staqly sends one out every evening at 18:00, on Instagram, TikTok and Threads at once.',
  },
  {
    who: 'Agencies and small teams',
    emoji: '🤝',
    tile: 'bg-sky',
    title: 'Every client. Every account. One calendar.',
    body: 'A space per brand, teammates with their own roles, and a preview link clients can comment on, without an account.',
  },
  {
    who: 'Founders',
    emoji: '🚀',
    tile: 'bg-lavender',
    title: 'No social media manager? Now you have one.',
    body: 'Ask the assistant for a week of launch posts. Read them over coffee, tap Allow, and get back to building.',
  },
]

function Audiences() {
  return (
    <section className="border-y border-border bg-card">
      <div className={`${wrap} py-20 sm:py-28`}>
        <SectionHead eyebrow="Who it’s for" title="For people who post more than they have time for." />
        <div className="mt-12 grid gap-4 md:grid-cols-3">
          {audiences.map((a) => (
            <div key={a.who} className={`sq-reveal rounded-3xl p-6 sm:p-8 ${a.tile}`}>
              <span aria-hidden className="flex size-12 items-center justify-center rounded-2xl bg-card text-2xl">
                {a.emoji}
              </span>
              <p className="mt-5 text-sm font-semibold text-foreground/60">{a.who}</p>
              <h3 className="mt-1 text-xl leading-snug font-semibold tracking-tight text-balance">{a.title}</h3>
              <p className="mt-3 leading-relaxed text-foreground/70">{a.body}</p>
            </div>
          ))}
        </div>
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
                <ProviderTile id={id} name={name} className="size-8 shrink-0 rounded-lg" />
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
      <Bento />
      <RealApp />
      <Posts />
      <Audiences />
      <Channels />
      <Trust />
      <Builders />
      <Explore />
      <Faq />
    </main>
  )
}
