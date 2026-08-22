import { useQuery } from '@tanstack/react-query'
import { Link, useParams } from '@tanstack/react-router'
import { ChevronLeftIcon, CircleCheckIcon, CircleXIcon } from 'lucide-react'

import { filingOptions } from '@/lib/queries'
import { NON_TERMINAL_STATUSES, EnvironmentBadge, StatusBadge } from '@/components/status-badges'
import { SandboxBanner } from '@/components/sandbox-banner'
import { formatDateTime } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Separator } from '@/components/ui/separator'
import { Skeleton } from '@/components/ui/skeleton'

function ResultPanel({ status, environment }: { status: string; environment: string }) {
  const accepted = status === 'ACCEPTED'
  return (
    <div
      className={
        accepted
          ? 'flex items-start gap-3 rounded-lg border border-emerald-300 bg-emerald-50 p-4 text-emerald-900'
          : 'flex items-start gap-3 rounded-lg border border-red-300 bg-red-50 p-4 text-red-900'
      }
    >
      {accepted ? (
        <CircleCheckIcon className="mt-0.5 size-5 shrink-0" />
      ) : (
        <CircleXIcon className="mt-0.5 size-5 shrink-0" />
      )}
      <div>
        <p className="font-semibold">
          {accepted ? 'Filing accepted by HMRC' : 'Filing rejected by HMRC'}
        </p>
        <p className="text-sm">
          {accepted
            ? environment === 'sandbox'
              ? 'This acceptance came from the HMRC sandbox — no real submission took place.'
              : 'The CT600 was transmitted and acknowledged. Keep the correlation id for your records.'
            : environment === 'sandbox'
              ? 'The sandbox rejected this return. Check the HMRC status below and correct the return.'
              : 'HMRC rejected this return. Review the HMRC status below and correct the return.'}
        </p>
      </div>
    </div>
  )
}

export function FilingDetailPage() {
  const { filingId } = useParams({ strict: false }) as { filingId: string }

  const filing = useQuery({
    ...filingOptions(filingId),
    refetchInterval: (query) =>
      NON_TERMINAL_STATUSES.has(query.state.data?.status ?? 'PENDING') ? 5_000 : false,
  })

  const data = filing.data

  return (
    <div className="space-y-6">
      <div className="flex items-center gap-2">
        <Link to="/filings">
          <Button variant="ghost" size="icon" aria-label="Back to filings">
            <ChevronLeftIcon />
          </Button>
        </Link>
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Filing detail</h1>
          <p className="text-muted-foreground font-mono text-xs">{filingId}</p>
        </div>
      </div>

      {filing.isLoading ? (
        <Skeleton className="h-64 w-full" />
      ) : data ? (
        <>
          {data.environment === 'sandbox' && <SandboxBanner />}

          {(data.status === 'ACCEPTED' || data.status === 'REJECTED') && (
            <ResultPanel status={data.status} environment={data.environment} />
          )}

          <div className="grid gap-6 lg:grid-cols-2">
            <Card className="h-fit">
              <CardHeader>
                <CardTitle className="text-base">Submission</CardTitle>
              </CardHeader>
              <CardContent className="space-y-4 text-sm">
                <div className="flex items-center justify-between">
                  <span className="text-muted-foreground">Status</span>
                  <StatusBadge status={data.status} />
                </div>
                <div className="flex items-center justify-between">
                  <span className="text-muted-foreground">Environment</span>
                  <EnvironmentBadge environment={data.environment} />
                </div>
                <div className="flex items-center justify-between">
                  <span className="text-muted-foreground">Filing type</span>
                  <span className="uppercase">{data.filing_type}</span>
                </div>
                <Separator />
                <div>
                  <p className="text-muted-foreground text-xs">Created</p>
                  <p>{formatDateTime(data.created_at)}</p>
                </div>
                <div>
                  <p className="text-muted-foreground text-xs">Last updated</p>
                  <p>{formatDateTime(data.updated_at)}</p>
                </div>
              </CardContent>
            </Card>

            <Card className="h-fit">
              <CardHeader>
                <CardTitle className="text-base">Company &amp; HMRC</CardTitle>
              </CardHeader>
              <CardContent className="space-y-4 text-sm">
                <div>
                  <p className="text-muted-foreground text-xs">Company</p>
                  <p className="font-medium">{data.company_name}</p>
                  <p className="text-muted-foreground font-mono text-xs">
                    {data.company_number}
                  </p>
                </div>
                <Separator />
                <div>
                  <p className="text-muted-foreground text-xs">HMRC status</p>
                  <p>{data.hmrc_status ?? '—'}</p>
                </div>
                <div>
                  <p className="text-muted-foreground text-xs">HMRC correlation id</p>
                  <p className="font-mono text-xs break-all">
                    {data.hmrc_correlation_id ?? '—'}
                  </p>
                </div>
              </CardContent>
            </Card>
          </div>
        </>
      ) : (
        <div className="rounded-lg border border-dashed p-8 text-center">
          <p className="font-medium">Filing not found</p>
          <p className="text-muted-foreground text-sm">
            It may have been removed, or the link is incorrect.
          </p>
        </div>
      )}
    </div>
  )
}
