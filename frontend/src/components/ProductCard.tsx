import { Link } from 'react-router'
import type { ProductSummary } from '../api/types'
import { CoverArt } from './CoverArt'
import { DiscountBadge, Price, Tag } from './Price'

export function ProductCard({ product: p }: { product: ProductSummary }) {
  return (
    <Link
      to={`/product/${p.slug}`}
      className="group card flex flex-col overflow-hidden transition hover:-translate-y-0.5 hover:bg-surface-2 hover:shadow-pop"
    >
      <div className="relative aspect-[3/4] overflow-hidden">
        <CoverArt name={p.name} slug={p.slug} url={p.cover_url} className="transition group-hover:scale-[1.03]" />
        <DiscountBadge percent={p.discount_percent} className="absolute top-2 left-2" />
      </div>
      <div className="flex flex-1 flex-col gap-2 p-3">
        <div className="flex flex-wrap gap-1">
          <Tag>{p.platform.name}</Tag>
          <Tag>{p.region.name}</Tag>
        </div>
        <h3 className="line-clamp-2 text-sm leading-snug font-semibold text-ink">{p.name}</h3>
        <div className="mt-auto">
          <span className="block text-[11px] text-ink-faint">
            {p.offer_count > 1 ? `From · ${p.offer_count} offers` : 'Price'}
          </span>
          <Price cents={p.in_stock ? p.lowest_price_cents : null} originalCents={p.original_price_cents} currency={p.currency} />
        </div>
      </div>
    </Link>
  )
}

export function ProductCardSkeleton() {
  return (
    <div className="card overflow-hidden" aria-hidden>
      <div className="skeleton aspect-[3/4] rounded-none" />
      <div className="space-y-2 p-3">
        <div className="skeleton h-3 w-1/2" />
        <div className="skeleton h-4 w-full" />
        <div className="skeleton h-4 w-3/4" />
        <div className="skeleton mt-3 h-6 w-1/3" />
      </div>
    </div>
  )
}
