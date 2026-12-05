const formatters = new Map<string, Intl.NumberFormat>()

/** 1999, 'EUR' → "€19.99" */
export function formatPrice(cents: number, currency = 'EUR'): string {
  let f = formatters.get(currency)
  if (!f) {
    f = new Intl.NumberFormat('en-IE', { style: 'currency', currency })
    formatters.set(currency, f)
  }
  return f.format(cents / 100)
}

export function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })
}

export function formatDateTime(iso: string): string {
  return new Date(iso).toLocaleString('en-GB', {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

/** 125 → "2:05" */
export function formatCountdown(totalSeconds: number): string {
  const s = Math.max(0, Math.floor(totalSeconds))
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
}

export function cn(...classes: (string | false | null | undefined)[]): string {
  return classes.filter(Boolean).join(' ')
}

export const PRODUCT_TYPE_LABEL: Record<string, string> = {
  game: 'Game',
  dlc: 'DLC',
  gift_card: 'Gift card',
  subscription: 'Subscription',
}
