import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router'
import { ApiError } from '../../api/client'
import { ORDER_POLL_MAX_MS, useOrder } from '../../api/queries'
import type { LicenseKey, Order } from '../../api/types'
import { useCart } from '../../cart/cartStore'
import { CoverArt } from '../../components/CoverArt'
import { CheckIcon, CopyIcon } from '../../components/icons'
import { Alert, EmptyState, ErrorState, Spinner } from '../../components/States'
import { cn, formatCountdown, formatDateTime, formatPrice } from '../../lib/format'
import { PaymentForm } from './PaymentForm'
import { StatusBadge } from './StatusBadge'

function useNow(intervalMs: number, active: boolean) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (!active) return
    const t = setInterval(() => setNow(Date.now()), intervalMs)
    return () => clearInterval(t)
  }, [intervalMs, active])
  return now
}

function KeyCode({ k }: { k: LicenseKey }) {
  const [copied, setCopied] = useState(false)
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(k.code)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      /* clipboard blocked: the code is still selectable */
    }
  }
  return (
    <div className="flex items-center gap-2">
      <code className="flex-1 rounded-md border border-dashed border-cta/60 bg-bg px-3 py-2 font-mono text-sm tracking-wider text-cta select-all">
        {k.code}
      </code>
      <button type="button" onClick={copy} className="btn-ghost px-3" aria-label="Copy key">
        {copied ? <CheckIcon width={16} height={16} className="text-deal" /> : <CopyIcon width={16} height={16} />}
        <span className="hidden sm:inline">{copied ? 'Copied' : 'Copy'}</span>
      </button>
    </div>
  )
}

function OrderItems({ order }: { order: Order }) {
  return (
    <ul className="card divide-y divide-line">
      {order.items.map((it) => (
        <li key={it.id} className="flex gap-4 p-4">
          <Link to={`/product/${it.product.slug}`} className="h-24 w-18 shrink-0 overflow-hidden rounded">
            <CoverArt name={it.product.name} slug={it.product.slug} url={it.product.cover_url} className="p-1.5 [&>span]:text-[10px]" />
          </Link>
          <div className="min-w-0 flex-1">
            <div className="flex justify-between gap-3">
              <Link to={`/product/${it.product.slug}`} className="line-clamp-2 font-semibold hover:underline">
                {it.product.name}
              </Link>
              <span className="shrink-0 font-bold">{formatPrice(it.line_total_cents, order.currency)}</span>
            </div>
            <p className="mt-0.5 text-xs text-ink-faint">
              {it.product.platform.name} · {it.product.region.name} · Sold by {it.seller.name} · Qty {it.quantity}
            </p>
            {it.keys && it.keys.length > 0 && (
              <div className="mt-3 space-y-2">
                {it.keys.map((k) => (
                  <KeyCode key={k.id} k={k} />
                ))}
              </div>
            )}
          </div>
        </li>
      ))}
    </ul>
  )
}

