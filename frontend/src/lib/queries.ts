import { queryOptions } from '@tanstack/react-query'

import { getCompany, getFiling, getMe, listCompanies, listFilings, listKeys } from '@/lib/api'

export const authMeOptions = queryOptions({
  queryKey: ['auth', 'me'],
  queryFn: getMe,
  // Session changes rarely; avoids refetching /auth/me on every navigation.
  staleTime: 60_000,
  retry: false,
})

export const companiesOptions = queryOptions({
  queryKey: ['companies'],
  queryFn: listCompanies,
})

export const companyOptions = (companyId: string) =>
  queryOptions({
    queryKey: ['companies', companyId],
    queryFn: () => getCompany(companyId),
  })

export const filingsOptions = queryOptions({
  queryKey: ['filings'],
  queryFn: listFilings,
})

export const filingOptions = (filingId: string) =>
  queryOptions({
    queryKey: ['filings', filingId],
    queryFn: () => getFiling(filingId),
  })

export const apiKeysOptions = queryOptions({
  queryKey: ['keys'],
  queryFn: listKeys,
})
