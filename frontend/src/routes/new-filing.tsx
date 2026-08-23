import { useMutation, useQuery } from '@tanstack/react-query'
import { useNavigate, useSearch } from '@tanstack/react-router'
import {
  ChevronLeftIcon,
  ChevronRightIcon,
  EyeIcon,
  LoaderCircleIcon,
  SendIcon,
  ShieldAlertIcon,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import { toast } from 'sonner'

import { listCompanies, prefillCompany, previewFiling, submitFiling } from '@/lib/api'
import { buildFraudHeaders } from '@/lib/fraud-headers'
import { balanceSheetFields, declarantStatuses, profitAndLossFields } from '@/lib/financials'
import type {
  BalanceSheet,
  Environment,
  Financials,
  PriorYear,
  ProfitAndLoss,
  WebCT600Request,
} from '@/lib/types'
import { SandboxBanner } from '@/components/sandbox-banner'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Separator } from '@/components/ui/separator'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { cn } from '@/lib/utils'

const steps = ['Company', 'Financials', 'Review & submit'] as const
const prefillPLKeys = [
  'turnover',
  'staff_costs',
  'other_operating_expenses',
  'other_income',
  'tax_charge',
] as const
const prefillBSKeys = [
  'fixed_assets',
  'current_assets',
  'creditors_within_one_year',
  'creditors_after_one_year',
  'share_capital',
  'members_capital',
  'profit_and_loss_account',
] as const

function toNumber(value: string): number | undefined {
  const trimmed = value.trim()
  if (trimmed === '') return undefined
  const parsed = Number(trimmed)
  return Number.isFinite(parsed) ? parsed : undefined
}

function decodeBase64(base64: string): string {
  const binary = atob(base64)
  const bytes = new Uint8Array(binary.length)
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i)
  return new TextDecoder().decode(bytes)
}

function applyPriorYearPrefill(
  existing: Record<string, string>,
  priorYear: PriorYear | undefined,
  keys: readonly string[],
): Record<string, string> {
  if (!priorYear) return existing
  const source = priorYear as Record<string, number | null | undefined>
  const next = { ...existing }
  for (const key of keys) {
    if ((next[key] ?? '').trim() !== '') continue
    const value = source[key]
    if (value == null) continue
    next[key] = String(value)
  }
  return next
}

function FieldGrid({
  fields,
  values,
  onChange,
}: {
  fields: { key: string; label: string; hint?: string }[]
  values: Record<string, string>
  onChange: (key: string, value: string) => void
}) {
  return (
    <div className="grid gap-4 sm:grid-cols-2">
      {fields.map((field) => (
        <div key={field.key} className="grid gap-1.5">
          <Label htmlFor={field.key}>{field.label}</Label>
          <Input
            id={field.key}
            type="number"
            step="0.01"
            inputMode="decimal"
            value={values[field.key] ?? ''}
            onChange={(e) => onChange(field.key, e.target.value)}
          />
          {field.hint && <p className="text-muted-foreground text-xs">{field.hint}</p>}
        </div>
      ))}
    </div>
  )
}

