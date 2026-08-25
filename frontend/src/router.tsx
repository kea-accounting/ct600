import type { QueryClient } from '@tanstack/react-query'
import {
  createRootRouteWithContext,
  createRoute,
  createRouter,
  redirect,
} from '@tanstack/react-router'

import { authMeOptions } from '@/lib/queries'
import { RootLayout, RootError } from '@/components/root-layout'
import { AuthedLayout } from '@/components/layout'
import { LoginPage } from '@/routes/login'
import { CompaniesPage } from '@/routes/companies'
import { HomePage } from '@/routes/home'
import { CompanyDetailPage } from '@/routes/company-detail'
import { FilingsPage } from '@/routes/filings'
import { ApiDocsRoute } from '@/routes/api-docs-route'
import { McpDocsPage } from '@/routes/mcp-docs'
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
  getParentRoute: () => rootRoute,
  path: '/',
  component: HomePage,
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
  validateSearch: (search: Record<string, unknown>): { companyId?: string; draft?: string } => ({
    companyId: typeof search.companyId === 'string' ? search.companyId : undefined,
    draft: typeof search.draft === 'string' ? search.draft : undefined,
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

// Public API reference rendered by Scalar; the page module is code-split so the
// reference bundle only loads when this route is visited.
const docsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/docs',
  component: ApiDocsRoute,
})

// Public MCP setup guide, linked from the API reference header.
const mcpDocsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/docs/mcp',
  component: McpDocsPage,
})

const routeTree = rootRoute.addChildren([
  loginRoute,
  docsRoute,
  mcpDocsRoute,
  indexRoute,
  authedRoute.addChildren([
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
