import { afterAll, beforeAll, beforeEach, describe, expect, it } from 'vitest'

import { api, type Channel, fixture, unique } from '../lib/clients.js'
import { waitForPost } from '../lib/flow.js'
import { http } from '../lib/http.js'
import { compose } from '../lib/stack.js'

const agent = api()
const picture = fixture('avatar1.png')
const site = 'http://wordpress'

describe('publishing to a self-hosted WordPress site', () => {
  let origin: string
  let author: { user: number; password: string; uuid: string; category: number }
  let authHeaders: { Authorization: string }
  let collection: string
  let channel: Channel

  beforeAll(async () => {
    await compose(['up', '-d', '--wait', 'wordpress'])
    origin = `http://${(await compose(['port', 'wordpress', '80'])).trim()}`
    collection = (await agent.collection({ name: unique('WordPress') })).id
  })

  beforeEach(async () => {
    author = JSON.parse(await compose(['exec', '-T', 'wordpress', 'php', '/fixture/install.php']))
    authHeaders = { Authorization: `Basic ${Buffer.from('author:' + author.password).toString('base64')}` }
    channel = await agent.post<Channel>('/v1/channels', {
      provider: 'wordpress',
      name: unique('WordPress'),
      fields: { site_url: site, username: 'author', app_password: author.password },
    })
  })

  afterAll(async () => {
    await compose(['--profile', 'wordpress', 'rm', '--stop', '--force', '--volumes', 'wordpress', 'wordpress-db'])
  })

  it('publishes HTML, the featured image, a category and a new tag to the anonymous permalink', async () => {
    const media = await agent.upload(picture, 'featured.png')
    const title = unique('WordPress story')
    const post = await agent.createPost(collection, {
      title,
      content: 'A **real** WordPress post.',
      media: [media.id],
      targets: [{ channel_id: channel.id, settings: { categories: 'News', tags: 'Release' } }],
      publish_now: true,
    })
    const publishedPost = await waitForPost(agent, post.id, 'published')
    const target = publishedPost.targets[0]!
    const response = await http(`${origin}/?rest_route=/wp/v2/posts/${target.external_id}`)

    expect(response.status).toBe(200)
    const published = response.json<{
      id: number
      link: string
      featured_media: number
      tags: number[]
    }>()

    expect(published).toMatchObject({
      id: Number(target.external_id),
      link: target.external_url,
      status: 'publish',
      title: { rendered: title },
      categories: [author.category],
    })
    const permalink = new URL(published.link)

    expect(permalink.origin).toBe(site)
    const page = await http(origin + permalink.pathname + permalink.search, { headers: { Host: permalink.host } })

    expect(page.status).toBe(200)
    expect(page.text()).toContain(title)
    expect(page.text()).toContain('A <strong>real</strong> WordPress post.')
    expect(published.tags).toHaveLength(1)
    expect((await http(`${origin}/?rest_route=/wp/v2/tags/${published.tags[0]}`)).json()).toMatchObject({
      name: 'Release',
    })

    const attachment = (await http(`${origin}/?rest_route=/wp/v2/media/${published.featured_media}`)).json<{
      source_url: string
    }>()
    const downloaded = await http(origin + new URL(attachment.source_url).pathname)

    expect(downloaded.status).toBe(200)
    expect(downloaded.body.equals(picture)).toBe(true)
  })

  it.each(['draft', 'pending'])('preserves WordPress status %s and keeps the post private', async (status) => {
    const title = unique('Unpublished WordPress story')
    const post = await agent.createPost(collection, {
      title,
      content: title,
      targets: [{ channel_id: channel.id, settings: { status } }],
      publish_now: true,
    })
    const delivered = await waitForPost(agent, post.id, 'published')
    const url = `${origin}/?rest_route=/wp/v2/posts/${delivered.targets[0]!.external_id}`
    const edited = await http(url + '&context=edit', { headers: authHeaders })

    expect(edited.status).toBe(200)
    expect(edited.json()).toMatchObject({ status, title: { raw: title } })
    expect((await http(url)).status).toBe(401)
  })

  it('requires reconnection after WordPress revokes the application password', async () => {
    const revoked = await http(
      `${origin}/?rest_route=/wp/v2/users/${author.user}/application-passwords/${author.uuid}`,
      {
        method: 'DELETE',
        headers: authHeaders,
      },
    )

    expect(revoked.status).toBe(200)
    expect(revoked.json()).toMatchObject({ deleted: true })

    const title = unique('Revoked WordPress post')
    const post = await agent.createPost(collection, {
      title,
      content: title,
      targets: [{ channel_id: channel.id }],
      publish_now: true,
    })
    const failed = await waitForPost(agent, post.id, 'failed')

    expect(failed.targets).toMatchObject([{ channel_id: channel.id, status: 'failed' }])
    expect(await agent.get<Channel>(`/v1/channels/${channel.id}`)).toMatchObject({ status: 'needs_reconnect' })
    const search = await http(`${origin}/?rest_route=/wp/v2/posts&search=${encodeURIComponent(title)}`)

    expect(search.status).toBe(200)
    expect(search.json()).toEqual([])
  })
})
