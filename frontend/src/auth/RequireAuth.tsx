import { Navigate, Outlet, useLocation } from 'react-router'
import { useAuth } from './authStore'

/** Only same-site paths, so ?next= can't send users to another origin. */
export function safeNext(next: string | null): string {
  return next && next.startsWith('/') && !next.startsWith('//') ? next : '/'
}

/** Wraps /checkout and /orders: signed-out users go to /login?next=… */
export function RequireAuth() {
  const token = useAuth((s) => s.token)
  const location = useLocation()
  if (!token) {
    const next = encodeURIComponent(location.pathname + location.search)
    return <Navigate to={`/login?next=${next}`} replace />
  }
  return <Outlet />
}
