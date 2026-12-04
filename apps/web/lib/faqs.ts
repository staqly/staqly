import { CURRENCY_NOTE, TRIAL_DAYS } from './plans'

/** The questions on the home page (its FAQ section and FAQPage structured data) and in llms-full.txt. */
export const faqs: [string, string][] = [
  [
    'What is Staqly, in one sentence?',
    'Your AI social media manager: you (or the assistant) write and design a post once, pick the channels and a time or a weekly rhythm, and Staqly publishes it everywhere, retries when a platform hiccups and tells you how it went.',
  ],
  [
    'Which platforms can it publish to?',
    "X, LinkedIn, Instagram, Facebook, Threads, TikTok, YouTube, Pinterest, Bluesky, Mastodon, Telegram, Discord, Slack, Reddit, WordPress, Medium and more, directly. Anything else goes through your own automation: an n8n workflow or a script that publishes the post and sends the link back. The composer knows each platform's limits and settings.",
  ],
  [
    'I don’t want AI writing my posts. Is it still for me?',
    'Absolutely. Write everything yourself: the composer, a drag-and-drop calendar, previews per platform, a media library and design and video editors all work without AI. The assistant is there when you want it.',
  ],
  [
    'Will the AI post something embarrassing behind my back?',
    'No. The built-in assistant shows every change with Allow and Deny before it happens. For your own agents, writing and publishing are separate permissions: a drafting agent fills collections, and only your schedules, you or a key with the publish permission put a post on your channels.',
  ],
  [
    'What if Instagram (or any platform) is down when my post is due?',
    'Staqly retries that channel on its own, the other channels still go out, and you get an alert with the platform’s reason and a Retry button.',
  ],
  [
    'What does it cost?',
    `Plans are per user and start at 15 a month (12 billed yearly), tax included, ${CURRENCY_NOTE}; each plan sets how many channels, new posts a month, AI allowance and storage the workspace shares. Starter has a ${TRIAL_DAYS}-day free trial. The AI assistant, the editors, MCP and the API come with every plan.`,
  ],
  [
    'Why Staqly and not the big names?',
    'The AI assistant, the design and video editors and the API come with every plan, not as add-ons. It works with the AI you already use (Claude Code, Codex, n8n), keeps the posting rhythm and asks your agent for more when the queue runs dry. And it is open source: run it on your own machine if you want.',
  ],
  [
    'Can I host it myself?',
    'Yes. Staqly is AGPL-3.0: one binary or one Docker container, no plan limits, your data on your disk. It runs one workspace and prints an access token at start for your browser and agents; OAuth platforms such as X need your own developer app. The hosted version saves you backups and updates.',
  ],
]
