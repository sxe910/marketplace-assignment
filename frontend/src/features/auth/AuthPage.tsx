import { useEffect, useState, type FormEvent } from 'react'
import { Link, Navigate, useNavigate, useSearchParams } from 'react-router'
import { ApiError } from '../../api/client'
import { useLogin, useRegister } from '../../api/queries'
import { useAuth } from '../../auth/authStore'
import { safeNext } from '../../auth/RequireAuth'
import { Alert, errorMessage } from '../../components/States'

const MIN_PASSWORD = 8

export function AuthPage({ mode }: { mode: 'login' | 'register' }) {
  const [params] = useSearchParams()
  const next = safeNext(params.get('next'))
  const navigate = useNavigate()
  const { token, signIn } = useAuth()
  const login = useLogin()
  const register = useRegister()
  const mutation = mode === 'login' ? login : register

  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [localError, setLocalError] = useState<string | null>(null)

  useEffect(() => {
    document.title = `${mode === 'login' ? 'Sign in' : 'Create account'} — Keyforge`
  }, [mode])

  if (token) return <Navigate to={next} replace />

  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    setLocalError(null)
    if (mode === 'register' && password.length < MIN_PASSWORD) {
      setLocalError(`Password must be at least ${MIN_PASSWORD} characters.`)
      return
    }
    mutation.mutate(
      { email: email.trim(), password },
      {
        onSuccess: (res) => {
          signIn(res.token, res.user)
          navigate(next, { replace: true })
        },
      },
    )
  }

  // Deliberately vague: never say whether the email or the password was the
  // wrong part, or that an account exists (see the backend's auth errors).
  const serverError = mutation.error
    ? mutation.error instanceof ApiError && mutation.error.status === 401
      ? 'Invalid email or password.'
      : mutation.error instanceof ApiError && mutation.error.status === 429
        ? 'Too many attempts. Wait a few minutes and try again.'
        : errorMessage(mutation.error)
    : null

  const otherLink = `${mode === 'login' ? '/register' : '/login'}${params.get('next') ? `?next=${encodeURIComponent(next)}` : ''}`

  return (
    <div className="mx-auto max-w-md py-8">
      <div className="card p-6 md:p-8">
        <h1 className="text-2xl font-extrabold">{mode === 'login' ? 'Sign in' : 'Create an account'}</h1>
        <p className="mt-1 text-sm text-ink-muted">
          {params.get('next')?.startsWith('/checkout')
            ? 'Sign in to finish your purchase. Your cart is saved.'
            : 'Your keys and order history live in your account.'}
        </p>

        <form className="mt-6 space-y-4" onSubmit={onSubmit} noValidate>
          {(localError || serverError) && <Alert>{localError ?? serverError}</Alert>}
          <div>
            <label htmlFor="email" className="label">
              Email
            </label>
            <input
              id="email"
              type="email"
              autoComplete="email"
              required
              className="input"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </div>
          <div>
            <label htmlFor="password" className="label">
              Password
            </label>
            <input
              id="password"
              type="password"
              autoComplete={mode === 'login' ? 'current-password' : 'new-password'}
              required
              minLength={mode === 'register' ? MIN_PASSWORD : undefined}
              className="input"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
            {mode === 'register' && <p className="mt-1 text-xs text-ink-faint">At least {MIN_PASSWORD} characters.</p>}
          </div>
          <button type="submit" className="btn-cta w-full" disabled={mutation.isPending || !email || !password}>
            {mutation.isPending ? 'Please wait…' : mode === 'login' ? 'Sign in' : 'Create account'}
          </button>
        </form>

        <p className="mt-6 text-center text-sm text-ink-muted">
          {mode === 'login' ? 'New here? ' : 'Already have an account? '}
          <Link to={otherLink} className="font-semibold text-brand-soft hover:underline">
            {mode === 'login' ? 'Create an account' : 'Sign in'}
          </Link>
        </p>
      </div>
    </div>
  )
}
