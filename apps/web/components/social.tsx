import { ProviderTile } from '@staqly/brand/providers'
import { Bookmark, CalendarCheck, Check, Heart, MessageCircle, Repeat2, Send, Sparkles, ThumbsUp } from 'lucide-react'
import type { CSSProperties, ReactNode } from 'react'

// Illustrations, not screenshots: posts as each platform shows them, drawn in HTML and CSS (no images to load).
// Every name, number and caption here is an example, and the figures that hold them say so to screen readers.

export type SamplePost = {
  platform: 'instagram' | 'tiktok' | 'linkedin'
  author: string
  handle: string
  /** Tailwind classes for the avatar circle. */
  avatar: string
  /** The picture: a pastel gradient with a big line of text on it. */
  art: { bg: string; title: string; emoji: string }
  caption: string
  likes: string
  comments: string
}

export const SAMPLE_POSTS: SamplePost[] = [
  {
    platform: 'instagram',
    author: 'Juniper Studio',
    handle: 'juniper.studio',
    avatar: 'bg-[linear-gradient(135deg,var(--mint),var(--sky))]',
    art: {
      bg: 'bg-[linear-gradient(160deg,var(--peach),var(--rose)_55%,var(--lavender))]',
      title: 'Slow mornings, big ideas',
      emoji: '☕',
    },
    caption: '5 rituals that make our Mondays feel like Fridays. Save it for next week ✨',
    likes: '1,284',
    comments: '86',
  },
  {
    platform: 'tiktok',
    author: 'Juniper Studio',
    handle: '@juniper.studio',
    avatar: 'bg-[linear-gradient(135deg,var(--lavender),var(--rose))]',
    art: {
      bg: 'bg-[linear-gradient(170deg,var(--lavender),var(--sky)_50%,var(--mint))]',
      title: 'POV: your posts went out while you slept',
      emoji: '😴',
    },
    caption: 'We batch a whole week on Sunday. Here’s how 👇 #smallbusiness',
    likes: '24.1K',
    comments: '312',
  },
  {
    platform: 'linkedin',
    author: 'Maya Chen',
    handle: 'Founder at Juniper Studio',
    avatar: 'bg-[linear-gradient(135deg,var(--butter),var(--peach))]',
    art: {
      bg: 'bg-[linear-gradient(120deg,var(--mint),var(--butter))]',
      title: 'We doubled our posting. Same hours.',
      emoji: '📈',
    },
    caption:
      'Three months ago we posted when we remembered. Now a post goes out every weekday at 9:00, and I spend 20 minutes a week on it.',
    likes: '412',
    comments: '57',
  },
  {
    platform: 'instagram',
    author: 'Oak & Ember',
    handle: 'oakandember',
    avatar: 'bg-[linear-gradient(135deg,var(--peach),var(--butter))]',
    art: { bg: 'bg-[linear-gradient(160deg,var(--butter),var(--peach))]', title: 'New menu drops Friday', emoji: '🍂' },
    caption: 'Autumn is here and so is our pumpkin spice everything. Tag who you’re bringing 🧡',
    likes: '936',
    comments: '41',
  },
  {
    platform: 'linkedin',
    author: 'Northwind Agency',
    handle: '4,210 followers',
    avatar: 'bg-[linear-gradient(135deg,var(--sky),var(--lavender))]',
    art: {
      bg: 'bg-[linear-gradient(120deg,var(--sky),var(--lavender))]',
      title: '12 clients. One calendar.',
      emoji: '🗓️',
    },
    caption: 'How we stopped juggling 40 logins and started sending clients one preview link to approve.',
    likes: '288',
    comments: '23',
  },
  {
    platform: 'tiktok',
    author: 'Run Club Berlin',
    handle: '@runclub.berlin',
    avatar: 'bg-[linear-gradient(135deg,var(--mint),var(--butter))]',
    art: {
      bg: 'bg-[linear-gradient(170deg,var(--mint),var(--butter)_60%,var(--peach))]',
      title: '3 things I wish I knew before my first marathon',
      emoji: '🏃',
    },
    caption: 'Save this for race week 🏁 #running #marathontraining',
    likes: '58.7K',
    comments: '1,024',
  },
]

function Avatar({ post, className = 'size-8' }: { post: SamplePost; className?: string }) {
  return (
    <span
      aria-hidden
      className={`flex shrink-0 items-center justify-center rounded-full text-[11px] font-bold text-foreground/70 ${post.avatar} ${className}`}
    >
      {post.author
        .split(' ')
        .map((w) => w[0])
        .join('')
        .slice(0, 2)}
    </span>
  )
}

