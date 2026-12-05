import type { ReactNode } from 'react'
import { cn, formatPrice } from '../lib/format'

interface Props {
  cents: number | null
  originalCents?: number | null
  currency: string
  size?: 'sm' | 'md' | 'lg'
  className?: string
}

export function Price({ cents, originalCents, currency, size = 'md', className }: Props) {
  if (cents === null) {
    return <span className={cn('text-sm font-semibold text-ink-faint', className)}>Out of stock</span>
  }
  // The server only sends an original price when it is a real discount.
  return (
    <span className={cn('inline-flex flex-wrap items-baseline gap-x-2', className)}>
      <span
        className={cn(
          'font-bold text-ink',
          size === 'sm' && 'text-base',
          size === 'md' && 'text-xl',
          size === 'lg' && 'text-3xl',
        )}
      >
        {formatPrice(cents, currency)}
      </span>
      {originalCents != null && (
        <span className="text-sm text-ink-faint line-through">{formatPrice(originalCents, currency)}</span>
      )}
    </span>
  )
}

/** Shows the server's discount_percent as is; the frontend does no price maths. */
export function DiscountBadge({ percent, className }: { percent: number | null; className?: string }) {
  if (percent === null) return null
  return (
    <span className={cn('rounded bg-deal px-1.5 py-0.5 text-xs font-bold text-bg', className)}>-{percent}%</span>
  )
}

export function Tag({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <span
      className={cn(
        'rounded bg-surface-3 px-1.5 py-0.5 text-[11px] font-semibold tracking-wide text-ink-muted uppercase',
        className,
      )}
    >
      {children}
    </span>
  )
}
