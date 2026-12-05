import { useState, type FormEvent } from 'react'
import { usePayOrder } from '../../api/queries'
import { Alert, errorMessage } from '../../components/States'
import { cn } from '../../lib/format'

/** The simulated gateway's test cards (see docs/architecture.md). */
export const TEST_CARDS = [
  { number: '4242 4242 4242 4242', outcome: 'Succeeds' },
  { number: '4000 0000 0000 0002', outcome: 'Declined' },
  { number: '4000 0000 0000 9995', outcome: 'Insufficient funds' },
]

const formatCard = (v: string) =>
  v
    .replace(/\D/g, '')
    .slice(0, 16)
    .replace(/(\d{4})(?=\d)/g, '$1 ')

const formatExpiry = (v: string) => {
  const d = v.replace(/\D/g, '').slice(0, 4)
  return d.length > 2 ? `${d.slice(0, 2)}/${d.slice(2)}` : d
}

export function PaymentForm({ orderId, disabled, onSubmitted }: { orderId: string; disabled: boolean; onSubmitted: () => void }) {
  const pay = usePayOrder(orderId)
  const [card, setCard] = useState('')
  const [expiry, setExpiry] = useState('')
  const [cvc, setCvc] = useState('')
  const [touched, setTouched] = useState(false)

  const digits = card.replace(/\s/g, '')
  const valid = digits.length === 16 && /^\d{2}\/\d{2}$/.test(expiry) && /^\d{3,4}$/.test(cvc)

  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    setTouched(true)
    if (!valid) return
    pay.mutate({ card_number: digits, expiry, cvc }, { onSuccess: onSubmitted })
  }

  return (
    <form onSubmit={onSubmit} className="space-y-4" noValidate>
      {pay.isError && <Alert>{errorMessage(pay.error)}</Alert>}
      {touched && !valid && <Alert tone="warning">Enter a 16-digit card number, an expiry date (MM/YY) and a CVC.</Alert>}

      <div>
        <label htmlFor="card" className="label">
          Card number
        </label>
        <input
          id="card"
          className="input font-mono tracking-wider"
          inputMode="numeric"
          autoComplete="cc-number"
          placeholder="4242 4242 4242 4242"
          value={card}
          onChange={(e) => setCard(formatCard(e.target.value))}
        />
      </div>
      <div className="grid grid-cols-2 gap-3">
        <div>
          <label htmlFor="exp" className="label">
            Expiry
          </label>
          <input
            id="exp"
            className="input font-mono"
            inputMode="numeric"
            autoComplete="cc-exp"
            placeholder="MM/YY"
            value={expiry}
            onChange={(e) => setExpiry(formatExpiry(e.target.value))}
          />
        </div>
        <div>
          <label htmlFor="cvc" className="label">
            CVC
          </label>
          <input
            id="cvc"
            className="input font-mono"
            inputMode="numeric"
            autoComplete="cc-csc"
            placeholder="123"
            value={cvc}
            onChange={(e) => setCvc(e.target.value.replace(/\D/g, '').slice(0, 4))}
          />
        </div>
      </div>

      <button type="submit" className="btn-cta w-full py-3 text-base" disabled={disabled || pay.isPending}>
        {pay.isPending ? 'Submitting payment…' : 'Pay now'}
      </button>

      <div className="rounded-md border border-dashed border-line p-3">
        <p className="mb-2 text-xs font-semibold text-ink-muted">Test cards (any future expiry and CVC)</p>
        <ul className="space-y-1">
          {TEST_CARDS.map((c) => (
            <li key={c.number}>
              <button
                type="button"
                onClick={() => {
                  setCard(c.number)
                  if (!expiry) setExpiry('12/30')
                  if (!cvc) setCvc('123')
                }}
                className="flex w-full items-center justify-between rounded px-2 py-1 text-left text-xs hover:bg-surface-2"
              >
                <span className="font-mono">{c.number}</span>
                <span className={cn(c.outcome === 'Succeeds' ? 'text-deal' : 'text-danger')}>{c.outcome}</span>
              </button>
            </li>
          ))}
        </ul>
      </div>
    </form>
  )
}
