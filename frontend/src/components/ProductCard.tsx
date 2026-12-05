import { Link } from 'react-router'
import type { ProductSummary } from '../api/types'
import { CoverArt } from './CoverArt'
import { Price } from './Price'

/**
 * Store card: square, thin teal border, cover on top with the platform strip,
 * then title, region in teal, and the price. Hover darkens the whole card:
 * the cover through a brightness filter and the body's background, so the
 * text stays crisp white (no drop shadow).
 */
export function ProductCard({ product: p }: { product: ProductSummary }) {
  return (
    <Link
      to={`/product/${p.slug}`}
      className="group flex h-full flex-col border border-brand-soft bg-surface-2"
    >
      <div className="relative aspect-[3/4] overflow-hidden transition-[filter] duration-150 group-hover:brightness-75 group-focus-visible:brightness-75">
        <CoverArt name={p.name} slug={p.slug} url={p.cover_url} className="pb-9" />
        <span className="absolute inset-x-0 bottom-0 bg-footer/75 py-1 text-center text-[11px] font-semibold">
          {p.platform.name}
        </span>
      </div>
      <div className="flex flex-1 flex-col gap-1.5 p-3 transition-colors duration-150 group-hover:bg-black/25 group-focus-visible:bg-black/25">
        <h3 className="line-clamp-2 text-sm leading-snug font-bold">{p.name}</h3>
        <p className="text-xs font-bold tracking-wide text-brand-soft uppercase">{p.region.name}</p>
        <Price
          className="mt-auto pt-2"
          label={p.offer_count > 1 ? 'From' : undefined}
          cents={p.in_stock ? p.lowest_price_cents : null}
          originalCents={p.original_price_cents}
          discountPercent={p.discount_percent}
          currency={p.currency}
        />
      </div>
    </Link>
  )
}

export function ProductCardSkeleton() {
  return (
    <div className="border border-white/10 bg-surface-2" aria-hidden>
      <div className="skeleton aspect-[3/4]" />
      <div className="space-y-2 p-3">
        <div className="skeleton h-4 w-full" />
        <div className="skeleton h-4 w-3/4" />
        <div className="skeleton h-3 w-1/3" />
        <div className="skeleton mt-3 h-6 w-1/2" />
      </div>
    </div>
  )
}
