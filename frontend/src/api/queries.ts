import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { filtersToApiQuery, type StoreFilters } from '../lib/filters'
import { api } from './client'
import type {
  AuthResponse,
  CreateOrderRequest,
  Homepage,
  Lookups,
  Order,
  OrderList,
  PayRequest,
  PayResponse,
  ProductDetail,
  ProductList,
  Quote,
  QuoteRequest,
  SuggestResponse,
} from './types'

export const queryKeys = {
  lookups: ['lookups'] as const,
  products: (f: StoreFilters) => ['products', filtersToApiQuery(f)] as const,
  product: (slug: string) => ['product', slug] as const,
  suggest: (q: string) => ['suggest', q] as const,
  quote: (body: QuoteRequest) => ['quote', body] as const,
  homepage: ['homepage'] as const,
  block: (endpoint: string) => ['block', endpoint] as const,
  orders: ['orders'] as const,
  order: (id: string) => ['order', id] as const,
}

// --- Catalog ----------------------------------------------------------------

export function useLookups() {
  return useQuery({
    queryKey: queryKeys.lookups,
    queryFn: ({ signal }) => api<Lookups>('/api/lookups', { signal }),
    staleTime: 10 * 60_000,
  })
}

export function useProducts(filters: StoreFilters) {
  return useQuery({
    queryKey: queryKeys.products(filters),
    queryFn: ({ signal }) => api<ProductList>('/api/products', { query: filtersToApiQuery(filters), signal }),
    // keep the old grid (dimmed) while the next page or filter loads
    placeholderData: keepPreviousData,
  })
}

export function useProduct(slug: string) {
  return useQuery({
    queryKey: queryKeys.product(slug),
    queryFn: ({ signal }) => api<ProductDetail>(`/api/products/${encodeURIComponent(slug)}`, { signal }),
  })
}

export const SUGGEST_MIN_CHARS = 2

export function useSuggest(q: string) {
  return useQuery({
    queryKey: queryKeys.suggest(q),
    queryFn: ({ signal }) => api<SuggestResponse>('/api/search/suggest', { query: { q }, signal }),
    enabled: q.length >= SUGGEST_MIN_CHARS,
    placeholderData: keepPreviousData,
  })
}

/**
 * Prices the cart on the server: current unit prices, line totals, the total
 * and a status per line. The frontend shows these numbers and computes none.
 */
export function useQuote(body: QuoteRequest) {
  return useQuery({
    queryKey: queryKeys.quote(body),
    queryFn: ({ signal }) => api<Quote>('/api/cart/quote', { method: 'POST', body, signal }),
    enabled: body.items.length > 0,
    staleTime: 0,
    // keep showing the last quote while a quantity change is re-priced
    placeholderData: keepPreviousData,
  })
}

// --- Homepage ---------------------------------------------------------------

export function useHomepage() {
  return useQuery({
    queryKey: queryKeys.homepage,
    queryFn: ({ signal }) => api<Homepage>('/api/homepage', { signal }),
  })
}

/** Each block fetches its own data from the endpoint the server gave it. */
export function useBlockData<T>(endpoint: string) {
  return useQuery({
    queryKey: queryKeys.block(endpoint),
    queryFn: ({ signal }) => api<T>(endpoint, { signal }),
  })
}

// --- Auth -------------------------------------------------------------------

export interface Credentials {
  email: string
  password: string
}

export function useLogin() {
  return useMutation({
    mutationFn: (body: Credentials) => api<AuthResponse>('/api/auth/login', { method: 'POST', body }),
  })
}

export function useRegister() {
  return useMutation({
    mutationFn: (body: Credentials) => api<AuthResponse>('/api/auth/register', { method: 'POST', body }),
  })
}

// --- Orders -----------------------------------------------------------------

export function useCreateOrder() {
  return useMutation({
    mutationFn: ({ body, idempotencyKey }: { body: CreateOrderRequest; idempotencyKey: string }) =>
      api<Order>('/api/orders', { method: 'POST', body, headers: { 'Idempotency-Key': idempotencyKey } }),
  })
}

export function usePayOrder(orderId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: PayRequest) =>
      api<PayResponse>(`/api/orders/${orderId}/pay`, { method: 'POST', body }),
    onSuccess: () => qc.invalidateQueries({ queryKey: queryKeys.order(orderId) }),
  })
}

export const ORDER_POLL_MS = 2_000
export const ORDER_POLL_MAX_MS = 30_000

/**
 * Polls every 2 s while a submitted payment is processing (pending with a
 * payment_ref), for at most 30 s; then stops, to keep load on the free-tier
 * database low. `pollingSince` is when the payment was submitted.
 */
export function useOrder(id: string, pollingSince: number | null) {
  return useQuery({
    queryKey: queryKeys.order(id),
    queryFn: ({ signal }) => api<Order>(`/api/orders/${id}`, { signal }),
    refetchInterval: (query) => {
      const o = query.state.data
      const processing = o?.status === 'pending' && o.payment_ref !== null
      if (!processing || pollingSince === null) return false
      return Date.now() - pollingSince < ORDER_POLL_MAX_MS ? ORDER_POLL_MS : false
    },
  })
}

export function useOrders() {
  return useQuery({
    queryKey: queryKeys.orders,
    queryFn: ({ signal }) => api<OrderList>('/api/orders', { signal }),
  })
}