export function NewFilingPage() {
  const navigate = useNavigate()
  const preselected = useSearch({ strict: false }) as { companyId?: string }

  const companies = useQuery({ queryKey: ['companies'], queryFn: listCompanies })

  const [step, setStep] = useState(0)

  // Step 1 — company
  const [companyId, setCompanyId] = useState(preselected.companyId ?? '')
  const [utr, setUtr] = useState('')
  const [periodStart, setPeriodStart] = useState('')
  const [periodEnd, setPeriodEnd] = useState('')

  // Step 2 — financials (kept as raw strings; empty = omitted)
  const [plValues, setPlValues] = useState<Record<string, string>>({})
  const [bsValues, setBsValues] = useState<Record<string, string>>({})
  const [averageEmployees, setAverageEmployees] = useState('')

  // Step 3 — review & submit
  const [environment, setEnvironment] = useState<Environment>('sandbox')
  const [liveConfirmed, setLiveConfirmed] = useState(false)
  const [liveDialogOpen, setLiveDialogOpen] = useState(false)
  const [liveTyped, setLiveTyped] = useState('')
  const [gatewayId, setGatewayId] = useState('')
  const [gatewayPassword, setGatewayPassword] = useState('')
  const [authCode, setAuthCode] = useState('')
  const [declarantName, setDeclarantName] = useState('')
  const [declarantStatus, setDeclarantStatus] = useState('')

  // Preview
  const [previewHtml, setPreviewHtml] = useState<string | null>(null)
  const [previewOpen, setPreviewOpen] = useState(false)

  const selectedCompany = companies.data?.find((c) => c.id === companyId)
  const [prefillAppliedForCompany, setPrefillAppliedForCompany] = useState<string | null>(null)

  const prefill = useQuery({
    queryKey: ['company-prefill', selectedCompany?.company_number],
    queryFn: async () => {
      const companyNumber = selectedCompany!.company_number
      console.info(`[prefill] fetching Companies House data for ${companyNumber}`)
      try {
        const data = await prefillCompany(companyNumber)
        console.info(
          '[prefill] response',
          JSON.stringify({
            company_name: data.company_name,
            has_address: data.address != null,
            principal_activities: data.principal_activities ?? null,
            period: data.period ?? null,
            prior_year: data.prior_year ?? null,
          }),
        )
        return data
      } catch (error) {
        console.error('[prefill] request failed', error)
        throw error
      }
    },
    enabled: Boolean(selectedCompany?.company_number),
    staleTime: 5 * 60 * 1000,
    retry: 1,
  })

  // UTR is prefilled from the company record: if the user hasn't typed
  // anything, fall back to the company's UTR (covers the ?companyId= deep
  // link once the companies list loads).
  const displayUtr = utr.trim() !== '' ? utr : (selectedCompany?.utr ?? '')

  const handleCompanyChange = (id: string) => {
    setCompanyId(id)
    // Drop any manual override so the newly selected company's UTR prefill wins.
    setUtr('')
  }

  useEffect(() => {
    const companyNumber = selectedCompany?.company_number
    if (!companyNumber) {
      console.info('[prefill] apply skipped: no company selected')
      return
    }
    if (!prefill.data) {
      console.info(
        `[prefill] apply skipped for ${companyNumber}: no data yet (fetching=${prefill.isFetching}, error=${prefill.error ? String(prefill.error) : 'none'})`,
      )
      return
    }
    if (prefillAppliedForCompany === companyNumber) {
      console.info(`[prefill] apply skipped for ${companyNumber}: already applied`)
      return
    }

    const periodApplied =
      periodStart === '' &&
      periodEnd === '' &&
      Boolean(prefill.data.period?.start) &&
      Boolean(prefill.data.period?.end)
    if (periodApplied) {
      setPeriodStart(prefill.data.period!.start)
      setPeriodEnd(prefill.data.period!.end)
    }

    const plPrefilled = applyPriorYearPrefill(plValues, prefill.data.prior_year, prefillPLKeys)
    const bsPrefilled = applyPriorYearPrefill(bsValues, prefill.data.prior_year, prefillBSKeys)
    console.info(
      `[prefill] applying for ${companyNumber}`,
      JSON.stringify({
        period_applied: periodApplied,
        period: prefill.data.period ?? null,
        prior_year: prefill.data.prior_year ?? null,
        pl_fields_filled: Object.keys(plPrefilled).filter(
          (k) => plPrefilled[k]?.trim() !== '' && !(plValues[k]?.trim()),
        ),
        bs_fields_filled: Object.keys(bsPrefilled).filter(
          (k) => bsPrefilled[k]?.trim() !== '' && !(bsValues[k]?.trim()),
        ),
      }),
    )
    setPlValues(plPrefilled)
    setBsValues(bsPrefilled)
    setPrefillAppliedForCompany(companyNumber)
  }, [periodEnd, periodStart, plValues, bsValues, prefill.data, prefill.isFetching, prefill.error, prefillAppliedForCompany, selectedCompany?.company_number])

  const handleEnvironmentChange = (value: Environment) => {
    setEnvironment(value)
    if (value === 'sandbox') {
      setLiveConfirmed(false)
      setLiveTyped('')
    }
  }

  const buildRequest = (): WebCT600Request => {
    if (!selectedCompany) throw new Error('No company selected')

    const pl: ProfitAndLoss = {}
    for (const field of profitAndLossFields) {
      const value = toNumber(plValues[field.key] ?? '')
      if (value !== undefined) (pl as Record<string, number>)[field.key] = value
    }
    const bs: BalanceSheet = {}
    for (const field of balanceSheetFields) {
      const value = toNumber(bsValues[field.key] ?? '')
      if (value !== undefined) (bs as Record<string, number>)[field.key] = value
    }
    const financials: Financials = {}
    if (Object.keys(pl).length > 0) financials.profit_and_loss = pl
    if (Object.keys(bs).length > 0) financials.balance_sheet = bs
    const employees = toNumber(averageEmployees)
    if (employees !== undefined) financials.average_employees = Math.round(employees)

    return {
      company_id: companyId,
      company_number: selectedCompany.company_number,
      utr: displayUtr,
      period: { start: periodStart, end: periodEnd },
      credentials: {
        government_gateway_id: gatewayId,
        government_gateway_password: gatewayPassword,
        ...(authCode.trim() ? { company_auth_code: authCode.trim() } : {}),
      },
      ...(declarantName.trim() && declarantStatus
        ? { declarant: { name: declarantName.trim(), status: declarantStatus } }
        : {}),
      financials,
      environment,
      ...(environment === 'live' ? ({ confirmation: 'FILE_LIVE' } as const) : {}),
    }
  }

  const previewMutation = useMutation({
    mutationFn: previewFiling,
    onSuccess: (data) => {
      setPreviewHtml(decodeBase64(data.ixbrl))
      setPreviewOpen(true)
    },
    onError: (error: Error) => {
      toast.error('Preview failed', { description: error.message })
    },
  })

  const submitMutation = useMutation({
    mutationFn: (vars: {
      request: WebCT600Request
      idempotencyKey: string
      fraudHeaders: Record<string, string>
    }) => submitFiling(vars.request, { idempotencyKey: vars.idempotencyKey, fraudHeaders: vars.fraudHeaders }),
    onSuccess: (data) => {
      toast.success('Filing submitted')
      navigate({ to: '/filings/$filingId', params: { filingId: data.filing_id } })
    },
    onError: (error: Error) => {
      toast.error('Submission failed', { description: error.message })
    },
  })

  const handlePreview = () => {
    try {
      previewMutation.mutate({ ...buildRequest(), dry_run: true })
    } catch (error) {
      toast.error('Preview failed', {
        description: error instanceof Error ? error.message : 'Invalid filing data',
      })
    }
  }

  const submitWithHeaders = async () => {
    let request: WebCT600Request
    try {
      request = buildRequest()
    } catch (error) {
      toast.error('Submission failed', {
        description: error instanceof Error ? error.message : 'Invalid filing data',
      })
      return
    }

    // Fresh Idempotency-Key per attempt; fraud headers captured at submit time.
    const fraudHeaders = await buildFraudHeaders()
    submitMutation.mutate({
      request,
      idempotencyKey: crypto.randomUUID(),
      fraudHeaders,
    })
  }

  const handleSubmit = () => {
    if (environment === 'live' && !liveConfirmed) {
      setLiveDialogOpen(true)
      return
    }
    void submitWithHeaders()
  }

  const companyStepValid =
    companyId !== '' &&
    displayUtr.trim().length === 10 &&
    periodStart !== '' &&
    periodEnd !== '' &&
    periodEnd > periodStart

  const credentialsReady = gatewayId.trim() !== '' && gatewayPassword !== ''

  const stepContent = step === 0 ? (
    <Card>
      <CardHeader>
        <CardTitle>Company &amp; accounting period</CardTitle>
        <CardDescription>
          Choose the company to file for and the accounting period this return covers.
        </CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4 sm:grid-cols-2">
        <div className="grid gap-1.5 sm:col-span-2">
          <Label>Company</Label>
          <Select
            value={companyId}
            onValueChange={(v) => v !== null && handleCompanyChange(v)}
            items={(companies.data ?? []).map((company) => ({
              value: company.id,
              label: `${company.company_name} (${company.company_number})`,
            }))}
          >
            <SelectTrigger className="w-full">
              <SelectValue placeholder="Select a company" />
            </SelectTrigger>
            <SelectContent>
              {(companies.data ?? []).map((company) => (
                <SelectItem key={company.id} value={company.id}>
                  {company.company_name} ({company.company_number})
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="wizard-utr">UTR</Label>
          <Input
            id="wizard-utr"
            inputMode="numeric"
            maxLength={10}
            placeholder="10-digit UTR"
            value={displayUtr}
            onChange={(e) => setUtr(e.target.value.replace(/\D/g, ''))}
          />
          <p className="text-muted-foreground text-xs">
            Prefilled from the company record — confirm it is correct.
          </p>
        </div>
        <div className="grid grid-cols-2 gap-3">
          <div className="grid gap-1.5">
            <Label htmlFor="period-start">Period start</Label>
            <Input
              id="period-start"
              type="date"
              value={periodStart}
              onChange={(e) => setPeriodStart(e.target.value)}
            />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="period-end">Period end</Label>
            <Input
              id="period-end"
              type="date"
              value={periodEnd}
              onChange={(e) => setPeriodEnd(e.target.value)}
            />
          </div>
        </div>
        {selectedCompany?.company_number && (
          <p className="text-muted-foreground text-xs sm:col-span-2">
            {prefill.isFetching
              ? 'Loading Companies House prefill data…'
              : prefill.isError
                ? 'Could not load optional Companies House prefill data.'
                : prefill.data?.prior_year || prefill.data?.period
                  ? 'Companies House prefill applied where available.'
                  : ''}
          </p>
        )}
      </CardContent>
    </Card>
  ) : step === 1 ? (
    <div className="space-y-6">
      <Card>
        <CardHeader>
          <CardTitle>Profit &amp; loss</CardTitle>
          <CardDescription>All figures are optional; leave blank if not applicable.</CardDescription>
        </CardHeader>
        <CardContent>
          <FieldGrid
            fields={profitAndLossFields}
            values={plValues}
            onChange={(key, value) => setPlValues((prev) => ({ ...prev, [key]: value }))}
          />
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>Balance sheet</CardTitle>
        </CardHeader>
        <CardContent>
          <FieldGrid
            fields={balanceSheetFields}
            values={bsValues}
            onChange={(key, value) => setBsValues((prev) => ({ ...prev, [key]: value }))}
          />
          <Separator className="my-4" />
          <div className="grid gap-1.5 sm:max-w-xs">
            <Label htmlFor="avg-employees">Average number of employees (optional)</Label>
            <Input
              id="avg-employees"
              type="number"
              step="1"
              inputMode="numeric"
              value={averageEmployees}
              onChange={(e) => setAverageEmployees(e.target.value)}
            />
          </div>
        </CardContent>
      </Card>
    </div>
  ) : (
    <div className="space-y-6">

      <Card className={cn(environment === 'live' && 'border-destructive/60')}>
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            Environment
            {environment === 'live' && (
              <ShieldAlertIcon className="text-destructive size-4" />
            )}
          </CardTitle>
          <CardDescription>
            Sandbox sends a test return that HMRC will not process. Live files for real.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-3">
          <Select
            value={environment}
            onValueChange={(v) => v !== null && handleEnvironmentChange(v as Environment)}
            items={[
              { value: 'sandbox', label: 'Sandbox (test)' },
              { value: 'live', label: 'Live (real submission)' },
            ]}
          >
            <SelectTrigger className="w-full sm:w-56">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="sandbox">Sandbox (test)</SelectItem>
              <SelectItem value="live">Live (real submission)</SelectItem>
            </SelectContent>
          </Select>
          {environment === 'live' && (
            <div className="rounded-md border border-destructive/40 bg-destructive/5 p-3 text-sm">
              <p className="font-medium text-destructive">You are about to file for real.</p>
              <p className="text-muted-foreground mt-1 text-xs">
                Selecting Live means this return is sent to HMRC as a genuine Company Tax Return.
                You will be asked to type <span className="font-mono">FILE_LIVE</span> before
                submitting.
              </p>
              {liveConfirmed && (
                <p className="mt-2 text-xs font-medium text-emerald-700">
                  Live submission confirmed.
                </p>
              )}
            </div>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Government Gateway credentials</CardTitle>
          <CardDescription>
            Used only to transmit this return. Kea never stores these credentials.
          </CardDescription>
        </CardHeader>
        <CardContent className="grid gap-4 sm:grid-cols-2">
          <div className="grid gap-1.5">
            <Label htmlFor="gw-id">Government Gateway ID</Label>
            <Input
              id="gw-id"
              autoComplete="off"
              value={gatewayId}
              onChange={(e) => setGatewayId(e.target.value)}
            />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="gw-password">Password</Label>
            <Input
              id="gw-password"
              type="password"
              autoComplete="new-password"
              value={gatewayPassword}
              onChange={(e) => setGatewayPassword(e.target.value)}
            />
          </div>
          <div className="grid gap-1.5 sm:col-span-2">
            <Label htmlFor="auth-code">Company authentication code (optional)</Label>
            <Input
              id="auth-code"
              autoComplete="off"
              value={authCode}
              onChange={(e) => setAuthCode(e.target.value)}
            />
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Declarant</CardTitle>
          <CardDescription>The person making the declaration on this return.</CardDescription>
        </CardHeader>
        <CardContent className="grid gap-4 sm:grid-cols-2">
          <div className="grid gap-1.5">
            <Label htmlFor="declarant-name">Name</Label>
            <Input
              id="declarant-name"
              value={declarantName}
              onChange={(e) => setDeclarantName(e.target.value)}
            />
            <Select
              value={declarantStatus}
              onValueChange={(v) => v !== null && setDeclarantStatus(v)}
              items={declarantStatuses.map((status) => ({ value: status, label: status }))}
            >
              <SelectTrigger id="declarant-status" className="w-full">
                <SelectValue placeholder="Select role" />
              </SelectTrigger>
              <SelectContent>
                {declarantStatuses.map((status) => (
                  <SelectItem key={status} value={status}>
                    {status}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        </CardContent>
      </Card>
    </div>
  )

  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">New CT600 filing</h1>
        <p className="text-muted-foreground text-sm">
          Prepare and submit a Company Tax Return.
        </p>
      </div>
      {environment === 'sandbox' && <SandboxBanner />}

      {/* Stepper */}
      <ol className="flex items-center gap-2">
        {steps.map((label, index) => (
          <li key={label} className="flex flex-1 items-center gap-2">
            <button
              type="button"
              onClick={() => index < step && setStep(index)}
              className={cn(
                'flex items-center gap-2 rounded-full px-3 py-1 text-sm font-medium transition-colors',
                index === step
                  ? 'bg-primary text-primary-foreground'
                  : index < step
                    ? 'bg-secondary text-secondary-foreground'
                    : 'bg-muted text-muted-foreground',
              )}
            >
              <span
                className={cn(
                  'flex size-5 items-center justify-center rounded-full text-xs',
                  index === step ? 'bg-primary-foreground/20' : 'bg-background/40',
                )}
              >
                {index + 1}
              </span>
              {label}
            </button>
            {index < steps.length - 1 && <div className="bg-border h-px flex-1" />}
          </li>
        ))}
      </ol>

      {stepContent}

      <div className="flex items-center justify-between">
        <Button
          variant="outline"
          onClick={() => setStep((s) => Math.max(0, s - 1))}
          disabled={step === 0}
        >
          <ChevronLeftIcon />
          Back
        </Button>

        {step < steps.length - 1 ? (
          <Button
            onClick={() => setStep((s) => Math.min(steps.length - 1, s + 1))}
            disabled={step === 0 && !companyStepValid}
          >
            Continue
            <ChevronRightIcon />
          </Button>
        ) : (
          <div className="flex items-center gap-2">
            <Button
              variant="outline"
              onClick={handlePreview}
              disabled={previewMutation.isPending}
            >
              {previewMutation.isPending ? (
                <LoaderCircleIcon className="animate-spin" />
              ) : (
                <EyeIcon />
              )}
              Preview
            </Button>
            <Button
              variant={environment === 'live' ? 'destructive' : 'default'}
              onClick={() => void handleSubmit()}
              disabled={
                previewMutation.isPending || submitMutation.isPending || !credentialsReady
              }
            >
              {submitMutation.isPending ? (
                <LoaderCircleIcon className="animate-spin" />
              ) : (
                <SendIcon />
              )}
              {environment === 'live' ? 'Submit to HMRC (live)' : 'Submit'}
            </Button>
          </div>
        )}
      </div>

      {/* Live confirmation dialog */}
      <AlertDialog open={liveDialogOpen} onOpenChange={setLiveDialogOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Confirm live submission</AlertDialogTitle>
            <AlertDialogDescription>
              This will file a real Company Tax Return with HMRC. Type{' '}
              <span className="font-mono font-semibold">FILE_LIVE</span> to confirm.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <Input
            value={liveTyped}
            onChange={(e) => setLiveTyped(e.target.value)}
            placeholder="FILE_LIVE"
            aria-label="Confirmation code"
          />
          <AlertDialogFooter>
            <AlertDialogCancel
              onClick={() => {
                setLiveTyped('')
              }}
            >
              Cancel
            </AlertDialogCancel>
            <Button
              variant="destructive"
              disabled={liveTyped.trim() !== 'FILE_LIVE'}
              onClick={async () => {
                setLiveConfirmed(true)
                setLiveDialogOpen(false)
                setLiveTyped('')
                await submitWithHeaders()
              }}
            >
              Confirm &amp; submit
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      {/* Preview dialog */}
      <Dialog open={previewOpen} onOpenChange={setPreviewOpen}>
        <DialogContent className="flex h-[90vh] max-w-4xl flex-col">
          <DialogHeader>
            <DialogTitle>Filing preview</DialogTitle>
            <DialogDescription>
              Generated iXBRL for review. This is not a submission.
            </DialogDescription>
          </DialogHeader>
          <div className="bg-muted/40 min-h-0 flex-1 overflow-hidden rounded-md border">
            {previewHtml !== null && (
              <iframe
                title="Filing preview"
                sandbox=""
                srcDoc={previewHtml}
                className="h-full w-full border-0 bg-white"
              />
            )}
          </div>
        </DialogContent>
      </Dialog>
    </div>
  )
}
