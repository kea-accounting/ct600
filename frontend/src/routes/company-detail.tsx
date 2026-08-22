import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate, useParams } from '@tanstack/react-router'
import { Building2Icon, ChevronLeftIcon, PlusIcon, Trash2Icon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { deleteCompany } from '@/lib/api'
import { companiesOptions, companyOptions, filingsOptions } from '@/lib/queries'
import { formatDateTime } from '@/lib/format'
import { EnvironmentBadge, StatusBadge } from '@/components/status-badges'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Separator } from '@/components/ui/separator'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

export function CompanyDetailPage() {
  const { companyId } = useParams({ strict: false }) as { companyId: string }
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const company = useQuery(companyOptions(companyId))
  const filings = useQuery(filingsOptions)
  const [confirmOpen, setConfirmOpen] = useState(false)

  const companyFilings = filings.data?.filter((f) => f.company_number === company.data?.company_number)

  const deleteMutation = useMutation({
    mutationFn: () => deleteCompany(companyId),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: companiesOptions.queryKey })
      queryClient.invalidateQueries({ queryKey: filingsOptions.queryKey })
      toast.success('Company deleted')
      navigate({ to: '/companies' })
    },
    onError: (error: Error) => {
      toast.error('Could not delete company', { description: error.message })
    },
  })

  const address = company.data?.address
  const addressLines = address
    ? [address.line1, address.line2, address.line3, address.city, address.postal_code].filter(
        (line): line is string => Boolean(line),
      )
    : []

  return (
    <div className="space-y-6">
      <div className="flex items-center gap-2">
        <Link to="/companies">
          <Button variant="ghost" size="icon" aria-label="Back to companies">
            <ChevronLeftIcon />
          </Button>
        </Link>
        <div className="flex-1">
          {company.data ? (
            <>
              <h1 className="text-2xl font-semibold tracking-tight">
                {company.data.company_name}
              </h1>
              <p className="text-muted-foreground font-mono text-xs">
                {company.data.company_number}
                {company.data.utr ? ` · UTR ${company.data.utr}` : ''}
              </p>
            </>
          ) : (
            <Skeleton className="h-8 w-64" />
          )}
        </div>
        {company.data && (
          <div className="flex items-center gap-2">
            <Link to="/filings/new" search={{ companyId: company.data.id }}>
              <Button>
                <PlusIcon />
                New filing
              </Button>
            </Link>
            <Button
              variant="outline"
              onClick={() => setConfirmOpen(true)}
              aria-label="Delete company"
            >
              <Trash2Icon className="text-destructive" />
            </Button>
          </div>
        )}
      </div>

      <div className="grid gap-6 lg:grid-cols-[320px_1fr]">
        <Card className="h-fit">
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-base">
              <Building2Icon className="text-muted-foreground size-4" />
              Company details
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-4 text-sm">
            <div>
              <p className="text-muted-foreground text-xs">Registered address</p>
              {addressLines.length > 0 ? (
                <p>{addressLines.join(', ')}</p>
              ) : (
                <p className="text-muted-foreground">No address on record</p>
              )}
            </div>
            <Separator />
            <div>
              <p className="text-muted-foreground text-xs">Principal activities</p>
              <p>{company.data?.principal_activities ?? '—'}</p>
            </div>
            <Separator />
            <div>
              <p className="text-muted-foreground text-xs">Added</p>
              <p>
                {company.data
                  ? formatDateTime(company.data.created_at)
                  : '—'}
              </p>
            </div>
          </CardContent>
        </Card>

        <Card className="h-fit">
          <CardHeader>
            <CardTitle className="text-base">Filings</CardTitle>
          </CardHeader>
          <CardContent>
            {filings.isLoading ? (
              <Skeleton className="h-24 w-full" />
            ) : companyFilings && companyFilings.length > 0 ? (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Created</TableHead>
                    <TableHead>Type</TableHead>
                    <TableHead>Environment</TableHead>
                    <TableHead>Status</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {companyFilings.map((filing) => (
                    <TableRow key={filing.filing_id}>
                      <TableCell>
                        <Link
                          to="/filings/$filingId"
                          params={{ filingId: filing.filing_id }}
                          className="font-medium underline-offset-4 hover:underline"
                        >
                          {formatDateTime(filing.created_at)}
                        </Link>
                      </TableCell>
                      <TableCell className="uppercase">{filing.filing_type}</TableCell>
                      <TableCell>
                        <EnvironmentBadge environment={filing.environment} />
                      </TableCell>
                      <TableCell>
                        <StatusBadge status={filing.status} />
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            ) : (
              <p className="text-muted-foreground py-4 text-sm">
                No filings yet for this company.
              </p>
            )}
          </CardContent>
        </Card>
      </div>

      <AlertDialog open={confirmOpen} onOpenChange={setConfirmOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete this company?</AlertDialogTitle>
            <AlertDialogDescription>
              This permanently removes the company and its stored details from Kea. Existing filing
              records are unaffected. This cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              disabled={deleteMutation.isPending}
              onClick={() => deleteMutation.mutate()}
            >
              Delete
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
