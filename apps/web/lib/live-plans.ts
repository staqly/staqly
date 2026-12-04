'use client'

import { useEffect, useState } from 'react'

import { env } from './env'
import { COMPARE, DEFAULT_CURRENCY, PLANS, type Cell, type SitePlan } from './plans'

/** A plan as GET /v1/plans answers (the fields the site reads). */
export type ApiPlan = {
  id: string
  price_month: number
  price_year: number
  /** ISO 4217, lower case: the visitor's (chf, eur or usd), picked by the API from the time zone sent. */
  currency: string
  features: string[]
  limits: Record<string, number | boolean>
}

const GB = 1024 ** 3
const MB = 1024 ** 2

/** A limit as the comparison table shows it ("1,500", "10 GB", "Unlimited", a check). */
export function limitCell(key: string, v: number | boolean): Cell {
  if (typeof v === 'boolean') {
    return v
  }

  if (v === -1) {
    return 'Unlimited'
  }

  if (key === 'storage_bytes' || key === 'max_upload_bytes') {
    return v >= GB && v % GB === 0 ? `${v / GB} GB` : `${Math.round(v / MB)} MB`
  }

  return v.toLocaleString('en-US')
}

/** The static plans and comparison with the live prices, features and limits put in (by plan id). */
export function withLive(api: ApiPlan[]) {
  const byID = new Map(api.map((p) => [p.id, p]))
  const plans: SitePlan[] = PLANS.map((p) => {
    const live = byID.get(p.id)

    return live
      ? {
          ...p,
          month: live.price_month,
          year: live.price_year,
          features: live.features.length ? live.features : p.features,
        }
      : p
  })
  const compare = COMPARE.map((section) => ({
    ...section,
    rows: section.rows.map((row) => {
      const key = row.limit

      if (!key) {
        return row
      }

      const values = PLANS.map((p, i) => {
        const v = byID.get(p.id)?.limits[key]

        return v === undefined ? row.values[i]! : limitCell(key, v)
      }) as typeof row.values

      return { ...row, values }
    }),
  }))

  return { plans, compare, currency: api[0]?.currency || DEFAULT_CURRENCY }
}

const STATIC = { plans: PLANS, compare: COMPARE, currency: DEFAULT_CURRENCY }

/**
 * The plans for the pricing page: the static ones at once (in USD), then the live ones from the dashboard's public
 * API once they arrive, in the visitor's currency. The page is a static export on a host without a server of its
 * own, so the API picks the currency from the browser's time zone (CHF for Switzerland and Liechtenstein, EUR for
 * the EU, USD elsewhere): the same rule, and the same answer, as the plan picker in the app. A failed request
 * (offline, the API down) keeps the static ones.
 */
let live: Promise<ApiPlan[]> | undefined

export function useLivePlans() {
  const [data, setData] = useState(STATIC)

  useEffect(() => {
    let on = true

    // One request per page, however many components read the plans; a failure lets the next mount try again.
    live ??= fetch(
      `${env.appUrl}/api/v1/plans?timezone=${encodeURIComponent(Intl.DateTimeFormat().resolvedOptions().timeZone || '')}`,
      { credentials: 'omit' },
    )
      .then((r) => (r.ok ? (r.json() as Promise<{ data: ApiPlan[] }>) : Promise.reject(new Error(String(r.status)))))
      .then((r) => r.data)
      .catch((err: unknown) => {
        live = undefined

        throw err
      })
    live.then((plans) => on && setData(withLive(plans))).catch(() => {})

    return () => {
      on = false
    }
  }, [])

  return data
}
