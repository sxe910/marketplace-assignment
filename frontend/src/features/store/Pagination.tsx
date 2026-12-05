import { ChevronLeft, ChevronRight } from '../../components/icons'
import { cn } from '../../lib/format'

/** Page numbers to show: first, last, and a window around the current page. */
export function pageWindow(page: number, total: number): (number | '…')[] {
  const pages = new Set([1, total, page - 1, page, page + 1].filter((p) => p >= 1 && p <= total))
  const sorted = [...pages].sort((a, b) => a - b)
  const out: (number | '…')[] = []
  sorted.forEach((p, i) => {
    if (i > 0 && p - sorted[i - 1] > 1) out.push('…')
    out.push(p)
  })
  return out
}

export function Pagination({ page, totalPages, onPage }: { page: number; totalPages: number; onPage: (p: number) => void }) {
  if (totalPages <= 1) return null
  const btn = 'grid h-9 min-w-9 place-items-center rounded-md px-2 text-sm font-semibold'
  return (
    <nav aria-label="Pagination" className="mt-8 flex items-center justify-center gap-1">
      <button type="button" className={cn(btn, 'hover:bg-surface-2 disabled:opacity-30')} disabled={page <= 1} onClick={() => onPage(page - 1)} aria-label="Previous page">
        <ChevronLeft />
      </button>
      {pageWindow(page, totalPages).map((p, i) =>
        p === '…' ? (
          <span key={`gap-${i}`} className="px-1 text-ink-faint">
            …
          </span>
        ) : (
          <button
            key={p}
            type="button"
            onClick={() => onPage(p)}
            aria-current={p === page ? 'page' : undefined}
            className={cn(btn, p === page ? 'bg-cta text-cta-ink' : 'hover:bg-surface-2')}
          >
            {p}
          </button>
        ),
      )}
      <button type="button" className={cn(btn, 'hover:bg-surface-2 disabled:opacity-30')} disabled={page >= totalPages} onClick={() => onPage(page + 1)} aria-label="Next page">
        <ChevronRight />
      </button>
    </nav>
  )
}
