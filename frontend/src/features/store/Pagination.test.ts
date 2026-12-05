import { describe, expect, it } from 'vitest'
import { pageWindow } from './Pagination'

describe('pageWindow', () => {
  it('shows all pages when there are few', () => {
    expect(pageWindow(2, 3)).toEqual([1, 2, 3])
  })
  it('collapses gaps around the current page', () => {
    expect(pageWindow(5, 10)).toEqual([1, '…', 4, 5, 6, '…', 10])
    expect(pageWindow(1, 10)).toEqual([1, 2, '…', 10])
  })
})
