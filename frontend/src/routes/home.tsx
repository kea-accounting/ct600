import { useQuery } from '@tanstack/react-query'
import { LoaderCircleIcon } from 'lucide-react'

import { authMeOptions } from '@/lib/queries'
import { AppShell } from '@/components/layout'
import { LandingPage } from '@/routes/landing'
import { DashboardPage } from '@/routes/dashboard'

/**
 * Public "/" route: authenticated visitors get the dashboard, everyone else
 * sees the marketing landing page.
 */
export function HomePage() {
  const me = useQuery(authMeOptions)

  if (me.isPending) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-muted/30">
        <LoaderCircleIcon className="text-muted-foreground size-6 animate-spin" />
      </div>
    )
  }
  if (me.data) {
    return (
      <AppShell>
        <DashboardPage />
      </AppShell>
    )
  }
  return <LandingPage />
}