function Art({ post, className = '', stacked }: { post: SamplePost; className?: string; stacked?: boolean }) {
  return (
    <div className={`relative flex flex-col justify-end overflow-hidden p-4 ${post.art.bg} ${className}`}>
      <span aria-hidden className={stacked ? 'mb-3 text-5xl' : 'absolute top-3 right-4 text-4xl'}>
        {post.art.emoji}
      </span>
      <p className="max-w-[85%] text-xl leading-tight font-semibold tracking-tight text-balance text-foreground">
        {post.art.title}
      </p>
    </div>
  )
}

/** One post the way its platform shows it, sized by its parent. */
export function PostCard({ post, className = '' }: { post: SamplePost; className?: string }) {
  if (post.platform === 'tiktok') {
    return (
      <div className={`relative flex aspect-[9/16] flex-col overflow-hidden rounded-[1.4rem] ${className}`}>
        <div className="absolute inset-0 flex">
          <Art post={post} stacked className="flex-1 items-center justify-center px-6 pb-28 text-center" />
        </div>
        <div className="absolute right-2.5 bottom-24 flex flex-col items-center gap-3 text-[10px] font-semibold text-foreground/80">
          <Avatar post={post} className="size-8 ring-2 ring-card" />
          <span className="flex flex-col items-center">
            <Heart className="size-5 fill-rose-400 text-rose-400" /> {post.likes}
          </span>
          <span className="flex flex-col items-center">
            <MessageCircle className="size-5" /> {post.comments}
          </span>
          <Bookmark className="size-5" />
        </div>
        <div className="relative mt-auto bg-gradient-to-t from-card/90 via-card/60 to-transparent p-3 pt-8">
          <p className="text-xs font-semibold">{post.handle}</p>
          <p className="mt-0.5 line-clamp-2 text-[11px] leading-snug text-foreground/80">{post.caption}</p>
        </div>
      </div>
    )
  }

  if (post.platform === 'linkedin') {
    return (
      <div className={`overflow-hidden rounded-2xl border border-border bg-card ${className}`}>
        <div className="flex items-center gap-2.5 p-3.5">
          <Avatar post={post} className="size-9" />
          <div className="min-w-0 leading-tight">
            <p className="truncate text-sm font-semibold">{post.author}</p>
            <p className="truncate text-[11px] text-muted-foreground">{post.handle} · 1h</p>
          </div>
          <ProviderTile id="linkedin" className="ml-auto size-5" />
        </div>
        <p className="line-clamp-3 px-3.5 pb-3 text-[13px] leading-snug">{post.caption}</p>
        <Art post={post} className="aspect-[16/9]" />
        <div className="flex items-center justify-between px-3.5 py-2.5 text-[11px] text-muted-foreground">
          <span className="inline-flex items-center gap-1">
            <ThumbsUp className="size-3.5 fill-sky-500 text-sky-500" /> {post.likes}
          </span>
          <span>{post.comments} comments</span>
          <span className="inline-flex gap-2.5 text-foreground/60">
            <Repeat2 className="size-4" />
            <Send className="size-4" />
          </span>
        </div>
      </div>
    )
  }

  return (
    <div className={`overflow-hidden rounded-2xl border border-border bg-card ${className}`}>
      <div className="flex items-center gap-2.5 p-3">
        <span className="rounded-full bg-[conic-gradient(from_200deg,#f9ce34,#ee2a7b,#6228d7,#f9ce34)] p-[2px]">
          <Avatar post={post} className="size-7 ring-2 ring-card" />
        </span>
        <p className="truncate text-[13px] font-semibold">{post.handle}</p>
        <ProviderTile id="instagram" className="ml-auto size-5" />
      </div>
      <Art post={post} className="aspect-square" />
      <div className="p-3">
        <div className="flex items-center gap-3 text-foreground/80">
          <Heart className="size-5 fill-rose-400 text-rose-400" />
          <MessageCircle className="size-5" />
          <Send className="size-5" />
          <Bookmark className="ml-auto size-5" />
        </div>
        <p className="mt-2 text-xs font-semibold">{post.likes} likes</p>
        <p className="mt-1 line-clamp-2 text-xs leading-snug">
          <span className="font-semibold">{post.handle}</span> {post.caption}
        </p>
      </div>
    </div>
  )
}

