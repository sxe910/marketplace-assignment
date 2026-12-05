import type { OrderStatus } from '../../api/types'
import { cn } from '../../lib/format'

const STYLES: Record<OrderStatus, { label: string; cls: string }> = {
  pending: { label: 'Awaiting payment', cls: 'bg-warning/15 text-warning' },
  paid: { label: 'Paid', cls: 'bg-deal/15 text-deal' },
  failed: { label: 'Payment failed', cls: 'bg-danger/15 text-danger' },
  expired: { label: 'Expired', cls: 'bg-surface-3 text-ink-muted' },
}

export function StatusBadge({ status, processing = false }: { status: OrderStatus; processing?: boolean }) {
  const s = processing ? { label: 'Processing', cls: 'bg-brand/30 text-brand-soft' } : STYLES[status]
  return <span className={cn('rounded-full px-3 py-1 text-xs font-bold', s.cls)}>{s.label}</span>
}
