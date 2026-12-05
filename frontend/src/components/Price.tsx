import type { ReactNode } from 'react'
import { cn, formatPrice } from '../lib/format'

interface Props {
  cents: number | null
  originalCents?: number | null
  /** The server's discount_percent, shown as is. */
  discountPercent?: number | null
  /** Small caption above the price, e.g. "From". */
  label?: string
  currency: string
  size?: 'sm' | 'md' | 'lg'
  /** 'right' applies from the sm breakpoint; narrow screens stay left-aligned. */
  align?: 'left' | 'right'
  className?: string
}

/**
 * A price the way the store shows it: a small line with the caption, the
 * struck-through original and the discount, and the price large and bold
 * below. The server sends an original price only for a real discount.
 */
export function Price({ cents, originalCents, discountPercent, label, currency, size = 'md', align = 'left', className }: Props) {
  if (cents === null) {
    return <span className={cn('text-sm font-semibold text-ink-muted', className)}>Out of stock</span>
  }
  const hasDiscount = originalCents != null
  return (
    <span className={cn('flex flex-col', align === 'right' ? 'items-start sm:items-end' : 'items-start', className)}>
      {(label || hasDiscount) && (
        <span className="flex items-baseline gap-1.5 text-xs leading-tight font-semibold">
          {label && <span className="text-ink-muted">{label}</span>}
          {hasDiscount && <s className="text-ink-muted">{formatPrice(originalCents, currency)}</s>}
          {hasDiscount && discountPercent != null && <span className="text-deal">-{discountPercent}%</span>}
        </span>
      )}
      <span
        className={cn(
          'leading-tight font-bold text-ink',
          size === 'sm' && 'text-lg',
          size === 'md' && 'text-xl',
          size === 'lg' && 'text-3xl',
        )}
      >
        {formatPrice(cents, currency)}
      </span>
    </span>
  )
}

/** Shows the server's discount_percent as is; the frontend does no price maths. */
export function DiscountBadge({ percent, className }: { percent: number | null; className?: string }) {
  if (percent === null) return null
  return <span className={cn('bg-deal px-1.5 py-0.5 text-xs font-bold text-footer', className)}>-{percent}%</span>
}

/** Small uppercase label; "accent" is the teal used for regions. */
export function Tag({ children, accent, className }: { children: ReactNode; accent?: boolean; className?: string }) {
  return (
    <span
      className={cn(
        'inline-block px-1.5 py-0.5 text-[11px] leading-4 font-bold tracking-wide uppercase',
        accent ? 'text-brand-soft ring-1 ring-brand-soft/60 ring-inset' : 'bg-surface-3 text-ink',
        className,
      )}
    >
      {children}
    </span>
  )
}
