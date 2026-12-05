#!/usr/bin/env node
// Link check of the static export (out/), shared with the docs (packages/check-links). Runs after `next build`.
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { join } from 'node:path'

import { checkLinks } from '@staqly/check-links'

const root = join(import.meta.dirname, '..', 'out')

await checkLinks({ root })

// The mobile picker starts on the highlighted plan and carries it into signup without choosing a billing period.
const comparison = await readFile(join(root, 'pricing/compare/index.html'), 'utf8')

assert.match(comparison, /href="[^"]*\/signup\?plan=[a-z]+"[^>]*>(?:Get \w+|Start free trial)<\/a>/)