export function OrderPage() {
  const { id = '' } = useParams()
  const [pollingSince, setPollingSince] = useState<number | null>(null)
  const { data: order, isPending, isError, error, refetch, isFetching } = useOrder(id, pollingSince)
  const orderPaid = useCart((s) => s.orderPaid)

  const pending = order?.status === 'pending'
  const processing = pending && order.payment_ref !== null
  const now = useNow(1000, pending)
  const secondsLeft = order ? (new Date(order.expires_at).getTime() - now) / 1000 : 0
  const timedOut = pending && secondsLeft <= 0
  const pollGaveUp = processing && pollingSince !== null && now - pollingSince >= ORDER_POLL_MAX_MS

  useEffect(() => {
    document.title = 'Order — Keyforge'
  }, [])

  // Opened (or reloaded) while a payment is processing: start polling from now.
  if (processing && pollingSince === null) setPollingSince(now)

  useEffect(() => {
    if (order?.status === 'paid') orderPaid(order.id)
  }, [order?.status, order?.id, orderPaid])

  // When the reservation runs out, ask the server for the final state once.
  useEffect(() => {
    if (timedOut && !processing) refetch()
  }, [timedOut, processing, refetch])

  if (isPending) {
    return (
      <div className="grid place-items-center py-24">
        <Spinner className="h-8 w-8" />
      </div>
    )
  }
  if (isError) {
    if (error instanceof ApiError && error.status === 404) {
      return (
        <EmptyState title="Order not found">
          <Link to="/orders" className="text-brand-soft hover:underline">
            Your orders
          </Link>
        </EmptyState>
      )
    }
    return <ErrorState error={error} onRetry={() => refetch()} />
  }

  return (
    <div className="mx-auto max-w-5xl">
      <div className="mb-6 flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-extrabold md:text-3xl">Order</h1>
          <p className="mt-1 font-mono text-xs text-ink-faint">
            #{order.id.slice(0, 8)} · {formatDateTime(order.created_at)}
          </p>
        </div>
        <StatusBadge status={order.status} processing={processing} />
      </div>

      <div className="grid gap-6 lg:grid-cols-[1fr_360px]">
        <div className="space-y-4">
          {order.status === 'paid' && (
            <Alert tone="success">
              Payment received. Your key{order.items.reduce((n, i) => n + i.quantity, 0) > 1 ? 's are' : ' is'} below and
              always available in <Link to="/orders" className="underline">your orders</Link>.
            </Alert>
          )}
          {order.status === 'failed' && (
            <Alert>
              Payment failed{order.failure_reason ? `: ${order.failure_reason}` : ''}. Nothing was charged and the keys were
              released. <Link to="/checkout" className="underline">Try checking out again</Link>.
            </Alert>
          )}
          {order.status === 'expired' && (
            <Alert tone="warning">
              This order expired before it was paid, so its keys went back on sale.{' '}
              <Link to="/checkout" className="underline">Check out again</Link>.
            </Alert>
          )}
          <OrderItems order={order} />
        </div>

        <aside className="card h-fit space-y-4 p-5">
          <div className="flex items-baseline justify-between">
            <span className="text-ink-muted">Total</span>
            <span className="text-2xl font-extrabold">{formatPrice(order.total_cents, order.currency)}</span>
          </div>

          {pending && !processing && (
            <>
              <div
                className={cn(
                  'rounded-md px-3 py-2 text-center text-sm',
                  secondsLeft < 120 ? 'bg-danger/15 text-danger' : 'bg-surface-2 text-ink-muted',
                )}
              >
                {timedOut ? (
                  'Reservation expired'
                ) : (
                  <>
                    Keys reserved for <span className="font-mono font-bold text-ink">{formatCountdown(secondsLeft)}</span>
                  </>
                )}
              </div>
              <PaymentForm orderId={order.id} disabled={timedOut} onSubmitted={() => setPollingSince(Date.now())} />
            </>
          )}

          {processing && (
            <div className="flex flex-col items-center gap-3 py-6 text-center">
              {pollGaveUp ? (
                <>
                  <p className="font-semibold">Still waiting for the payment provider</p>
                  <p className="text-sm text-ink-muted">This is taking longer than usual.</p>
                  <button
                    type="button"
                    className="btn-ghost"
                    disabled={isFetching}
                    onClick={() => {
                      setPollingSince(Date.now())
                      refetch()
                    }}
                  >
                    Check again
                  </button>
                </>
              ) : (
                <>
                  <Spinner className="h-10 w-10 border-4" />
                  <p className="font-semibold">Processing your payment…</p>
                  <p className="text-sm text-ink-muted">Don't close this page. Your keys appear here once it's confirmed.</p>
                </>
              )}
            </div>
          )}

          {order.status === 'paid' && order.paid_at && (
            <p className="text-sm text-ink-muted">Paid {formatDateTime(order.paid_at)}</p>
          )}
        </aside>
      </div>
    </div>
  )
}
