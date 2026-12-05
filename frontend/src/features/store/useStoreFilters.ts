import { useCallback, useMemo } from 'react'
import { useSearchParams } from 'react-router'
import { filtersToParams, parseFilters, type StoreFilters } from '../../lib/filters'

/**
 * The URL is the single source of truth for store filters. Any change other
 * than the page itself sends the user back to page 1.
 */
export function useStoreFilters() {
  const [params, setParams] = useSearchParams()
  const filters = useMemo(() => parseFilters(params), [params])

  const update = useCallback(
    (patch: Partial<StoreFilters>) => {
      setParams((prev) => {
        const current = parseFilters(prev)
        const next = { ...current, ...patch, page: patch.page ?? 1 }
        return filtersToParams(next)
      })
    },
    [setParams],
  )

  return [filters, update] as const
}
