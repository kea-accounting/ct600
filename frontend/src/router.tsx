import type { QueryClient } from '@tanstack/react-query'
import { createRootRouteWithContext, createRoute, createRouter, redirect } from '@tanstack/react-router'

import { authMeOptions } from '@/lib/queries'
import { RootLayout, RootError } from '@/components/root-layout'
import { AuthedLayout } from '@/components/layout'
import { LoginPage } from '@/routes/login'
import { DashboardPage } from '@/routes/dashboard'
import { CompaniesPage } from '@/routes/companies'
import { CompanyDetailPage } from '@/routes/company-detail'
import { FilingsPage } from '@/routes/filings'
import { FilingDetailPage } from '@/routes/filing-detail'
import { NewFilingPage } from '@/routes/new-filing'
import { ApiKeysPage } from '@/routes/keys'

const rootRoute = createRootRouteWithContext<RouterContext>()({
  component: RootLayout,
  errorComponent: RootError,
})


const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/login',
  component: LoginPage,
  beforeLoad: async ({ context }) => {
    try {
      await context.queryClient.ensureQueryData(authMeOptions)
    } catch {
      return
    }
    throw redirect({ to: '/' })
  },
})

const authedRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: 'authed',
  component: AuthedLayout,
  beforeLoad: async ({ context }) => {
    try {
      await context.queryClient.ensureQueryData(authMeOptions)
    } catch {
      throw redirect({ to: '/login' })
    }
  },
})
const indexRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: '/',
  component: DashboardPage,
})

const companiesRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: '/companies',
  component: CompaniesPage,
})

export const companyDetailRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: '/companies/$companyId',
  component: CompanyDetailPage,
})

const filingsRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: '/filings',
  component: FilingsPage,
})

const newFilingRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: '/filings/new',
  validateSearch: (search: Record<string, unknown>): { companyId?: string } => ({
    companyId: typeof search.companyId === 'string' ? search.companyId : undefined,
  }),
  component: NewFilingPage,
})
export const filingDetailRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: '/filings/$filingId',
  component: FilingDetailPage,
})

const keysRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: '/settings/keys',
  component: ApiKeysPage,
})

const routeTree = rootRoute.addChildren([
  loginRoute,
  authedRoute.addChildren([
    indexRoute,
    companiesRoute,
    companyDetailRoute,
    filingsRoute,
    newFilingRoute,
    filingDetailRoute,
    keysRoute,
  ]),
])

interface RouterContext {
  queryClient: QueryClient
}

export function createAppRouter(context: RouterContext) {
  return createRouter({ routeTree, context, defaultPreload: 'intent' })
}

