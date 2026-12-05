import { create } from 'zustand'
import { persist } from 'zustand/middleware'

export const MAX_QTY_PER_ITEM = 10

/**
 * Display data copied from the product page when added. unitPriceCents is the
 * price the buyer saw; the server compares it in the quote to flag changes.
 */
export interface CartItem {
  offerId: number
  productSlug: string
  productName: string
  coverUrl: string | null
  platform: string
  region: string
  sellerName: string
  unitPriceCents: number
  currency: string
  quantity: number
}

interface CartState {
  items: CartItem[]
  /**
   * Sent as the Idempotency-Key when placing the order. It stays the same
   * while the cart is unchanged, so a double click or a retry after a lost
   * response returns the same order instead of reserving keys twice. It is
   * rotated when the cart changes and after an order is created.
   */
  checkoutKey: string
  /** Order created from this cart; the cart is cleared once it is paid. */
  pendingOrderId: string | null

  add: (item: Omit<CartItem, 'quantity'>, quantity?: number) => void
  setQuantity: (offerId: number, quantity: number) => void
  remove: (offerId: number) => void
  clear: () => void
  orderCreated: (orderId: string) => void
  orderPaid: (orderId: string) => void
}

const newKey = () => crypto.randomUUID()

export const useCart = create<CartState>()(
  persist(
    (set, get) => ({
      items: [],
      checkoutKey: newKey(),
      pendingOrderId: null,

      add: (item, quantity = 1) =>
        set((s) => {
          const existing = s.items.find((i) => i.offerId === item.offerId)
          const items = existing
            ? s.items.map((i) =>
                i.offerId === item.offerId
                  ? { ...i, quantity: Math.min(MAX_QTY_PER_ITEM, i.quantity + quantity) }
                  : i,
              )
            : [...s.items, { ...item, quantity: Math.min(MAX_QTY_PER_ITEM, quantity) }]
          return { items, checkoutKey: newKey() }
        }),

      setQuantity: (offerId, quantity) =>
        set((s) => ({
          items:
            quantity <= 0
              ? s.items.filter((i) => i.offerId !== offerId)
              : s.items.map((i) =>
                  i.offerId === offerId ? { ...i, quantity: Math.min(MAX_QTY_PER_ITEM, quantity) } : i,
                ),
          checkoutKey: newKey(),
        })),

      remove: (offerId) =>
        set((s) => ({ items: s.items.filter((i) => i.offerId !== offerId), checkoutKey: newKey() })),

      clear: () => set({ items: [], checkoutKey: newKey(), pendingOrderId: null }),

      orderCreated: (orderId) => set({ pendingOrderId: orderId, checkoutKey: newKey() }),

      orderPaid: (orderId) => {
        if (get().pendingOrderId === orderId) get().clear()
      },
    }),
    { name: 'kf-cart' },
  ),
)

export const cartCount = (items: CartItem[]) => items.reduce((n, i) => n + i.quantity, 0)
