import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  ArrowRightIcon,
  Building2Icon,
  CircleCheckIcon,
  CircleXIcon,
  KeyRoundIcon,
  LandmarkIcon,
  PlusIcon,
  ScrollTextIcon,
} from 'lucide-react'

import { apiKeysOptions, authMeOptions, companiesOptions, filingsOptions } from '@/lib/queries'
import { formatDateTime } from '@/lib/format'
import { EnvironmentBadge, StatusBadge } from '@/components/status-badges'
import { buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { Skeleton } from '@/components/ui/skeleton'

function StatCard({
  to,
  label,
  icon: Icon,
  children,
}: {
  to: string
  label: string
  icon: typeof Building2Icon
  children: React.ReactNode
}) {
  return (
    <Link
      to={to}
      className="group bg-card ring-border focus-visible:ring-ring relative flex flex-col gap-3 rounded-xl p-5 shadow-xs ring-1 transition-all outline-none hover:-translate-y-0.5 hover:shadow-md focus-visible:ring-2"
    >
      <div className="flex items-center justify-between">
        <span className="text-muted-foreground text-sm font-medium">{label}</span>
        <span className="bg-muted text-muted-foreground group-hover:text-foreground flex size-8 items-center justify-center rounded-lg transition-colors">
          <Icon className="size-4" />
        </span>
      </div>
      {children}
    </Link>
  )
}

export function DashboardPage() {
  const { data: me } = useQuery(authMeOptions)
  const companies = useQuery(companiesOptions)
  const filings = useQuery(filingsOptions)
  const keys = useQuery(apiKeysOptions)

  const allFilings = filings.data ?? []
  const recentFilings = [...allFilings]
    .sort((a, b) => b.updated_at.localeCompare(a.updated_at))
    .slice(0, 5)
  const accepted = allFilings.filter((f) => f.status === 'ACCEPTED').length
  const rejected = allFilings.filter((f) => f.status === 'REJECTED').length

  return (
    <div className="space-y-6">
      {/* Hero */}
      <section className="from-primary/95 via-primary to-primary/80 dark:from-primary dark:via-primary/90 dark:to-primary/70 relative overflow-hidden rounded-2xl bg-gradient-to-br px-6 py-8 text-white sm:px-8 sm:py-10">
        <LandmarkIcon className="absolute -right-6 -bottom-10 size-56 rotate-12 opacity-[0.07]" />
        <div className="relative max-w-2xl">
          <p className="text-sm/6 font-medium text-white/70">{me?.organization.name}</p>
          <h1 className="mt-1 text-3xl font-semibold tracking-tight sm:text-4xl">
            {me ? `Welcome back, ${me.user.first_name}` : 'Welcome back'}
          </h1>
          <p className="mt-2 text-sm/6 text-white/70 sm:text-base">
            Prepare, review and submit Company Tax Returns to HMRC — all in one place.
          </p>
          <div className="mt-6 flex flex-wrap items-center gap-3">
            <Link
              to="/filings/new"
              className={cn(
                buttonVariants({ size: 'lg' }),
                'bg-white text-primary hover:bg-white/90 dark:bg-white dark:text-primary',
              )}
            >
              <PlusIcon className="size-4" />
              New filing
            </Link>
            <Link
              to="/companies"
              className={cn(
                buttonVariants({ variant: 'ghost', size: 'lg' }),
                'border border-white/25 text-white hover:bg-white/10 hover:text-white',
              )}
            >
              Manage companies
            </Link>
          </div>
        </div>
      </section>

      {/* Stats */}
      <section className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard to="/companies" label="Companies" icon={Building2Icon}>
          <span className="text-3xl font-semibold tabular-nums">
            {companies.data ? companies.data.length : <Skeleton className="h-9 w-12" />}
          </span>
        </StatCard>
        <StatCard to="/filings" label="Total filings" icon={ScrollTextIcon}>
          <span className="text-3xl font-semibold tabular-nums">
            {filings.data ? allFilings.length : <Skeleton className="h-9 w-12" />}
          </span>
        </StatCard>
        <StatCard to="/filings" label="Accepted" icon={CircleCheckIcon}>
          <span className="text-3xl font-semibold tabular-nums text-emerald-600 dark:text-emerald-400">
            {filings.data ? accepted : <Skeleton className="h-9 w-12" />}
          </span>
        </StatCard>
        <StatCard to="/filings" label="Rejected" icon={CircleXIcon}>
          <span className="text-3xl font-semibold tabular-nums text-red-600 dark:text-red-400">
            {filings.data ? rejected : <Skeleton className="h-9 w-12" />}
          </span>
        </StatCard>
      </section>

      {/* Recent activity */}
      <section className="bg-card ring-border rounded-xl shadow-xs ring-1">
        <div className="border-border flex items-center justify-between border-b px-5 py-4">
          <div>
            <h2 className="font-semibold">Recent filings</h2>
            <p className="text-muted-foreground text-sm">The five most recently updated returns</p>
          </div>
          <Link
            to="/filings"
            className={cn(
              buttonVariants({ variant: 'ghost', size: 'sm' }),
              'text-muted-foreground',
            )}
          >
            View all
            <ArrowRightIcon className="size-4" />
          </Link>
        </div>

        {filings.isLoading ? (
          <div className="space-y-3 p-5">
            {Array.from({ length: 3 }).map((_, i) => (
              <Skeleton key={i} className="h-12 w-full" />
            ))}
          </div>
        ) : recentFilings.length > 0 ? (
          <ul className="divide-border divide-y">
            {recentFilings.map((filing) => (
              <li key={filing.filing_id}>
                <Link
                  to="/filings/$filingId"
                  params={{ filingId: filing.filing_id }}
                  className="hover:bg-accent/50 flex flex-wrap items-center justify-between gap-3 px-5 py-3.5 transition-colors"
                >
                  <div className="min-w-0">
                    <p className="truncate text-sm font-medium">{filing.company_name}</p>
                    <p className="text-muted-foreground mt-0.5 text-xs">
                      CT600 · updated {formatDateTime(filing.updated_at)}
                    </p>
                  </div>
                  <div className="flex shrink-0 items-center gap-2">
                    <EnvironmentBadge environment={filing.environment} />
                    <StatusBadge status={filing.status} />
                  </div>
                </Link>
              </li>
            ))}
          </ul>
        ) : (
          <div className="flex flex-col items-center gap-2 px-5 py-12 text-center">
            <Link to="/filings/new" className={cn(buttonVariants({ size: 'sm' }), 'mt-2')}>
              <PlusIcon className="size-4" />
              New filing
            </Link>
          </div>
        )}
      </section>

      {/* API access strip */}
      <section className="ring-border flex flex-wrap items-center justify-between gap-4 rounded-xl bg-card px-5 py-4 shadow-xs ring-1">
        <div className="flex items-center gap-3">
          <span className="bg-muted text-muted-foreground flex size-9 items-center justify-center rounded-lg">
            <KeyRoundIcon className="size-4" />
          </span>
          <div>
            <p className="text-sm font-medium">API access</p>
            <p className="text-muted-foreground text-sm">
              {keys.data
                ? `${keys.data.length} key${keys.data.length === 1 ? '' : 's'} active`
                : 'Automate filings over the REST API'}
            </p>
          </div>
        </div>
        <Link to="/settings/keys" className={buttonVariants({ variant: 'outline', size: 'sm' })}>
          Manage API keys
        </Link>
      </section>
    </div>
  )
}
