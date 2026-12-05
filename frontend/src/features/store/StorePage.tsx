import { useEffect, useState } from 'react'
import { Link } from 'react-router'
import { useLookups, useProducts } from '../../api/queries'
import { CloseIcon, FilterIcon } from '../../components/icons'
import { ProductCard, ProductCardSkeleton } from '../../components/ProductCard'
import { EmptyState, ErrorState } from '../../components/States'
import { activeFilterCount, FACET_KEYS, PER_PAGE, SORT_OPTIONS, type StoreFilters } from '../../lib/filters'
import { cn, PRODUCT_TYPE_LABEL } from '../../lib/format'
import { FilterPanel } from './FilterPanel'
import { Pagination } from './Pagination'
import { useStoreFilters } from './useStoreFilters'

/** Removable chips for the active filters. */
function ActiveChips({ filters, update }: { filters: StoreFilters; update: (p: Partial<StoreFilters>) => void }) {
  const { data: lookups } = useLookups()
  const nameOf = (key: string, slug: string) => {
    if (key === 'type') return PRODUCT_TYPE_LABEL[slug] ?? slug
    const list = key === 'platform' ? lookups?.platforms : key === 'region' ? lookups?.regions : lookups?.genres
    return list?.find((l) => l.slug === slug)?.name ?? slug
  }

  const chips: { label: string; clear: () => void }[] = []
  for (const k of FACET_KEYS) {
    for (const slug of filters[k]) {
      chips.push({ label: nameOf(k, slug), clear: () => update({ [k]: filters[k].filter((s) => s !== slug) }) })
    }
  }
  if (filters.price_min !== null) chips.push({ label: `From €${filters.price_min}`, clear: () => update({ price_min: null }) })
  if (filters.price_max !== null) chips.push({ label: `Up to €${filters.price_max}`, clear: () => update({ price_max: null }) })
  if (filters.in_stock) chips.push({ label: 'In stock', clear: () => update({ in_stock: false }) })
  if (!chips.length) return null

  return (
    <div className="mb-4 flex flex-wrap items-center gap-2">
      {chips.map((c) => (
        <button
          key={c.label}
          type="button"
          onClick={c.clear}
          className="flex items-center gap-1 rounded-full bg-surface-2 py-1 pr-2 pl-3 text-xs font-semibold hover:bg-surface-3"
        >
          {c.label}
          <CloseIcon width={14} height={14} />
        </button>
      ))}
      <button
        type="button"
        onClick={() =>
          update({ platform: [], region: [], type: [], genre: [], price_min: null, price_max: null, in_stock: false })
        }
        className="text-xs font-semibold text-brand-soft hover:underline"
      >
        Clear all
      </button>
    </div>
  )
}

/** Shared by /store and /search: the only difference is whether `q` is set. */
export function StorePage() {
  const [filters, update] = useStoreFilters()
  const { data, isPending, isError, error, refetch, isPlaceholderData } = useProducts(filters)
  const [drawerOpen, setDrawerOpen] = useState(false)
  const activeCount = activeFilterCount(filters)

  useEffect(() => {
    document.title = filters.q ? `“${filters.q}” — Keyforge` : 'Store — Keyforge'
  }, [filters.q])

  useEffect(() => {
    window.scrollTo({ top: 0 })
  }, [filters.page])

  const heading = filters.q ? (
    <>
      Results for <span className="text-cta">“{filters.q}”</span>
    </>
  ) : (
    'Store'
  )

  return (
    <div>
      <div className="mb-4 flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-extrabold md:text-3xl">{heading}</h1>
          {data && <p className="mt-1 text-sm text-ink-muted">{data.meta.total.toLocaleString()} results</p>}
        </div>
        <div className="flex items-center gap-2">
          <button type="button" className="btn-ghost lg:hidden" onClick={() => setDrawerOpen(true)}>
            <FilterIcon /> Filters{activeCount > 0 && ` (${activeCount})`}
          </button>
          <label className="flex items-center gap-2 text-sm">
            <span className="hidden text-ink-muted sm:inline">Sort by</span>
            <select
              value={filters.sort}
              onChange={(e) => update({ sort: e.target.value as StoreFilters['sort'] })}
              className="input w-auto py-2"
            >
              {SORT_OPTIONS.filter((o) => o.value !== 'relevance' || filters.q).map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </select>
          </label>
        </div>
      </div>

      <div className="flex gap-6">
        {/* Desktop sidebar */}
        <aside className="hidden w-64 shrink-0 lg:block">
          <FilterPanel filters={filters} facets={data?.facets} update={update} />
        </aside>

        {/* Mobile drawer */}
        {drawerOpen && (
          <div className="fixed inset-0 z-50 lg:hidden" role="dialog" aria-modal="true" aria-label="Filters">
            <div className="absolute inset-0 bg-black/60" onClick={() => setDrawerOpen(false)} />
            <div className="absolute inset-y-0 left-0 flex w-80 max-w-[85vw] flex-col bg-bg shadow-pop">
              <div className="flex items-center justify-between border-b border-line px-4 py-3">
                <p className="font-bold">Filters</p>
                <button type="button" onClick={() => setDrawerOpen(false)} aria-label="Close filters">
                  <CloseIcon />
                </button>
              </div>
              <div className="flex-1 overflow-y-auto px-4">
                <FilterPanel filters={filters} facets={data?.facets} update={update} />
              </div>
              <div className="border-t border-line p-4">
                <button type="button" className="btn-cta w-full" onClick={() => setDrawerOpen(false)}>
                  Show {data?.meta.total.toLocaleString() ?? ''} results
                </button>
              </div>
            </div>
          </div>
        )}

        <section className="min-w-0 flex-1">
          <ActiveChips filters={filters} update={update} />

          {isError && !data ? (
            <ErrorState error={error} onRetry={() => refetch()} />
          ) : isPending ? (
            <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 md:gap-4 lg:grid-cols-4 xl:grid-cols-5">
              {Array.from({ length: 12 }, (_, i) => (
                <ProductCardSkeleton key={i} />
              ))}
            </div>
          ) : data.items.length === 0 ? (
            <EmptyState title={filters.q ? `Nothing found for “${filters.q}”` : 'No products match these filters'}>
              {data.did_you_mean ? (
                <p>
                  Did you mean{' '}
                  <Link
                    to={`/search?q=${encodeURIComponent(data.did_you_mean)}`}
                    className="font-semibold text-cta hover:underline"
                  >
                    {data.did_you_mean}
                  </Link>
                  ?
                </p>
              ) : (
                <p>Try fewer filters or a different search.</p>
              )}
            </EmptyState>
          ) : (
            <>
              <div
                className={cn(
                  'grid grid-cols-2 gap-3 transition-opacity sm:grid-cols-3 md:gap-4 lg:grid-cols-4 xl:grid-cols-5',
                  isPlaceholderData && 'opacity-60',
                )}
                aria-busy={isPlaceholderData}
              >
                {data.items.map((p) => (
                  <ProductCard key={p.id} product={p} />
                ))}
              </div>
              <Pagination
                page={data.meta.page}
                totalPages={data.meta.total_pages || Math.ceil(data.meta.total / PER_PAGE)}
                onPage={(page) => update({ page })}
              />
            </>
          )}
        </section>
      </div>
    </div>
  )
}
