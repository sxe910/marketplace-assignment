import { useEffect, useId, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { useLocation, useNavigate } from 'react-router'
import { SUGGEST_MIN_CHARS, useSuggest } from '../api/queries'
import type { Suggestion } from '../api/types'
import { cn, formatPrice } from '../lib/format'
import { useDebounced } from '../lib/useDebounced'
import { CoverArt } from './CoverArt'
import { SearchIcon } from './icons'

/** Bold the [start, end) ranges the server reported as matching. */
function Highlighted({ text, ranges }: { text: string; ranges: [number, number][] }) {
  if (!ranges.length) return <>{text}</>
  const parts: ReactNode[] = []
  let at = 0
  for (const [start, end] of [...ranges].sort((a, b) => a[0] - b[0])) {
    if (start < at) continue
    if (start > at) parts.push(text.slice(at, start))
    parts.push(
      <mark key={start} className="bg-transparent font-bold text-cta">
        {text.slice(start, end)}
      </mark>,
    )
    at = end
  }
  parts.push(text.slice(at))
  return <>{parts}</>
}

/**
 * Header search with autocomplete. Waits 250 ms after typing and needs at
 * least 2 characters before asking the API (keeps Neon traffic low).
 * Arrow keys move through suggestions, Enter opens one, or searches.
 */
export function SearchBox({ className }: { className?: string }) {
  const navigate = useNavigate()
  const location = useLocation()
  const listId = useId()
  const [value, setValue] = useState('')
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(-1)
  const boxRef = useRef<HTMLDivElement>(null)

  const q = useDebounced(value.trim(), 250)
  const { data, isFetching } = useSuggest(q)
  const items: Suggestion[] = q.length >= SUGGEST_MIN_CHARS ? (data?.items ?? []) : []
  const showList = open && value.trim().length >= SUGGEST_MIN_CHARS && (items.length > 0 || !isFetching)

  // On navigation, show the search page's query in the box (clear it elsewhere).
  // Adjusted during render rather than in an effect, to avoid an extra pass.
  const [syncedTo, setSyncedTo] = useState<string | null>(null)
  const locKey = location.pathname + location.search
  if (syncedTo !== locKey) {
    setSyncedTo(locKey)
    setValue(location.pathname === '/search' ? (new URLSearchParams(location.search).get('q') ?? '') : '')
    setOpen(false)
  }

  // A new query resets the highlighted suggestion.
  const [activeFor, setActiveFor] = useState(q)
  if (activeFor !== q) {
    setActiveFor(q)
    setActive(-1)
  }

  useEffect(() => {
    const onDown = (e: MouseEvent) => {
      if (!boxRef.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onDown)
    return () => document.removeEventListener('mousedown', onDown)
  }, [])

  const go = (s?: Suggestion) => {
    setOpen(false)
    if (s) navigate(`/product/${s.slug}`)
    else if (value.trim()) navigate(`/search?q=${encodeURIComponent(value.trim())}`)
  }

  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      setOpen(true)
      setActive((i) => Math.min(items.length - 1, i + 1))
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      setActive((i) => Math.max(-1, i - 1))
    } else if (e.key === 'Enter') {
      e.preventDefault()
      go(active >= 0 ? items[active] : undefined)
    } else if (e.key === 'Escape') {
      setOpen(false)
    }
  }

  return (
    <div ref={boxRef} className={cn('relative', className)}>
      <form
        role="search"
        onSubmit={(e) => {
          e.preventDefault()
          go()
        }}
      >
        <SearchIcon className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-ink-faint" />
        <input
          type="search"
          value={value}
          onChange={(e) => {
            setValue(e.target.value)
            setOpen(true)
          }}
          onFocus={() => setOpen(true)}
          onKeyDown={onKeyDown}
          placeholder="Search games, gift cards, DLC…"
          aria-label="Search"
          role="combobox"
          aria-expanded={showList}
          aria-controls={listId}
          aria-autocomplete="list"
          aria-activedescendant={active >= 0 ? `${listId}-${active}` : undefined}
          className="h-11 w-full rounded-md border border-transparent bg-white pr-3 pl-10 text-sm text-cta-ink placeholder:text-slate-500 focus:border-brand-soft focus:outline-none"
        />
      </form>

      {showList && (
        <ul
          id={listId}
          role="listbox"
          className="absolute top-full right-0 left-0 z-50 mt-1 overflow-hidden rounded-md border border-line bg-surface shadow-pop"
        >
          {items.length === 0 ? (
            <li className="px-4 py-3 text-sm text-ink-muted">No matches for “{value.trim()}”</li>
          ) : (
            items.map((s, i) => (
              <li
                key={s.slug}
                id={`${listId}-${i}`}
                role="option"
                aria-selected={i === active}
                onMouseEnter={() => setActive(i)}
                onMouseDown={(e) => {
                  e.preventDefault()
                  go(s)
                }}
                className={cn('flex cursor-pointer items-center gap-3 px-3 py-2', i === active && 'bg-surface-2')}
              >
                <div className="h-12 w-9 shrink-0 overflow-hidden rounded">
                  <CoverArt name={s.name} slug={s.slug} url={s.cover_url} className="p-0 [&>span]:hidden" />
                </div>
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm">
                    <Highlighted text={s.name} ranges={s.highlight} />
                  </p>
                  <p className="text-xs text-ink-faint">
                    {s.platform.name} · {s.region.name}
                  </p>
                </div>
                {s.lowest_price_cents !== null && (
                  <span className="text-sm font-semibold">{formatPrice(s.lowest_price_cents, s.currency)}</span>
                )}
              </li>
            ))
          )}
          {items.length > 0 && (
            <li
              role="option"
              aria-selected={false}
              onMouseDown={(e) => {
                e.preventDefault()
                go()
              }}
              className="cursor-pointer border-t border-line px-4 py-2.5 text-sm text-brand-soft hover:bg-surface-2"
            >
              See all results for “{value.trim()}”
            </li>
          )}
        </ul>
      )}
    </div>
  )
}
