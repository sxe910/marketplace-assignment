import { useMemo } from 'react'
import { useQuote } from '../api/queries'
import type { QuotedLine } from '../api/types'
import { formatPrice } from '../lib/format'
import { useCart, type CartItem } from './cartStore'

/**
 * The server's quote for the current cart. Every price, line total and total
 * on the cart and checkout pages comes from here; nothing is added up in the
 * browser.
 */
export function useCartQuote() {
  const items = useCart((s) => s.items)
  const body = useMemo(
    () => ({
      items: items.map((i) => ({ offer_id: i.offerId, quantity: i.quantity, seen_price_cents: i.unitPriceCents })),
    }),
    [items],
  )
  const query = useQuote(body)
  const lines = useMemo(() => new Map(query.data?.items.map((l) => [l.offer_id, l])), [query.data])
  return { ...query, quote: query.data, lineFor: (offerId: number) => lines.get(offerId) }
}

/** What's wrong with a cart line, as reported by the quote, plus a quick fix. */
export function LineNotice({ item, line }: { item: CartItem; line: QuotedLine | undefined }) {
  const { remove, setQuantity } = useCart()
  if (!line || line.status === 'ok') return null

  const fix = 'font-semibold text-brand-soft hover:underline'
  return (
    <div className="mt-2 flex flex-wrap items-center gap-2 text-xs">
      {line.status === 'unavailable' && (
        <>
          <span className="font-semibold text-danger">No longer available.</span>
          <button type="button" className={fix} onClick={() => remove(item.offerId)}>
            Remove
          </button>
        </>
      )}
      {line.status === 'sold_out' && (
        <>
          <span className="font-semibold text-danger">Sold out.</span>
          <button type="button" className={fix} onClick={() => remove(item.offerId)}>
            Remove
          </button>
        </>
      )}
      {line.status === 'low_stock' && (
        <>
          <span className="font-semibold text-warning">Only {line.stock} left.</span>
          <button type="button" className={fix} onClick={() => setQuantity(item.offerId, line.stock)}>
            Change to {line.stock}
          </button>
        </>
      )}
      {line.status === 'price_changed' && line.seen_price_cents !== null && line.unit_price_cents !== null && (
        <span className="text-warning">
          Price changed from {formatPrice(line.seen_price_cents, item.currency)} to{' '}
          {formatPrice(line.unit_price_cents, item.currency)}.
        </span>
      )}
    </div>
  )
}
