import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { PlusIcon } from 'lucide-react'

import { filingsOptions } from '@/lib/queries'
import { formatDateTime } from '@/lib/format'
import { EnvironmentBadge, StatusBadge } from '@/components/status-badges'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

export function FilingsPage() {
  const filings = useQuery(filingsOptions)

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Filings</h1>
          <p className="text-muted-foreground text-sm">
            CT600 submissions for your organisation.
          </p>
        </div>
        <Link to="/filings/new">
          <Button>
            <PlusIcon />
            New filing
          </Button>
        </Link>
      </div>

      {filings.isLoading ? (
        <div className="space-y-2">
          {Array.from({ length: 5 }).map((_, i) => (
            <Skeleton key={i} className="h-12 w-full" />
          ))}
        </div>
      ) : filings.data && filings.data.length > 0 ? (
        <div className="rounded-lg border bg-card shadow-sm">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Company</TableHead>
                <TableHead>Type</TableHead>
                <TableHead>Environment</TableHead>
                <TableHead>Status</TableHead>
                <TableHead>Created</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {filings.data.map((filing) => (
                <TableRow key={filing.filing_id}>
                  <TableCell>
                    <Link
                      to="/filings/$filingId"
                      params={{ filingId: filing.filing_id }}
                      className="font-medium underline-offset-4 hover:underline"
                    >
                      {filing.company_name}
                    </Link>
                  </TableCell>
                  <TableCell className="uppercase">{filing.filing_type}</TableCell>
                  <TableCell>
                    <EnvironmentBadge environment={filing.environment} />
                  </TableCell>
                  <TableCell>
                    <StatusBadge status={filing.status} />
                  </TableCell>
                  <TableCell className="text-muted-foreground">
                    {formatDateTime(filing.created_at)}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      ) : (
        <div className="flex flex-col items-center gap-3 rounded-lg border border-dashed py-16 text-center">
          <div>
            <p className="font-medium">No filings yet</p>
            <p className="text-muted-foreground text-sm">
              Create your first CT600 filing to see it here.
            </p>
          </div>
          <Link to="/filings/new">
            <Button variant="outline">
              <PlusIcon />
              Start a filing
            </Button>
          </Link>
        </div>
      )}
    </div>
  )
}
