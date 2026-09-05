import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate, useParams } from '@tanstack/react-router'
import {
  ChevronLeftIcon,
  CircleCheckIcon,
  CircleXIcon,
  PenLineIcon,
  Trash2Icon,
  AlertTriangleIcon,
  EyeIcon,
  PrinterIcon,
  LoaderCircleIcon,
} from 'lucide-react'
import { useState, useRef } from 'react'
import { toast } from 'sonner'

import { deleteFiling, getFilingView, saveFilingDraft } from '@/lib/api'
import { filingOptions } from '@/lib/queries'
import { NON_TERMINAL_STATUSES, EnvironmentBadge, StatusBadge } from '@/components/status-badges'
import { SandboxBanner } from '@/components/sandbox-banner'
import { formatDateTime } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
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
import type { GovTalkErrorItem, HMRCResponse } from '@/lib/types'

function decodeBase64(base64: string): string {
  const binary = atob(base64)
  const bytes = new Uint8Array(binary.length)
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i)
  return new TextDecoder().decode(bytes)
}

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
      NON_TERMINAL_STATUSES[query.state.data?.status ?? 'PENDING'] ? 5_000 : false,
  })

  const data = filing.data

  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const [confirmDelete, setConfirmDelete] = useState(false)

  const [previewUrl, setPreviewUrl] = useState<string | null>(null)
  const [previewHtml, setPreviewHtml] = useState<string | null>(null)
  const [previewOpen, setPreviewOpen] = useState(false)
  const previewFrameRef = useRef<HTMLIFrameElement | null>(null)

  const [publicAccountsOpen, setPublicAccountsOpen] = useState(false)
  const [includePL, setIncludePL] = useState(true)
  const [publicAccountsUrl, setPublicAccountsUrl] = useState<string | null>(null)
  const [publicAccountsHtml, setPublicAccountsHtml] = useState<string | null>(null)
  const publicAccountsFrameRef = useRef<HTMLIFrameElement | null>(null)

  const viewMutation = useMutation({
    mutationFn: () => getFilingView(filingId),
    onSuccess: (viewData) => {
      const doc = decodeBase64(viewData.ixbrl)
      let validXml = false
      try {
        const parsed = new DOMParser().parseFromString(doc, 'application/xml')
        validXml = parsed.getElementsByTagName('parsererror').length === 0
      } catch {
        validXml = false
      }
      setPreviewUrl((prev) => {
        if (prev) URL.revokeObjectURL(prev)
        return validXml
          ? URL.createObjectURL(new Blob([doc], { type: 'application/xhtml+xml' }))
          : null
      })
      setPreviewHtml(validXml ? null : doc)
      setPreviewOpen(true)
    },
    onError: (error: Error) => {
      toast.error('Failed to load filing preview', { description: error.message })
    },
  })

  const publicAccountsMutation = useMutation({
    mutationFn: (incPL: boolean) =>
      getFilingView(filingId, { type: 'accounts', includePL: incPL }),
    onSuccess: (viewData) => {
      const doc = decodeBase64(viewData.ixbrl)
      let validXml = false
      try {
        const parsed = new DOMParser().parseFromString(doc, 'application/xml')
        validXml = parsed.getElementsByTagName('parsererror').length === 0
      } catch {
        validXml = false
      }
      setPublicAccountsUrl((prev) => {
        if (prev) URL.revokeObjectURL(prev)
        return validXml
          ? URL.createObjectURL(new Blob([doc], { type: 'application/xhtml+xml' }))
          : null
      })
      setPublicAccountsHtml(validXml ? null : doc)
      setPublicAccountsOpen(true)
    },
    onError: (error: Error) => {
      toast.error('Failed to load public accounts', { description: error.message })
    },
  })

  const createDraftFromFailed = useMutation({
    mutationFn: async () => {
      if (!data?.submitted_data) {
        throw new Error('No submitted data available to copy')
      }
      const draftData = {
        ...data.submitted_data,
        environment: data.environment,
      }
      return saveFilingDraft(draftData)
    },
    onSuccess: (res) => {
      toast.success('New draft created with prefilled data')
      void navigate({ to: '/filings/new', search: { draft: res.filing_id } })
    },
    onError: (error: Error) => {
      toast.error('Could not create prefilled draft', { description: error.message })
    },
  })

  // Draft-only actions: resume the wizard or discard the saved progress.
  const deleteDraft = useMutation({
    mutationFn: () => deleteFiling(filingId),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['filings'] })
      toast.success('Draft deleted')
      void navigate({ to: '/filings' })
    },
    onError: (error: Error) => {
      setConfirmDelete(false)
      toast.error('Could not delete draft', { description: error.message })
    },
  })

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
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
        {data && (
          <div className="flex items-center gap-2">
            {data.status === 'ACCEPTED' && (
              <Button
                variant="outline"
                onClick={() => publicAccountsMutation.mutate(includePL)}
                disabled={publicAccountsMutation.isPending}
              >
                {publicAccountsMutation.isPending ? (
                  <LoaderCircleIcon className="animate-spin" />
                ) : (
                  <PrinterIcon />
                )}
                Public Accounts (Companies House)
              </Button>
            )}
            <Button
              variant="outline"
              onClick={() => viewMutation.mutate()}
              disabled={viewMutation.isPending}
            >
              {viewMutation.isPending ? (
                <LoaderCircleIcon className="animate-spin" />
              ) : (
                <EyeIcon />
              )}
              View / Print Preview
            </Button>
          </div>
        )}
      </div>

      {filing.isLoading ? (
        <Skeleton className="h-64 w-full" />
      ) : data ? (
        <>
          {data.environment === 'sandbox' && <SandboxBanner />}

          {(data.status === 'ACCEPTED' || data.status === 'REJECTED') && (
            <ResultPanel status={data.status} environment={data.environment} />
          )}
          {data.status === 'DRAFT' && (
            <div className="flex flex-col items-start justify-between gap-3 rounded-lg border border-violet-200 bg-violet-50 p-4 sm:flex-row sm:items-center">
              <div>
                <p className="text-sm font-medium text-violet-900">This filing is a draft</p>
                <p className="text-sm text-violet-700">
                  Resume it in the wizard to finish, or delete it to discard the saved progress.
                </p>
              </div>
              <div className="flex items-center gap-2">
                <Link to="/filings/new" search={{ draft: filingId }}>
                  <Button variant="outline" size="sm">
                    <PenLineIcon />
                    Edit draft
                  </Button>
                </Link>
                <Button variant="destructive" size="sm" onClick={() => setConfirmDelete(true)}>
                  <Trash2Icon />
                  Delete draft
                </Button>
              </div>
            </div>
          )}

          {(() => {
            const resp: HMRCResponse | undefined = data.hmrc_response
            const govTalkErrors: GovTalkErrorItem[] =
              resp?.gov_talk_details?.gov_talk_errors?.error ?? []
            const bodyErrors: GovTalkErrorItem[] =
              resp?.body?.error_response?.errors ?? []
            const allErrors = [...govTalkErrors, ...bodyErrors]

            return (
              <>
                {allErrors.length > 0 && (
                  <Card className="border-red-200 bg-red-50/20">
                    <CardHeader className="flex flex-row items-center justify-between gap-2 space-y-0 text-red-900 pb-3">
                      <div className="flex items-center gap-2">
                        <AlertTriangleIcon className="size-5 text-red-600" />
                        <CardTitle className="text-base font-semibold">
                          Submission Errors ({allErrors.length})
                        </CardTitle>
                      </div>
                      {data.status === 'REJECTED' && (
                        <Button
                          size="sm"
                          onClick={() => createDraftFromFailed.mutate()}
                          disabled={createDraftFromFailed.isPending}
                        >
                          {createDraftFromFailed.isPending ? (
                            <LoaderCircleIcon className="animate-spin" />
                          ) : (
                            <PenLineIcon />
                          )}
                          Correct and Resubmit
                        </Button>
                      )}
                    </CardHeader>
                    <CardContent className="p-0">
                      <Table>
                        <TableHeader className="bg-red-100/50">
                          <TableRow>
                            <TableHead className="w-24 font-semibold text-red-900">
                              Code
                            </TableHead>
                            <TableHead className="w-24 font-semibold text-red-900">
                              Type
                            </TableHead>
                            <TableHead className="font-semibold text-red-900">
                              Message / Description
                            </TableHead>
                            <TableHead className="font-semibold text-red-900">
                              Location / Box
                            </TableHead>
                          </TableRow>
                        </TableHeader>
                        <TableBody>
                          {allErrors.map((err, idx) => (
                            <TableRow key={idx} className="hover:bg-red-50/50">
                              <TableCell className="font-mono text-xs font-semibold text-red-800">
                                {err.number ?? '—'}
                              </TableCell>
                              <TableCell>
                                <Badge
                                  variant="outline"
                                  className={
                                    err.type === 'fatal'
                                      ? 'border-red-400 bg-red-100 text-red-800 text-[10px] uppercase'
                                      : 'border-amber-400 bg-amber-50 text-amber-900 text-[10px] uppercase'
                                  }
                                >
                                  {err.type ?? 'error'}
                                </Badge>
                              </TableCell>
                              <TableCell className="text-sm text-red-950 font-medium whitespace-normal break-words">
                                {err.message ?? '—'}
                              </TableCell>
                              <TableCell className="font-mono text-xs text-muted-foreground whitespace-normal break-all">
                                {err.location ?? '—'}
                              </TableCell>
                            </TableRow>
                          ))}
                        </TableBody>
                      </Table>
                    </CardContent>
                  </Card>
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
                      {resp?.header?.message_details?.poll_interval !== undefined && (
                        <div>
                          <p className="text-muted-foreground text-xs">Gateway poll interval</p>
                          <p>{resp.header.message_details.poll_interval}s</p>
                        </div>
                      )}
                    </CardContent>
                  </Card>
                </div>
              </>
            )
          })()}
        </>
      ) : (
        <div className="rounded-lg border border-dashed p-8 text-center">
          <p className="font-medium">Filing not found</p>
          <p className="text-muted-foreground text-sm">
            It may have been removed, or the link is incorrect.
          </p>
        </div>
      )}
      <Dialog open={publicAccountsOpen} onOpenChange={setPublicAccountsOpen}>
        <DialogContent className="flex h-[95vh] w-[96vw] max-w-[1600px] flex-col sm:max-w-[1600px]">
          <DialogHeader className="space-y-3">
            <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between pr-20">
              <div>
                <DialogTitle>Public Accounts for Companies House</DialogTitle>
                <DialogDescription>
                  Statutory accounts document suitable for submission to Companies House.
                </DialogDescription>
              </div>
              <div className="flex items-center gap-2 rounded-lg border bg-muted/40 p-1.5 text-xs font-medium">
                <span className="text-muted-foreground pl-1">Profit &amp; Loss:</span>
                <Button
                  size="sm"
                  variant={includePL ? 'default' : 'ghost'}
                  className="h-7 text-xs px-2.5"
                  onClick={() => {
                    setIncludePL(true)
                    publicAccountsMutation.mutate(true)
                  }}
                  disabled={publicAccountsMutation.isPending}
                >
                  Include
                </Button>
                <Button
                  size="sm"
                  variant={!includePL ? 'default' : 'ghost'}
                  className="h-7 text-xs px-2.5"
                  onClick={() => {
                    setIncludePL(false)
                    publicAccountsMutation.mutate(false)
                  }}
                  disabled={publicAccountsMutation.isPending}
                >
                  Exclude (Filleted)
                </Button>
              </div>
            </div>
            <Button
              variant="outline"
              size="sm"
              className="absolute top-4 right-12"
              onClick={() => {
                publicAccountsFrameRef.current?.contentWindow?.print()
              }}
            >
              <PrinterIcon />
              Print
            </Button>
          </DialogHeader>
          <div className="min-h-0 flex-1 overflow-hidden rounded-md border bg-white shadow-sm">
            {(publicAccountsUrl !== null || publicAccountsHtml !== null) && (
              <iframe
                ref={publicAccountsFrameRef}
                sandbox={
                  publicAccountsUrl !== null
                    ? 'allow-same-origin allow-modals allow-scripts'
                    : 'allow-modals'
                }
                src={publicAccountsUrl ?? undefined}
                srcDoc={publicAccountsHtml ?? undefined}
                className="h-full w-full border-0 bg-white"
              />
            )}
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={previewOpen} onOpenChange={setPreviewOpen}>
        <DialogContent className="flex h-[95vh] w-[96vw] max-w-[1600px] flex-col sm:max-w-[1600px]">
          <DialogHeader>
            <DialogTitle>Filing preview</DialogTitle>
            <DialogDescription>
              Generated iXBRL — preview of the filing. Use Print for a paper copy; the document carries its own A4 page breaks.
            </DialogDescription>
            <Button
              variant="outline"
              size="sm"
              className="absolute top-4 right-12"
              onClick={() => {
                previewFrameRef.current?.contentWindow?.print()
              }}
            >
              <PrinterIcon />
              Print
            </Button>
          </DialogHeader>
          <div className="min-h-0 flex-1 overflow-hidden rounded-md border bg-white shadow-sm">
            {(previewUrl !== null || previewHtml !== null) && (
              <iframe
                ref={previewFrameRef}
                sandbox={
                  previewUrl !== null
                    ? 'allow-same-origin allow-modals allow-scripts'
                    : 'allow-modals'
                }
                src={previewUrl ?? undefined}
                srcDoc={previewHtml ?? undefined}
                className="h-full w-full border-0 bg-white"
              />
            )}
          </div>
        </DialogContent>
      </Dialog>

      <AlertDialog open={confirmDelete} onOpenChange={setConfirmDelete}>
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
              disabled={deleteDraft.isPending}
              onClick={() => deleteDraft.mutate()}
            >
              Delete draft
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
