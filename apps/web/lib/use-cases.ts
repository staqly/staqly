// Each use case mirrors a recipe in the docs cookbook (staqly/apps/docs/content/docs/cookbook).
export type UseCase = {
  slug: string
  title: string
  summary: string
  intro: string
  problem: string
  steps: string[]
  code: { title: string; body: string }
  result: string
  docs: [string, string][]
}

export const allCases: UseCase[] = [
  {
    slug: 'one-post-every-channel',
    title: 'Write it once. Look good everywhere.',
    summary:
      'One post, every channel, each at its own length. Staqly warns you about what a platform will reject before anything goes out, so no more four tabs and four typos.',
    intro:
      'Every platform wants the same news in a different shape. Write once, tweak the short version for X, keep the long one for your newsletter, and see what each channel thinks before you hit publish.',
    problem:
      'Posting one announcement to four platforms means four tabs, four character limits and four chances for a typo to slip in after the first one went out.',
    steps: [
      'Connect the channels once: sign in to X or LinkedIn, paste a bot token for Telegram, and add anything else as your own automation (an n8n workflow or a script).',
      'Write the post, click the channel avatars, and open a channel’s tab to shorten or retitle it.',
      'The preview lists what a platform objects to: too long, media missing, a title required.',
      'Schedule it or publish now. Each channel publishes on its own; one failure does not stop the others.',
      'A failed channel shows the platform’s error and a Retry for that channel alone.',
    ],
    code: {
      title: 'REST',
      body: `$ curl -X POST $API/v1/posts -H 'Content-Type: application/json' -d '{
    "collection":"Product updates",
    "content":"v1.4 is out: schedules, channels and a calendar. Full notes on the blog.",
    "media":["med_t4w6..."],
    "targets":[
      {"channel_id":"ch_newsletter..."},
      {"channel_id":"ch_x...","content":"v1.4: schedules, channels, a calendar."}
    ],
    "publish_at":"2026-10-21T09:00:00Z","status":"scheduled"}'
→ 201 {"id":"post_oali...","status":"scheduled"}

$ curl $API/v1/posts/post_oali.../preview
→ {"targets":[{"channel_id":"ch_x...","ok":true}, ...]}`,
    },
    result: 'One place to write, one calendar to watch, and a link per platform when it is done.',
    docs: [
      ['Posts in the dashboard', '/dashboard/posts'],
      ['Channels', '/channels'],
      ['API overview', '/api'],
    ],
  },
  {
    slug: 'manage-from-your-phone',
    title: 'Run your content from the couch',
    summary:
      'Scan a QR code once and your calendar opens on your phone, signed in. Move a post, publish one now or fix a channel without opening the laptop.',
    intro:
      'The drafts are ready when you wake up. Decide what goes out today over breakfast, from your phone, instead of at the desk.',
    problem: 'A calendar that lives on one computer is a calendar you check too late.',
    steps: [
      'In the dashboard, open "Connect a device" and scan the QR code with your phone.',
      'The phone opens staqly already signed in: no key to type. The link works once and expires after five minutes.',
      'The Schedule tab shows the day as a list; tap a post to publish it now, reschedule or edit.',
      'Channels says when an account needs reconnecting; Alerts reach the same phone.',
      'Revoke the phone any time in Settings, under Devices.',
    ],
    code: {
      title: 'Terminal',
      body: `# open the dashboard to your Wi-Fi
$ PUBLIC_DASHBOARD_URL=http://192.168.1.23:8080 staqly serve --expose

# sign this computer in, then Settings → Connect a device
$ staqly serve connect-link`,
    },
    result: 'Your drafts get written overnight; you shape the calendar over breakfast.',
    docs: [
      ['Manage from your phone', '/cookbook/manage-from-your-phone'],
      ['Phones and tablets', '/dashboard/phones-and-tablets'],
    ],
  },
  {
    slug: 'know-when-it-went-out',
    title: 'Know it went out. Or that it did not.',
    summary:
      'A ping on Telegram, Slack, Discord or email when a post is live, when a channel needs reconnecting and when you are out of drafts. You hear it from us, not from a reader.',
    intro:
      'A scheduler you have to babysit is just another chore. Staqly tells you the three things that matter: it published, it failed, or a channel needs you.',
    problem: 'A login quietly expires, a platform refuses your 9:00 post, and you find out from a reader at noon.',
    steps: [
      'Create an alert: a Telegram, Slack or Discord bot, an ntfy topic or an SMTP account.',
      'By default it tells about post.published, post.failed and channel.needs_reconnect.',
      'Add schedule.posts_requested to hear when a collection runs dry, or post.scheduled for every new entry on the calendar.',
      'Each message links to the post in the dashboard; batch them with a digest window when a schedule publishes a lot.',
    ],
    code: {
      title: 'Terminal',
      body: `$ curl -X POST $API/v1/alerts -H 'Content-Type: application/json' -d '{
    "name":"My phone","type":"ntfy",
    "config":{"topic":"staqly-7f3k9q2","server_url":"https://ntfy.sh"},
    "events":["post.published","post.failed","channel.needs_reconnect","schedule.posts_requested"]}'

$ curl -X POST $API/v1/alerts/$ALERT_ID/test
→ {"ok":true}`,
    },
    result: 'You find out before your readers do, and fix it from your phone.',
    docs: [
      ['Alerts', '/automation/alerts'],
      ['Event types', '/api/events'],
    ],
  },
  {
    slug: 'agent-fills-a-collection',
    title: 'Ask your AI for a week of posts. Get one a day.',
    summary:
      'Your AI assistant drafts the posts, Staqly publishes one every weekday morning and asks for more when the pile runs low. You keep the final say.',
    intro:
      'Writing is the easy part when an AI helps; showing up every day is the hard part. Staqly keeps the drafts, publishes one each morning and tells your assistant when it is time for more.',
    problem:
      'An AI can write ten posts in a minute, but someone still has to paste each one into a platform at the right time. Setting a time on every post by hand is the same chore, in a calendar.',
    steps: [
      'You create a collection and a schedule: weekdays at 09:00, your X channel and your n8n workflow, "the next waiting post".',
      'Your agent calls create_post five times; the drafts wait in the collection.',
      'Every morning the schedule publishes the oldest draft to both channels and records the links.',
      'When nothing waits, the schedule records a request. The agent sees it in list_requested_work and writes the next batch.',
      'You glance at the calendar on your phone and drag a post to another day when the news changes.',
    ],
    code: {
      title: 'MCP tool calls',
      body: `# the agent, once
create_schedule {"collection":"Daily tips","name":"Weekday mornings",
  "kind":"recurring","rule":{"times":["09:00"],"weekdays":[1,2,3,4,5],"tz":"Europe/Warsaw"},
  "channels":["ch_x...","ch_n8n..."],"pick":"next","source":"agent"}

# every night
create_post {"collection":"Daily tips","title":"Drag to move","content":"Tip: drag a post on the calendar to move it.",
  "targets":[{"channel_id":"ch_n8n..."},{"channel_id":"ch_x...","content":"Drag a post to move it."}]}

# when the collection runs dry
list_requested_work → {"kind":"posts","schedule":{"name":"Weekday mornings"}, ...}`,
    },
    result:
      'Your AI writes, Staqly keeps the rhythm, and you keep the final say on the calendar. Nothing is copied by hand.',
    docs: [
      ['Let an agent fill a collection', '/cookbook/agent-fills-a-collection'],
      ['Schedules', '/automation/schedules'],
      ['MCP tools reference', '/mcp/tools'],
    ],
  },
  {
    slug: 'publish-through-your-own-automation',
    title: 'Even the channels nobody supports',
    summary:
      'Newsletter tool, internal app, a platform with no official integration: hand the post to your own n8n flow or script and keep it on the same calendar.',
    intro:
      'Staqly cannot reach every platform, and some publishing steps are yours alone. Add a channel that hands the post to your own automation; its status and history look like any other.',
    problem:
      'A newsletter service, an internal tool or a platform without an official API falls outside every scheduler. You end up with a second calendar and a cron job nobody remembers.',
    steps: [
      'Add a channel: Your own automation. Subscribe a webhook to post.publish_requested.',
      'At the post’s time staqly records the request with the text, the media and how long it will wait.',
      'Your receiver (n8n, a script) publishes wherever it should and reports the URL back.',
      'The target shows Published with your link, or Failed with your error and a Retry.',
      'Nothing reported within the collection’s limit fails the target, so nothing hangs forever.',
    ],
    code: {
      title: 'Your receiver',
      body: `# staqly → you (signed webhook)
POST /hooks/staqly   X-Staqly-Event: post.publish_requested
{"data":{"post":{"id":"post_oali...","content":"..."},
         "channel":{"id":"ch_mine..."},"target":{"content":"..."},"timeout_seconds":3600}}

# you → staqly
$ curl -X POST $API/v1/posts/post_oali.../targets/ch_mine.../result \\
    -H 'Content-Type: application/json' \\
    -d '{"status":"published","url":"https://example.com/p/1790"}'`,
    },
    result: 'Every channel on one calendar, including the ones only your code can reach.',
    docs: [
      ['Your own automation', '/channels/your-own-automation'],
      ['Publish through n8n', '/cookbook/publish-through-n8n'],
      ['Webhooks', '/automation/webhooks'],
    ],
  },
  {
    slug: 'posts-from-your-endpoint',
    title: 'A tip of the day that writes itself',
    summary:
      'Daily tips, weekly stats, quotes from your changelog: let a tiny service of yours supply the posts, and Staqly schedules and publishes them.',
    intro:
      'Not every stream needs an AI. When your drafts run out, a schedule can ask a small service of yours for the next post and publish whatever it returns, in that same slot.',
    problem:
      'A daily tip, a weekly stat, a quote from your changelog: content a function can produce, but that still needs a calendar, channels and a record of what went out.',
    steps: [
      'Create a schedule with "Call an endpoint that returns posts" and a secret.',
      'Your endpoint verifies the signature and answers {"posts":[...]}.',
      'The run creates the posts in the collection and publishes them to the schedule’s channels.',
      'Drafts written by hand or by an agent are always picked first; the endpoint only fills the gaps.',
    ],
    code: {
      title: 'Your endpoint',
      body: `# staqly → you, signed like a webhook
POST /tips   X-Staqly-Signature: sha256=...
{"schedule":{"name":"Tip of the day"},"channels":["ch_x..."],"slot":"2026-10-21T07:00:00Z"}

# you → staqly
200 {"posts":[{"content":"Tip of the day: retry one channel, not the whole post.","tags":["tips"]}]}`,
    },
    result: 'A stream that never runs dry, with every post on the calendar and in the history.',
    docs: [
      ['Posts from your endpoint', '/cookbook/posts-from-your-endpoint'],
      ['Schedules', '/automation/schedules'],
    ],
  },
]
