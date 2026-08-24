import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { PenLineIcon, PlusIcon, Trash2Icon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { deleteFiling } from '@/lib/api'
import { filingsOptions } from '@/lib/queries'
import { formatDateTime } from '@/lib/format'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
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
  const queryClient = useQueryClient()
  const [pendingDelete, setPendingDelete] = useState<string | null>(null)

  const deleteMutation = useMutation({
    mutationFn: deleteFiling,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: filingsOptions.queryKey })
      setPendingDelete(null)
      toast.success('Draft deleted')
    },
    onError: (error: Error) => {
      setPendingDelete(null)
      toast.error('Could not delete draft', { description: error.message })
    },
  })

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
                <TableHead className="w-12" />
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
                  <TableCell>
                    {filing.status === 'DRAFT' && (
                      <div className="flex items-center gap-1">
                        <Link to="/filings/new" search={{ draft: filing.filing_id }}>
                          <Button
                            variant="ghost"
                            size="icon"
                            aria-label={`Resume draft for ${filing.company_name}`}
                          >
                            <PenLineIcon className="text-muted-foreground" />
                          </Button>
                        </Link>
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label={`Delete draft for ${filing.company_name}`}
                          onClick={() => setPendingDelete(filing.filing_id)}
                        >
                          <Trash2Icon className="text-muted-foreground" />
                        </Button>
                      </div>
                    )}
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
      <AlertDialog
        open={pendingDelete !== null}
        onOpenChange={(open) => {
          if (!open) setPendingDelete(null)
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete draft?</AlertDialogTitle>
            <AlertDialogDescription>
              The saved progress for this filing will be permanently removed. This cannot be
              undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <Button
              variant="destructive"
              disabled={deleteMutation.isPending}
              onClick={() => pendingDelete !== null && deleteMutation.mutate(pendingDelete)}
            >
              Delete draft
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
