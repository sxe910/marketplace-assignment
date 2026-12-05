import type { SortKey } from '../api/types'

/**
 * Store filters live in the URL, so back/forward work and links can be shared.
 * Multi-value facets are comma separated: ?platform=steam,gog
 * Prices are whole currency units (euros), both in the URL and to the API.
 */
export interface StoreFilters {
  q: string
  platform: string[]
  region: string[]
  type: string[]
  genre: string[]
  price_min: number | null
  price_max: number | null
  in_stock: boolean
  sort: SortKey
  page: number
}

export type FacetKey = 'platform' | 'region' | 'type' | 'genre'
export const FACET_KEYS: FacetKey[] = ['platform', 'region', 'type', 'genre']

export const SORT_OPTIONS: { value: SortKey; label: string }[] = [
  { value: 'relevance', label: 'Relevance' },
  { value: 'popular', label: 'Most popular' },
  { value: 'price_asc', label: 'Price: low to high' },
  { value: 'price_desc', label: 'Price: high to low' },
  { value: 'newest', label: 'Newest' },
  { value: 'discount', label: 'Biggest discount' },
]

const SORTS = new Set<string>(SORT_OPTIONS.map((o) => o.value))
export const PER_PAGE = 24

function list(v: string | null): string[] {
  return v ? v.split(',').filter(Boolean) : []
}

function num(v: string | null): number | null {
  if (v === null || v.trim() === '') return null
  const n = Number(v)
  return Number.isFinite(n) && n >= 0 ? n : null
}

/** Relevance only makes sense with a search query. */
export function defaultSort(q: string): SortKey {
  return q ? 'relevance' : 'popular'
}

export function parseFilters(params: URLSearchParams): StoreFilters {
  const q = (params.get('q') ?? '').trim()
  const sortParam = params.get('sort') ?? ''
  const page = Math.floor(Number(params.get('page')))
  return {
    q,
    platform: list(params.get('platform')),
    region: list(params.get('region')),
    type: list(params.get('type')),
    genre: list(params.get('genre')),
    price_min: num(params.get('price_min')),
    price_max: num(params.get('price_max')),
    in_stock: params.get('in_stock') === 'true',
    sort: SORTS.has(sortParam) ? (sortParam as SortKey) : defaultSort(q),
    page: page > 0 ? page : 1,
  }
}

/** Inverse of parseFilters; defaults are left out to keep URLs short. */
export function filtersToParams(f: StoreFilters): URLSearchParams {
  const p = new URLSearchParams()
  if (f.q) p.set('q', f.q)
  for (const k of FACET_KEYS) if (f[k].length) p.set(k, f[k].join(','))
  if (f.price_min !== null) p.set('price_min', String(f.price_min))
  if (f.price_max !== null) p.set('price_max', String(f.price_max))
  if (f.in_stock) p.set('in_stock', 'true')
  if (f.sort !== defaultSort(f.q)) p.set('sort', f.sort)
  if (f.page > 1) p.set('page', String(f.page))
  return p
}

/** Query object for GET /api/products. */
export function filtersToApiQuery(f: StoreFilters) {
  return {
    q: f.q || undefined,
    platform: f.platform.join(',') || undefined,
    region: f.region.join(',') || undefined,
    type: f.type.join(',') || undefined,
    genre: f.genre.join(',') || undefined,
    price_min: f.price_min ?? undefined,
    price_max: f.price_max ?? undefined,
    in_stock: f.in_stock || undefined,
    sort: f.sort,
    page: f.page,
    per_page: PER_PAGE,
  }
}

export function activeFilterCount(f: StoreFilters): number {
  return (
    FACET_KEYS.reduce((n, k) => n + f[k].length, 0) +
    (f.price_min !== null ? 1 : 0) +
    (f.price_max !== null ? 1 : 0) +
    (f.in_stock ? 1 : 0)
  )
}
