import { lazy, Suspense } from 'react'

// Scalar's reference bundle is heavy; load it only when /docs is visited.
const LazyApiDocsPage = lazy(() => import('@/routes/api-docs'))

export function ApiDocsRoute() {
  return (
    <Suspense>
      <LazyApiDocsPage />
    </Suspense>
  )
}
