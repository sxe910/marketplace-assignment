import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { HomepageBlock } from '../../api/types'
import { BlockRenderer, type BlockProps } from './blocks'

const Fake = ({ block }: BlockProps) => <p>{`${block.type}:${block.title}`}</p>
const registry = { banner: Fake, deals: Fake }

const block = (id: number, type: string, title: string): HomepageBlock => ({
  id,
  type,
  title,
  endpoint: `/api/blocks/${id}`,
})

describe('BlockRenderer', () => {
  it('renders blocks in the order the server sent them', () => {
    render(<BlockRenderer registry={registry} blocks={[block(2, 'deals', 'Top deals'), block(1, 'banner', 'Hero')]} />)
    const texts = screen.getAllByRole('paragraph').map((p) => p.textContent)
    expect(texts).toEqual(['deals:Top deals', 'banner:Hero'])
  })

  it('skips block types it does not know', () => {
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
    render(<BlockRenderer registry={registry} blocks={[block(1, 'quiz', 'New thing'), block(2, 'deals', 'Top deals')]} />)
    expect(screen.queryByText(/quiz/)).toBeNull()
    expect(screen.getByText('deals:Top deals')).toBeInTheDocument()
    warn.mockRestore()
  })
})
