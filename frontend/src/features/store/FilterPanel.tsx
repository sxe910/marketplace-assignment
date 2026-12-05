import { useState } from 'react'
import type { Facets, FacetValue } from '../../api/types'
import { FACET_KEYS, type FacetKey, type StoreFilters } from '../../lib/filters'
import { cn, PRODUCT_TYPE_LABEL } from '../../lib/format'

const FACET_TITLES: Record<FacetKey, string> = {
  type: 'Product type',
  platform: 'Platform',
  region: 'Region',
  genre: 'Genre',
}

const ORDER: FacetKey[] = ['type', 'platform', 'region', 'genre']

function FacetGroup({
  title,
  values,
  selected,
  onToggle,
  labelFor,
}: {
  title: string
  values: FacetValue[]
  selected: string[]
  onToggle: (slug: string) => void
  labelFor?: (v: FacetValue) => string
}) {
  const [expanded, setExpanded] = useState(false)
  // Collapsed groups show the first 6 values plus anything already selected.
  const visible = expanded ? values : values.filter((v, i) => i < 6 || selected.includes(v.slug))
  if (!values.length) return null
  return (
    <fieldset className="border-b border-line py-4">
      <legend className="label mb-2">{title}</legend>
      <ul className="space-y-1">
        {visible.map((v) => {
          const checked = selected.includes(v.slug)
          const disabled = v.count === 0 && !checked
          return (
            <li key={v.slug}>
              <label
                className={cn(
                  'flex cursor-pointer items-center gap-2 rounded px-1 py-1 text-sm hover:bg-surface-2',
                  disabled && 'cursor-default opacity-40 hover:bg-transparent',
                )}
              >
                <input
                  type="checkbox"
                  checked={checked}
                  disabled={disabled}
                  onChange={() => onToggle(v.slug)}
                  className="h-4 w-4 accent-cta"
                />
                <span className="flex-1">{labelFor ? labelFor(v) : v.name}</span>
                <span className="text-xs text-ink-faint">{v.count}</span>
              </label>
            </li>
          )
        })}
      </ul>
      {values.length > 6 && (
        <button
          type="button"
          onClick={() => setExpanded((e) => !e)}
          className="mt-1 px-1 text-xs font-semibold text-brand-soft hover:underline"
        >
          {expanded ? 'Show less' : `Show all ${values.length}`}
        </button>
      )}
    </fieldset>
  )
}

function PriceRange({
  min,
  max,
  onApply,
}: {
  min: number | null
  max: number | null
  onApply: (min: number | null, max: number | null) => void
}) {
  // The parent remounts this (key) when the URL's prices change.
  const [lo, setLo] = useState(min?.toString() ?? '')
  const [hi, setHi] = useState(max?.toString() ?? '')

  const parse = (s: string) => (s.trim() === '' || Number.isNaN(Number(s)) ? null : Math.max(0, Number(s)))

  return (
    <form
      className="border-b border-line py-4"
      onSubmit={(e) => {
        e.preventDefault()
        onApply(parse(lo), parse(hi))
      }}
    >
      <p className="label mb-2">Price (€)</p>
      <div className="flex items-center gap-2">
        <input className="input py-1.5" inputMode="decimal" placeholder="Min" aria-label="Minimum price" value={lo} onChange={(e) => setLo(e.target.value)} />
        <span className="text-ink-faint">–</span>
        <input className="input py-1.5" inputMode="decimal" placeholder="Max" aria-label="Maximum price" value={hi} onChange={(e) => setHi(e.target.value)} />
        <button type="submit" className="btn-ghost px-3 py-1.5">
          Go
        </button>
      </div>
    </form>
  )
}

export function FilterPanel({
  filters,
  facets,
  update,
}: {
  filters: StoreFilters
  facets: Facets | undefined
  update: (patch: Partial<StoreFilters>) => void
}) {
  const toggle = (key: FacetKey, slug: string) => {
    const cur = filters[key]
    update({ [key]: cur.includes(slug) ? cur.filter((s) => s !== slug) : [...cur, slug] })
  }

  return (
    <div>
      <label className="flex cursor-pointer items-center gap-2 border-b border-line py-4 text-sm font-semibold">
        <input
          type="checkbox"
          checked={filters.in_stock}
          onChange={(e) => update({ in_stock: e.target.checked })}
          className="h-4 w-4 accent-cta"
        />
        In stock only
      </label>

      <PriceRange
        key={`${filters.price_min}-${filters.price_max}`}
        min={filters.price_min}
        max={filters.price_max}
        onApply={(price_min, price_max) => update({ price_min, price_max })}
      />

      {facets
        ? ORDER.map((key) => (
            <FacetGroup
              key={key}
              title={FACET_TITLES[key]}
              values={facets[key]}
              selected={filters[key]}
              onToggle={(slug) => toggle(key, slug)}
              labelFor={key === 'type' ? (v) => PRODUCT_TYPE_LABEL[v.slug] ?? v.name : undefined}
            />
          ))
        : FACET_KEYS.map((k) => (
            <div key={k} className="space-y-2 border-b border-line py-4" aria-hidden>
              <div className="skeleton h-3 w-24" />
              <div className="skeleton h-4 w-full" />
              <div className="skeleton h-4 w-5/6" />
              <div className="skeleton h-4 w-2/3" />
            </div>
          ))}
    </div>
  )
}