/** A phone around a post. */
export function Phone({
  children,
  className = '',
  style,
}: {
  children: ReactNode
  className?: string
  style?: CSSProperties
}) {
  return (
    <div
      className={`rounded-[2.2rem] border border-border bg-card p-2 shadow-[0_30px_70px_-25px_rgb(60_40_120/0.35)] ${className}`}
      style={style}
    >
      <div className="relative overflow-hidden rounded-[1.7rem] bg-muted">
        <span
          aria-hidden
          className="absolute top-2 left-1/2 z-10 h-4 w-16 -translate-x-1/2 rounded-full bg-foreground/85"
        />
        {children}
      </div>
    </div>
  )
}

/** A floating notification bubble. */
export function Bubble({
  children,
  className = '',
  style,
}: {
  children: ReactNode
  className?: string
  style?: CSSProperties
}) {
  return (
    <div
      className={`sq-bob flex items-center gap-2 rounded-2xl border border-border bg-card/95 px-3.5 py-2.5 text-sm font-medium whitespace-nowrap shadow-[0_16px_40px_-16px_rgb(60_40_120/0.35)] backdrop-blur ${className}`}
      style={style}
    >
      {children}
    </div>
  )
}

/** The hero stage: three phones fanned out, the posts Staqly is about to publish, and what happens around them. */
export function HeroStage() {
  const [ig, tt, li] = SAMPLE_POSTS

  return (
    <figure className="relative mx-auto h-[28rem] w-full max-w-xl sm:h-[36rem]">
      <figcaption className="sr-only">
        An illustration: an Instagram post, a TikTok video and a LinkedIn post, each scheduled by Staqly, with
        notifications around them: three posts drafted by AI, scheduled for Monday at 09:00, published, and new likes.
      </figcaption>
      <div aria-hidden>
        <Phone className="absolute top-16 left-1/2 hidden w-52 -translate-x-[120%] -rotate-[9deg] sm:block">
          <div className="pt-7">
            <PostCard post={ig} className="rounded-none border-0" />
          </div>
        </Phone>
        <Phone className="absolute top-20 left-1/2 hidden w-56 translate-x-[22%] rotate-[9deg] sm:block">
          <div className="pt-7">
            <PostCard post={li} className="rounded-none border-0" />
          </div>
        </Phone>
        <Phone className="absolute top-2 left-1/2 z-10 w-56 -translate-x-1/2 sm:w-60">
          <PostCard post={tt} className="rounded-none" />
        </Phone>

        <Bubble className="absolute top-6 left-0 z-20 bg-lavender/95" style={{ animationDelay: '-1s' }}>
          <Sparkles className="size-4 text-violet-600" /> AI drafted 3 posts
        </Bubble>
        <Bubble className="absolute top-40 right-0 z-20 hidden sm:flex" style={{ animationDelay: '-3s' }}>
          <CalendarCheck className="size-4 text-emerald-600" /> Mon 09:00
          <span className="flex gap-1">
            <ProviderTile id="instagram" className="size-5 rounded-full bg-card ring-2 ring-card" />
            <ProviderTile id="tiktok" className="size-5 rounded-full bg-card ring-2 ring-card" />
            <ProviderTile id="linkedin" className="size-5 rounded-full bg-card ring-2 ring-card" />
          </span>
        </Bubble>
        <Bubble className="absolute bottom-20 left-0 z-20 hidden bg-rose/95 sm:flex" style={{ animationDelay: '-2s' }}>
          <Heart className="size-4 fill-rose-500 text-rose-500" /> +1,284 likes
        </Bubble>
        <Bubble className="absolute right-2 bottom-4 z-20 bg-mint/95" style={{ animationDelay: '-4s' }}>
          <span className="flex size-5 items-center justify-center rounded-full bg-emerald-600 text-white">
            <Check className="size-3.5" />
          </span>
          Published to 3 channels
        </Bubble>
      </div>
    </figure>
  )
}

/** A row of example posts drifting sideways (two copies for a seamless loop). */
export function PostWall() {
  return (
    <figure className="sq-marquee-wrap overflow-hidden py-4">
      <figcaption className="sr-only">Example posts, as Instagram, TikTok and LinkedIn would show them.</figcaption>
      <ul aria-hidden className="sq-marquee flex w-max items-end gap-5 [animation-duration:80s]">
        {[...SAMPLE_POSTS, ...SAMPLE_POSTS].map((p, i) => (
          <li key={i} className={p.platform === 'tiktok' ? 'w-48' : p.platform === 'linkedin' ? 'w-72' : 'w-60'}>
            <PostCard post={p} className={p.platform === 'tiktok' ? 'border border-border' : ''} />
          </li>
        ))}
      </ul>
    </figure>
  )
}
