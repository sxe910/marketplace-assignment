import { useEffect } from 'react'
import { useHomepage } from '../../api/queries'
import { ErrorState } from '../../components/States'
import { BlockRenderer } from './blocks'

export function HomePage() {
  const { data, isPending, isError, error, refetch } = useHomepage()

  useEffect(() => {
    document.title = 'Keyforge — game keys marketplace (demo)'
  }, [])

  if (isPending) {
    return (
      <div className="space-y-10" aria-hidden>
        <div className="skeleton h-56 w-full md:h-72" />
        <div className="skeleton h-72 w-full" />
      </div>
    )
  }
  if (isError) return <ErrorState error={error} onRetry={() => refetch()} />
  // -my-8 cancels the layout's padding: the bands meet the header and footer.
  return (
    <div className="-my-8">
      <BlockRenderer blocks={data.blocks} />
    </div>
  )
}
