import type { ReactNode } from 'react'
import { ApiError } from '../api/client'
import { cn } from '../lib/format'

export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) return err.message
  if (err instanceof Error) return err.message
  return 'Something went wrong.'
}

export function ErrorState({
  error,
  onRetry,
  className,
}: {
  error: unknown
  onRetry?: () => void
  className?: string
}) {
  return (
    <div role="alert" className={cn('card flex flex-col items-center gap-3 p-8 text-center', className)}>
      <p className="font-semibold">Couldn't load this</p>
      <p className="text-sm text-ink-muted">{errorMessage(error)}</p>
      {onRetry && (
        <button type="button" className="btn-ghost" onClick={onRetry}>
          Try again
        </button>
      )}
    </div>
  )
}

export function EmptyState({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="card flex flex-col items-center gap-3 p-10 text-center">
      <p className="text-lg font-semibold">{title}</p>
      {children && <div className="text-sm text-ink-muted">{children}</div>}
    </div>
  )
}

export function Spinner({ className }: { className?: string }) {
  return (
    <span
      role="status"
      aria-label="Loading"
      className={cn('inline-block h-5 w-5 animate-spin rounded-full border-2 border-ink-faint border-t-cta', className)}
    />
  )
}

export function Alert({ tone = 'danger', children }: { tone?: 'danger' | 'warning' | 'success'; children: ReactNode }) {
  return (
    <div
      role={tone === 'danger' ? 'alert' : 'status'}
      className={cn(
        'rounded-md border px-4 py-3 text-sm',
        tone === 'danger' && 'border-danger/50 bg-danger/10 text-danger',
        tone === 'warning' && 'border-warning/50 bg-warning/10 text-warning',
        tone === 'success' && 'border-deal/50 bg-deal/10 text-deal',
      )}
    >
      {children}
    </div>
  )
}
