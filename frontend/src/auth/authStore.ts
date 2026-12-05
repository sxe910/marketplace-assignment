import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { User } from '../api/types'

interface AuthState {
  token: string | null
  user: User | null
  signIn: (token: string, user: User) => void
  signOut: () => void
}

/**
 * The JWT lives in localStorage and goes out in the Authorization header
 * (see api/client.ts). Plain bearer tokens avoid cross-site cookie and CSRF
 * issues between the Vercel and Render domains.
 */
export const useAuth = create<AuthState>()(
  persist(
    (set) => ({
      token: null,
      user: null,
      signIn: (token, user) => set({ token, user }),
      signOut: () => set({ token: null, user: null }),
    }),
    { name: 'kf-auth' },
  ),
)
