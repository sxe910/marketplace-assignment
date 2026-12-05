import { useEffect } from 'react'
import { Link, Navigate, useNavigate } from 'react-router'
import { ApiError } from '../../api/client'
import { useCreateOrder } from '../../api/queries'
import { useCart } from '../../cart/cartStore'
import { LineNotice, useCartQuote } from '../../cart/useCartQuote'
import { Alert, errorMessage, Spinner } from '../../components/States'
import { CartLine, QuotedAmount } from '../cart/CartPage'

/**
 * Order summary priced by the server (POST /api/cart/quote), so stock and
 * prices are live. Placing the order reserves the keys for 15 minutes;
 * payment happens on the order page.
 */
export function CheckoutPage() {
  const navigate = useNavigate()
  const { items, checkoutKey, orderCreated } = useCart()
  const { quote, lineFor, isFetching, isError, error, refetch } = useCartQuote()
  const createOrder = useCreateOrder()

  useEffect(() => {
    document.title = 'Checkout — Keyforge'
  }, [])

  if (!items.length && !createOrder.isPending) return <Navigate to="/cart" replace />

  const stockConflict = createOrder.error instanceof ApiError && createOrder.error.status === 409

  const placeOrder = () => {
    createOrder.mutate(
      {
        body: { items: items.map((i) => ({ offer_id: i.offerId, quantity: i.quantity })) },
        idempotencyKey: checkoutKey,
      },
      {
        onSuccess: (order) => {
          orderCreated(order.id)
          navigate(`/orders/${order.id}`, { replace: true })
        },
        // Someone bought the last keys meanwhile: re-quote to show which lines.
        onError: (err) => {
          if (err instanceof ApiError && err.status === 409) refetch()
        },
      },
    )
  }

  return (
    <div>
      <h1 className="mb-6 text-2xl font-extrabold md:text-3xl">Checkout</h1>
      <div className="grid gap-6 lg:grid-cols-[1fr_360px]">
        <section className="card divide-y divide-line">
          {items.map((item) => {
            const line = lineFor(item.offerId)
            return (
              <CartLine key={item.offerId} item={item}>
                <div className="mt-2 flex items-center justify-between text-sm">
                  <span className="text-ink-muted">Qty {item.quantity}</span>
                  <QuotedAmount cents={line?.line_total_cents} currency={quote?.currency ?? item.currency} className="font-bold" />
                </div>
                <LineNotice item={item} line={line} />
              </CartLine>
            )
          })}
        </section>

        <aside className="card h-fit space-y-4 p-5">
          <div className="flex items-baseline justify-between">
            <span className="text-ink-muted">Total</span>
            <QuotedAmount cents={quote?.total_cents} currency={quote?.currency ?? 'EUR'} className="text-2xl font-extrabold" />
          </div>

          {isFetching && (
            <p className="flex items-center gap-2 text-xs text-ink-muted">
              <Spinner className="h-3.5 w-3.5" /> Checking prices and stock…
            </p>
          )}
          {isError && (
            <Alert>
              Couldn't check prices and stock: {errorMessage(error)}{' '}
              <button type="button" className="underline" onClick={() => refetch()}>
                Retry
              </button>
            </Alert>
          )}
          {stockConflict && <Alert tone="warning">Some items ran out while you were shopping. Adjust them to continue.</Alert>}
          {createOrder.isError && !stockConflict && <Alert>{errorMessage(createOrder.error)}</Alert>}
          {quote && !quote.can_checkout && !stockConflict && (
            <Alert tone="warning">Fix the items marked on the left to continue.</Alert>
          )}

          <button
            type="button"
            className="btn-cta w-full py-3 text-base"
            disabled={!quote?.can_checkout || createOrder.isPending}
            onClick={placeOrder}
          >
            {createOrder.isPending ? 'Reserving your keys…' : 'Place order'}
          </button>
          <p className="text-xs leading-relaxed text-ink-faint">
            Placing the order reserves your keys for 15 minutes while you pay. This is a demo: no real money is charged.
          </p>
          <Link to="/cart" className="block text-center text-sm text-brand-soft hover:underline">
            Back to cart
          </Link>
        </aside>
      </div>
    </div>
  )
}
