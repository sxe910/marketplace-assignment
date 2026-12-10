import { useState } from 'react'
import { cn } from '../lib/format'

// Gradient pairs for generated covers when a product has no cover_url.
const PALETTES: [string, string][] = [
  ['#5b21d6', '#e0457b'],
  ['#1e3a8a', '#06b6d4'],
  ['#7c2d12', '#f59e0b'],
  ['#064e3b', '#22c55e'],
  ['#4c1d95', '#a855f7'],
  ['#831843', '#f97316'],
  ['#0f172a', '#6366f1'],
  ['#3f6212', '#eab308'],
]

function hash(s: string): number {
  let h = 0
  for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) | 0
  return Math.abs(h)
}

interface Props {
  name: string
  slug: string
  url: string | null
  className?: string
}

/**
 * Product cover. Games and DLC link to their cover art by URL (images are
 * never stored in Postgres). Gift cards, subscriptions, titles without a
 * cover and images that fail to load get a deterministic gradient with the
 * title instead.
 */
export function CoverArt({ name, slug, url, className }: Props) {
  // Remember which URL failed, so a new URL gets a fresh try.
  const [failedUrl, setFailedUrl] = useState<string | null>(null)
  if (url && url !== failedUrl) {
    return (
      <img
        src={url}
        alt=""
        loading="lazy"
        onError={() => setFailedUrl(url)}
        className={cn('h-full w-full object-cover', className)}
      />
    )
  }
  const [from, to] = PALETTES[hash(slug) % PALETTES.length]
  // strip the "Steam Key GLOBAL"-style suffix for the art
  const title = name.replace(/\s*\(.*\)\s*$/, '').replace(/\s+(Steam|GOG|Epic|EA|Ubisoft|Battle|Xbox|PSN|Nintendo).*$/i, '')
  return (
    <div
      aria-hidden
      className={cn('flex h-full w-full items-end p-3', className)}
      style={{ background: `linear-gradient(140deg, ${from}, ${to})` }}
    >
      <span className="line-clamp-3 text-lg leading-tight font-extrabold text-white/90 uppercase drop-shadow">
        {title}
      </span>
    </div>
  )
}
