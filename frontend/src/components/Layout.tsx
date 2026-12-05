import { useState } from 'react'
import { Link, NavLink, Outlet, useNavigate } from 'react-router'
import { useAuth } from '../auth/authStore'
import { cartCount, useCart } from '../cart/cartStore'
import { cn } from '../lib/format'
import { CartIcon, UserIcon } from './icons'
import { SearchBox } from './SearchBox'

/** Placeholder wordmark: this is a demo, so no Eneba logo. */
export function Wordmark() {
  return (
    <Link to="/" className="flex shrink-0 items-center gap-2 text-xl font-black tracking-tight">
      <span className="grid h-8 w-8 place-items-center rounded-lg bg-cta text-base text-cta-ink">K</span>
      <span className="hidden sm:inline">keyforge</span>
    </Link>
  )
}

function AccountMenu() {
  const { user, signOut } = useAuth()
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)

  if (!user) {
    return (
      <Link to="/login" className="flex items-center gap-2 rounded-md px-3 py-2 text-sm font-semibold hover:bg-white/10">
        <UserIcon />
        <span className="hidden md:inline">Sign in</span>
      </Link>
    )
  }
  return (
    <div className="relative" onBlur={(e) => !e.currentTarget.contains(e.relatedTarget) && setOpen(false)}>
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        aria-expanded={open}
        className="flex items-center gap-2 rounded-md px-3 py-2 text-sm font-semibold hover:bg-white/10"
      >
        <UserIcon />
        <span className="hidden max-w-40 truncate md:inline">{user.email}</span>
      </button>
      {open && (
        <div className="absolute right-0 z-50 mt-1 w-48 overflow-hidden rounded-md border border-line bg-surface shadow-pop">
          <Link to="/orders" onClick={() => setOpen(false)} className="block px-4 py-2.5 text-sm hover:bg-surface-2">
            My orders
          </Link>
          <button
            type="button"
            onClick={() => {
              signOut()
              setOpen(false)
              navigate('/')
            }}
            className="block w-full px-4 py-2.5 text-left text-sm hover:bg-surface-2"
          >
            Sign out
          </button>
        </div>
      )}
    </div>
  )
}

function CartButton() {
  const count = useCart((s) => cartCount(s.items))
  return (
    <Link
      to="/cart"
      aria-label={`Cart, ${count} item${count === 1 ? '' : 's'}`}
      className="relative flex items-center gap-2 rounded-md px-3 py-2 text-sm font-semibold hover:bg-white/10"
    >
      <CartIcon />
      {count > 0 && (
        <span className="absolute -top-0.5 right-0.5 grid h-5 min-w-5 place-items-center rounded-full bg-cta px-1 text-[11px] font-bold text-cta-ink">
          {count}
        </span>
      )}
    </Link>
  )
}

const NAV = [
  { to: '/store', label: 'Store' },
  { to: '/store?type=game', label: 'Games' },
  { to: '/store?type=gift_card', label: 'Gift cards' },
  { to: '/store?type=dlc', label: 'DLC' },
  { to: '/store?sort=discount', label: 'Deals' },
]

function Header() {
  return (
    <header className="sticky top-0 z-40 bg-brand shadow-card">
      <div className="mx-auto flex max-w-7xl items-center gap-3 px-4 py-3 md:gap-6">
        <Wordmark />
        <SearchBox className="flex-1" />
        <nav className="flex items-center gap-1">
          <AccountMenu />
          <CartButton />
        </nav>
      </div>
      <div className="bg-surface/60">
        <nav className="mx-auto flex max-w-7xl gap-1 overflow-x-auto px-4 text-sm">
          {NAV.map((n) => (
            <NavLink
              key={n.label}
              to={n.to}
              end
              className={({ isActive }) =>
                cn(
                  'shrink-0 border-b-2 px-3 py-2 font-medium text-ink-muted hover:text-ink',
                  isActive && n.to === '/store' ? 'border-cta text-ink' : 'border-transparent',
                )
              }
            >
              {n.label}
            </NavLink>
          ))}
        </nav>
      </div>
    </header>
  )
}

function Footer() {
  return (
    <footer className="mt-16 border-t border-line bg-surface">
      <div className="mx-auto grid max-w-7xl gap-8 px-4 py-10 text-sm text-ink-muted sm:grid-cols-3">
        <div className="space-y-3">
          <Wordmark />
          <p>Digital game keys, gift cards and subscriptions, delivered instantly.</p>
        </div>
        <div>
          <p className="mb-2 font-semibold text-ink">Shop</p>
          <ul className="space-y-1.5">
            <li><Link to="/store?type=game" className="hover:text-ink">Games</Link></li>
            <li><Link to="/store?type=gift_card" className="hover:text-ink">Gift cards</Link></li>
            <li><Link to="/store?sort=discount" className="hover:text-ink">Deals</Link></li>
          </ul>
        </div>
        <div>
          <p className="mb-2 font-semibold text-ink">Account</p>
          <ul className="space-y-1.5">
            <li><Link to="/orders" className="hover:text-ink">My orders</Link></li>
            <li><Link to="/cart" className="hover:text-ink">Cart</Link></li>
          </ul>
        </div>
      </div>
      <p className="border-t border-line px-4 py-4 text-center text-xs text-ink-faint">
        Demo project for an internship assignment. Not affiliated with or endorsed by Eneba. No real payments or keys.
      </p>
    </footer>
  )
}

export function Layout() {
  return (
    <div className="flex min-h-screen flex-col">
      <Header />
      <main className="mx-auto w-full max-w-7xl flex-1 px-4 py-6">
        <Outlet />
      </main>
      <Footer />
    </div>
  )
}
