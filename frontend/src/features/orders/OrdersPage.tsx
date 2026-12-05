import { useEffect } from 'react'
import { Link } from 'react-router'
import { useOrders } from '../../api/queries'
import { ChevronRight } from '../../components/icons'
import { EmptyState, ErrorState } from '../../components/States'
import { formatDateTime, formatPrice } from '../../lib/format'
import { StatusBadge } from './StatusBadge'

export function OrdersPage() {
  const { data, isPending, isError, error, refetch } = useOrders()

  useEffect(() => {
    document.title = 'My orders — Keyforge'
  }, [])

  return (
    <div className="mx-auto max-w-3xl">
      <h1 className="mb-6 text-2xl font-extrabold md:text-3xl">My orders</h1>
      {isPending ? (
        <div className="space-y-2" aria-hidden>
          {Array.from({ length: 4 }, (_, i) => (
            <div key={i} className="skeleton h-16 w-full" />
          ))}
        </div>
      ) : isError ? (
        <ErrorState error={error} onRetry={() => refetch()} />
      ) : data.items.length === 0 ? (
        <EmptyState title="No orders yet">
          <Link to="/store" className="btn-cta mt-2">
            Find something to play
          </Link>
        </EmptyState>
      ) : (
        <ul className="card divide-y divide-line">
          {data.items.map((o) => (
            <li key={o.id}>
              <Link to={`/orders/${o.id}`} className="flex items-center gap-4 p-4 hover:bg-surface-2">
                <div className="min-w-0 flex-1">
                  <p className="font-semibold">
                    {o.item_count} item{o.item_count === 1 ? '' : 's'} ·{' '}
                    {formatPrice(o.total_cents, o.currency)}
                  </p>
                  <p className="font-mono text-xs text-ink-faint">
                    #{o.id.slice(0, 8)} · {formatDateTime(o.created_at)}
                  </p>
                </div>
                <StatusBadge status={o.status} />
                <ChevronRight className="text-ink-faint" />
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
