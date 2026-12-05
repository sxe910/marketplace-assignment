import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router'
import { ApiError } from '../../api/client'
import { useProduct } from '../../api/queries'
import type { Offer, ProductDetail } from '../../api/types'
import { MAX_QTY_PER_ITEM, useCart } from '../../cart/cartStore'
import { CoverArt } from '../../components/CoverArt'
import { BoltIcon, CheckIcon, ShieldIcon, StarIcon } from '../../components/icons'
import { DiscountBadge, Price, Tag } from '../../components/Price'
import { EmptyState, ErrorState } from '../../components/States'
import { cn, formatDate, PRODUCT_TYPE_LABEL } from '../../lib/format'

function OfferRow({ product, offer, best }: { product: ProductDetail; offer: Offer; best: boolean }) {
  const add = useCart((s) => s.add)
  const inCart = useCart((s) => s.items.find((i) => i.offerId === offer.id)?.quantity ?? 0)
  const [justAdded, setJustAdded] = useState(false)
  const soldOut = offer.stock <= 0
  const atLimit = inCart >= Math.min(offer.stock, MAX_QTY_PER_ITEM)

  useEffect(() => {
    if (!justAdded) return
    const t = setTimeout(() => setJustAdded(false), 1500)
    return () => clearTimeout(t)
  }, [justAdded])

  const onAdd = () => {
    add({
      offerId: offer.id,
      productSlug: product.slug,
      productName: product.name,
      coverUrl: product.cover_url,
      platform: product.platform.name,
      region: product.region.name,
      sellerName: offer.seller.name,
      unitPriceCents: offer.price_cents,
      currency: offer.currency,
    })
    setJustAdded(true)
  }

  return (
    <li
      className={cn(
        'flex flex-wrap items-center gap-x-4 gap-y-3 rounded-card border p-4',
        best ? 'border-cta/60 bg-surface-2' : 'border-line bg-surface',
        soldOut && 'opacity-60',
      )}
    >
      <div className="min-w-40 flex-1">
        <div className="flex items-center gap-2">
          <p className="font-semibold">{offer.seller.name}</p>
          {best && <span className="rounded bg-cta px-1.5 py-0.5 text-[11px] font-bold text-cta-ink uppercase">Best price</span>}
        </div>
        <p className="mt-0.5 flex items-center gap-1 text-xs text-ink-muted">
          <StarIcon width={14} height={14} className="text-cta" />
          {offer.seller.rating.toFixed(2)} · {offer.seller.sales_count.toLocaleString()} sales
        </p>
      </div>
      <div className="text-xs">
        {soldOut ? (
          <span className="font-semibold text-danger">Sold out</span>
        ) : offer.stock <= 3 ? (
          <span className="font-semibold text-warning">Only {offer.stock} left</span>
        ) : (
          <span className="text-ink-muted">In stock</span>
        )}
      </div>
      <div className="flex items-center gap-2">
        <DiscountBadge percent={offer.discount_percent} />
        <Price cents={offer.price_cents} originalCents={offer.original_price_cents} currency={offer.currency} size="sm" />
      </div>
      <button
        type="button"
        onClick={onAdd}
        disabled={soldOut || atLimit}
        className={cn(best ? 'btn-cta' : 'btn-brand', 'w-full sm:w-36')}
      >
        {justAdded ? (
          <>
            <CheckIcon width={16} height={16} /> Added
          </>
        ) : soldOut ? (
          'Sold out'
        ) : atLimit ? (
          'Max in cart'
        ) : (
          'Add to cart'
        )}
      </button>
    </li>
  )
}

function ProductSkeleton() {
  return (
    <div className="grid gap-8 md:grid-cols-[280px_1fr]" aria-hidden>
      <div className="skeleton aspect-[3/4] w-full" />
      <div className="space-y-4">
        <div className="skeleton h-8 w-3/4" />
        <div className="skeleton h-4 w-1/3" />
        <div className="skeleton h-24 w-full" />
        <div className="skeleton h-20 w-full" />
        <div className="skeleton h-20 w-full" />
      </div>
    </div>
  )
}

export function ProductPage() {
  const { slug = '' } = useParams()
  const { data: p, isPending, isError, error, refetch } = useProduct(slug)

  useEffect(() => {
    if (p) document.title = `${p.name} — Keyforge`
  }, [p])

  if (isPending) return <ProductSkeleton />
  if (isError) {
    if (error instanceof ApiError && error.status === 404) {
      return (
        <EmptyState title="Product not found">
          <Link to="/store" className="text-brand-soft hover:underline">
            Back to the store
          </Link>
        </EmptyState>
      )
    }
    return <ErrorState error={error} onRetry={() => refetch()} />
  }

  const bestId = p.offers.find((o) => o.is_best_price)?.id

  return (
    <div>
      <nav className="mb-4 text-xs text-ink-faint" aria-label="Breadcrumb">
        <Link to="/store" className="hover:text-ink">
          Store
        </Link>{' '}
        /{' '}
        <Link to={`/store?type=${p.type}`} className="hover:text-ink">
          {PRODUCT_TYPE_LABEL[p.type] ?? p.type}
        </Link>{' '}
        / <span className="text-ink-muted">{p.name}</span>
      </nav>

      <div className="grid gap-8 md:grid-cols-[280px_1fr]">
        <div className="mx-auto w-56 overflow-hidden rounded-card shadow-pop md:w-full">
          <div className="aspect-[3/4]">
            <CoverArt name={p.name} slug={p.slug} url={p.cover_url} />
          </div>
        </div>

        <div className="min-w-0">
          <h1 className="text-2xl leading-tight font-extrabold md:text-3xl">{p.name}</h1>
          <div className="mt-3 flex flex-wrap gap-1.5">
            <Tag>{p.platform.name}</Tag>
            <Tag>{p.region.name}</Tag>
            <Tag>{PRODUCT_TYPE_LABEL[p.type] ?? p.type}</Tag>
            {p.genres.map((g) => (
              <Link key={g.slug} to={`/store?genre=${g.slug}`}>
                <Tag className="hover:text-ink">{g.name}</Tag>
              </Link>
            ))}
          </div>

          <div className="mt-5 flex flex-wrap gap-4 text-sm text-ink-muted">
            <span className="flex items-center gap-1.5">
              <BoltIcon width={16} height={16} className="text-cta" /> Instant digital delivery
            </span>
            <span className="flex items-center gap-1.5">
              <ShieldIcon width={16} height={16} className="text-deal" /> Can be activated in: {p.region.name}
            </span>
            {p.release_date && <span>Released {formatDate(p.release_date)}</span>}
          </div>

          <section className="mt-8">
            <div className="mb-3 flex items-baseline justify-between">
              <h2 className="text-lg font-bold">
                {p.offers.length} offer{p.offers.length === 1 ? '' : 's'} from sellers
              </h2>
            </div>
            {p.offers.length === 0 ? (
              <EmptyState title="No offers right now">Check back later.</EmptyState>
            ) : (
              <ul className="space-y-2">
                {p.offers.map((o) => (
                  <OfferRow key={o.id} product={p} offer={o} best={o.id === bestId} />
                ))}
              </ul>
            )}
          </section>

          {p.description && (
            <section className="mt-8">
              <h2 className="mb-2 text-lg font-bold">About</h2>
              <p className="leading-relaxed whitespace-pre-line text-ink-muted">{p.description}</p>
            </section>
          )}
        </div>
      </div>
    </div>
  )
}
