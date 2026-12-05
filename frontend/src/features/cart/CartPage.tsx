import { useEffect, type ReactNode } from 'react'
import { Link } from 'react-router'
import { MAX_QTY_PER_ITEM, useCart, type CartItem } from '../../cart/cartStore'
import { LineNotice, useCartQuote } from '../../cart/useCartQuote'
import { CoverArt } from '../../components/CoverArt'
import { CloseIcon } from '../../components/icons'
import { Alert, EmptyState, errorMessage } from '../../components/States'
import { cn, formatPrice } from '../../lib/format'

export function QuantityStepper({ item }: { item: CartItem }) {
  const setQuantity = useCart((s) => s.setQuantity)
  const btn = 'grid h-8 w-8 place-items-center text-lg hover:bg-surface-3 disabled:opacity-30'
  return (
    <div className="inline-flex items-center overflow-hidden rounded-md border border-line">
      <button
        type="button"
        className={btn}
        onClick={() => setQuantity(item.offerId, item.quantity - 1)}
        aria-label={`Decrease quantity of ${item.productName}`}
      >
        −
      </button>
      <span className="w-8 text-center text-sm font-semibold" aria-live="polite">
        {item.quantity}
      </span>
      <button
        type="button"
        className={btn}
        disabled={item.quantity >= MAX_QTY_PER_ITEM}
        onClick={() => setQuantity(item.offerId, item.quantity + 1)}
        aria-label={`Increase quantity of ${item.productName}`}
      >
        +
      </button>
    </div>
  )
}

export function CartLine({ item, children }: { item: CartItem; children?: ReactNode }) {
  return (
    <div className="flex gap-4 p-4">
      <Link to={`/product/${item.productSlug}`} className="h-24 w-18 shrink-0 overflow-hidden rounded">
        <CoverArt name={item.productName} slug={item.productSlug} url={item.coverUrl} className="p-1.5 [&>span]:text-[10px]" />
      </Link>
      <div className="min-w-0 flex-1">
        <Link to={`/product/${item.productSlug}`} className="line-clamp-2 font-semibold hover:underline">
          {item.productName}
        </Link>
        <p className="mt-0.5 text-xs text-ink-faint">
          {item.platform} · {item.region} · Sold by {item.sellerName}
        </p>
        {children}
      </div>
    </div>
  )
}

/** A server-computed amount; a skeleton until the first quote arrives. */
export function QuotedAmount({ cents, currency, className }: { cents: number | undefined; currency: string; className?: string }) {
  if (cents === undefined) return <span className={cn('skeleton inline-block h-5 w-16 align-middle', className)} aria-label="Loading price" />
  return <span className={className}>{formatPrice(cents, currency)}</span>
}

export function CartPage() {
  const { items, remove } = useCart()
  const { quote, lineFor, isError, error, refetch, isFetching } = useCartQuote()

  useEffect(() => {
    document.title = 'Cart — Keyforge'
  }, [])

  if (!items.length) {
    return (
      <EmptyState title="Your cart is empty">
        <Link to="/store" className="btn-cta mt-2">
          Browse the store
        </Link>
      </EmptyState>
    )
  }

  return (
    <div>
      <h1 className="mb-6 text-2xl font-extrabold md:text-3xl">Your cart</h1>
      <div className="grid gap-6 lg:grid-cols-[1fr_340px]">
        <ul className="card divide-y divide-line">
          {items.map((item) => {
            const line = lineFor(item.offerId)
            return (
              <li key={item.offerId} className="relative">
                <CartLine item={item}>
                  <div className="mt-3 flex items-center justify-between gap-3">
                    <QuantityStepper item={item} />
                    <QuotedAmount cents={line?.line_total_cents} currency={quote?.currency ?? item.currency} className="font-bold" />
                  </div>
                  <LineNotice item={item} line={line} />
                </CartLine>
                <button
                  type="button"
                  onClick={() => remove(item.offerId)}
                  className="absolute top-3 right-3 rounded p-1 text-ink-faint hover:bg-surface-2 hover:text-ink"
                  aria-label={`Remove ${item.productName}`}
                >
                  <CloseIcon width={16} height={16} />
                </button>
              </li>
            )
          })}
        </ul>

        <aside className="card h-fit space-y-4 p-5">
          <div className="flex items-baseline justify-between">
            <span className="text-ink-muted">Total</span>
            <QuotedAmount cents={quote?.total_cents} currency={quote?.currency ?? 'EUR'} className="text-2xl font-extrabold" />
          </div>
          {isError && (
            <Alert>
              Couldn't load current prices: {errorMessage(error)}{' '}
              <button type="button" className="underline" onClick={() => refetch()} disabled={isFetching}>
                Retry
              </button>
            </Alert>
          )}
          {quote && !quote.can_checkout && <Alert tone="warning">Fix the items marked above to continue.</Alert>}
          {quote?.can_checkout ? (
            <Link to="/checkout" className="btn-cta w-full">
              Proceed to checkout
            </Link>
          ) : (
            <button type="button" className="btn-cta w-full" disabled>
              Proceed to checkout
            </button>
          )}
          <Link to="/store" className="block text-center text-sm text-brand-soft hover:underline">
            Continue shopping
          </Link>
        </aside>
      </div>
    </div>
  )
}
