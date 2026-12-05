import { beforeEach, describe, expect, it } from 'vitest'
import { cartCount, MAX_QTY_PER_ITEM, useCart } from './cartStore'

const item = (offerId: number, unitPriceCents = 1000) => ({
  offerId,
  productSlug: `p-${offerId}`,
  productName: `Product ${offerId}`,
  coverUrl: null,
  platform: 'Steam',
  region: 'Global',
  sellerName: 'Seller',
  unitPriceCents,
  currency: 'EUR',
})

describe('cart store', () => {
  beforeEach(() => useCart.getState().clear())

  it('adds items and merges the same offer', () => {
    const { add } = useCart.getState()
    add(item(1))
    add(item(1), 2)
    add(item(2, 550))
    const { items } = useCart.getState()
    expect(items).toHaveLength(2)
    expect(items[0].quantity).toBe(3)
    expect(cartCount(items)).toBe(4)
  })

  it('caps quantity and removes at zero', () => {
    const { add, setQuantity } = useCart.getState()
    add(item(1), 50)
    expect(useCart.getState().items[0].quantity).toBe(MAX_QTY_PER_ITEM)
    setQuantity(1, 0)
    expect(useCart.getState().items).toHaveLength(0)
  })

  it('keeps the idempotency key while the cart is unchanged', () => {
    useCart.getState().add(item(1))
    const key = useCart.getState().checkoutKey
    expect(useCart.getState().checkoutKey).toBe(key)
    useCart.getState().setQuantity(1, 2)
    expect(useCart.getState().checkoutKey).not.toBe(key)
  })

  it('rotates the key after an order is created, so a retry makes a new order', () => {
    useCart.getState().add(item(1))
    const key = useCart.getState().checkoutKey
    useCart.getState().orderCreated('order-1')
    expect(useCart.getState().checkoutKey).not.toBe(key)
    expect(useCart.getState().items).toHaveLength(1)
  })

  it('clears the cart only when its own order is paid', () => {
    useCart.getState().add(item(1))
    useCart.getState().orderCreated('order-1')
    useCart.getState().orderPaid('someone-elses-order')
    expect(useCart.getState().items).toHaveLength(1)
    useCart.getState().orderPaid('order-1')
    expect(useCart.getState().items).toHaveLength(0)
    expect(useCart.getState().pendingOrderId).toBeNull()
  })
})
