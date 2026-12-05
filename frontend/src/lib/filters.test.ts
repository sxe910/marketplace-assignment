import { describe, expect, it } from 'vitest'
import { activeFilterCount, filtersToApiQuery, filtersToParams, parseFilters } from './filters'

const parse = (qs: string) => parseFilters(new URLSearchParams(qs))

describe('store filters ↔ URL', () => {
  it('parses an empty URL to defaults', () => {
    expect(parse('')).toEqual({
      q: '',
      platform: [],
      region: [],
      type: [],
      genre: [],
      price_min: null,
      price_max: null,
      in_stock: false,
      sort: 'popular',
      page: 1,
    })
  })

  it('defaults to relevance sort when searching', () => {
    expect(parse('q=witcher').sort).toBe('relevance')
    expect(filtersToParams(parse('q=witcher')).toString()).toBe('q=witcher')
  })

  it('round-trips every filter', () => {
    const qs = 'q=elden&platform=steam%2Cgog&region=europe&type=game&genre=rpg&price_min=5&price_max=40&in_stock=true&sort=price_asc&page=3'
    const f = parse(qs)
    expect(f.platform).toEqual(['steam', 'gog'])
    expect(f.price_min).toBe(5)
    expect(f.page).toBe(3)
    expect(parseFilters(filtersToParams(f))).toEqual(f)
  })

  it('ignores invalid values instead of failing', () => {
    const f = parse('sort=bogus&page=-2&price_min=abc&price_max=-5')
    expect(f.sort).toBe('popular')
    expect(f.page).toBe(1)
    expect(f.price_min).toBeNull()
    expect(f.price_max).toBeNull()
  })

  it('leaves defaults out of the URL', () => {
    expect(filtersToParams(parse('sort=popular&page=1')).toString()).toBe('')
  })

  it('builds the API query with comma-joined facets and a page size', () => {
    const q = filtersToApiQuery(parse('platform=steam,xbox&in_stock=true'))
    expect(q.platform).toBe('steam,xbox')
    expect(q.region).toBeUndefined()
    expect(q.in_stock).toBe(true)
    expect(q.per_page).toBe(24)
  })

  it('counts active filters but not the query, sort or page', () => {
    expect(activeFilterCount(parse('q=x&platform=a,b&price_max=10&in_stock=true&sort=newest&page=2'))).toBe(4)
  })
})
