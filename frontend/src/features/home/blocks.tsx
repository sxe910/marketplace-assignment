import { useEffect, useRef, useState, type ComponentType } from 'react'
import { Link } from 'react-router'
import { useBlockData } from '../../api/queries'
import type { BannerBlockData, HomepageBlock, ProductRailData } from '../../api/types'
import { ChevronLeft, ChevronRight } from '../../components/icons'
import { ProductCard, ProductCardSkeleton } from '../../components/ProductCard'
import { ErrorState } from '../../components/States'
import { cn } from '../../lib/format'

export interface BlockProps {
  block: HomepageBlock
}

const BANNER_GRADIENTS = [
  'linear-gradient(120deg, #5b21d6 0%, #a21caf 60%, #f43f5e 100%)',
  'linear-gradient(120deg, #1e3a8a 0%, #5b21d6 70%, #8b5cf6 100%)',
  'linear-gradient(120deg, #0f766e 0%, #1e40af 70%, #5b21d6 100%)',
]

export function BannerCarousel({ block }: BlockProps) {
  const { data, isPending, isError, error, refetch } = useBlockData<BannerBlockData>(block.endpoint)
  const [index, setIndex] = useState(0)
  const count = data?.items.length ?? 0

  useEffect(() => {
    if (count < 2) return
    const t = setInterval(() => setIndex((i) => (i + 1) % count), 6000)
    return () => clearInterval(t)
  }, [count])

  if (isPending) return <div className="skeleton h-56 w-full md:h-72" aria-hidden />
  if (isError) return <ErrorState error={error} onRetry={() => refetch()} />
  if (!count) return null

  return (
    <section aria-roledescription="carousel" aria-label={block.title} className="relative overflow-hidden rounded-card">
      <div className="flex transition-transform duration-500" style={{ transform: `translateX(-${index * 100}%)` }}>
        {data.items.map((b, i) => (
          <Link
            key={b.id}
            to={b.link_url}
            aria-hidden={i !== index}
            tabIndex={i === index ? 0 : -1}
            className="flex h-56 w-full shrink-0 flex-col justify-center gap-3 px-8 md:h-72 md:px-14"
            style={
              b.image_url
                ? { background: `center / cover url(${b.image_url})` }
                : { background: BANNER_GRADIENTS[i % BANNER_GRADIENTS.length] }
            }
          >
            <h2 className="max-w-xl text-3xl leading-tight font-black md:text-5xl">{b.title}</h2>
            {b.subtitle && <p className="max-w-lg text-base text-white/85 md:text-lg">{b.subtitle}</p>}
            <span className="btn-cta mt-2 w-fit">Shop now</span>
          </Link>
        ))}
      </div>
      {count > 1 && (
        <div className="absolute bottom-4 left-1/2 flex -translate-x-1/2 gap-2">
          {data.items.map((b, i) => (
            <button
              key={b.id}
              type="button"
              onClick={() => setIndex(i)}
              aria-label={`Show banner ${i + 1}`}
              aria-current={i === index}
              className={cn('h-2 rounded-full transition-all', i === index ? 'w-6 bg-cta' : 'w-2 bg-white/50')}
            />
          ))}
        </div>
      )}
    </section>
  )
}

const RAIL_LINKS: Record<string, string> = {
  deals: '/store?sort=discount',
  'best-sellers': '/store?sort=popular',
  'new-releases': '/store?sort=newest',
}

export function ProductRail({ block }: BlockProps) {
  const { data, isPending, isError, error, refetch } = useBlockData<ProductRailData>(block.endpoint)
  const scroller = useRef<HTMLDivElement>(null)
  const scroll = (dir: 1 | -1) => scroller.current?.scrollBy({ left: dir * scroller.current.clientWidth * 0.8, behavior: 'smooth' })
  const seeAll = RAIL_LINKS[block.type]

  if (!isPending && !isError && data.items.length === 0) return null

  return (
    <section aria-label={block.title}>
      <div className="mb-3 flex items-center justify-between">
        <h2 className="text-xl font-extrabold md:text-2xl">{block.title}</h2>
        <div className="flex items-center gap-1">
          {seeAll && (
            <Link to={seeAll} className="mr-2 text-sm font-semibold text-brand-soft hover:underline">
              See all
            </Link>
          )}
          <button type="button" onClick={() => scroll(-1)} className="hidden rounded-md p-1.5 hover:bg-surface-2 md:block" aria-label="Scroll left">
            <ChevronLeft />
          </button>
          <button type="button" onClick={() => scroll(1)} className="hidden rounded-md p-1.5 hover:bg-surface-2 md:block" aria-label="Scroll right">
            <ChevronRight />
          </button>
        </div>
      </div>
      {isError ? (
        <ErrorState error={error} onRetry={() => refetch()} />
      ) : (
        <div ref={scroller} className="-mx-4 flex snap-x gap-3 overflow-x-auto px-4 pb-2 [scrollbar-width:none] md:gap-4">
          {(isPending ? Array.from({ length: 6 }, () => null) : data.items).map((p, i) => (
            <div key={p?.id ?? i} className="w-40 shrink-0 snap-start sm:w-48">
              {p ? <ProductCard product={p} /> : <ProductCardSkeleton />}
            </div>
          ))}
        </div>
      )}
    </section>
  )
}

/**
 * Block type → component. The server decides which blocks show and in what
 * order; adding a provider of an existing kind needs no frontend change.
 */
export const BLOCK_COMPONENTS: Record<string, ComponentType<BlockProps>> = {
  banner: BannerCarousel,
  deals: ProductRail,
  'best-sellers': ProductRail,
  'new-releases': ProductRail,
}

/** Renders each block; types this build doesn't know are skipped. */
export function BlockRenderer({
  blocks,
  registry = BLOCK_COMPONENTS,
}: {
  blocks: HomepageBlock[]
  registry?: Record<string, ComponentType<BlockProps>>
}) {
  return (
    <div className="space-y-10">
      {blocks.map((b) => {
        const Component = registry[b.type]
        if (!Component) {
          if (import.meta.env.DEV) console.warn(`Unknown homepage block type "${b.type}", skipped`)
          return null
        }
        return <Component key={b.id} block={b} />
      })}
    </div>
  )
}
