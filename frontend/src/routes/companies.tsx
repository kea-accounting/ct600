import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { LoaderCircleIcon, PlusIcon, RefreshCwIcon, SearchIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { createCompany, prefillCompany } from '@/lib/api'
import { companiesOptions } from '@/lib/queries'
import type { CompanyAddress, PrefillResult } from '@/lib/types'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

interface CompanyFormState {
  companyNumber: string
  companyName: string
  utr: string
  address: CompanyAddress
  principalActivities: string
}

const emptyForm: CompanyFormState = {
  companyNumber: '',
  companyName: '',
  utr: '',
  address: {},
  principalActivities: '',
}

function CreateCompanyDialog() {
  const queryClient = useQueryClient()
  const [open, setOpen] = useState(false)
  const [form, setForm] = useState<CompanyFormState>(emptyForm)
  const [prefilled, setPrefilled] = useState<PrefillResult | null>(null)

  const prefillMutation = useMutation({
    mutationFn: prefillCompany,
    onSuccess: (data) => {
      setPrefilled(data)
      setForm((prev) => ({
        ...prev,
        companyName: data.company_name,
        principalActivities: data.principal_activities ?? prev.principalActivities,
        address: data.address ?? prev.address,
      }))
      toast.success('Companies House data loaded')
    },
    onError: (error: Error) => {
      toast.error('Prefill failed', { description: error.message })
    },
  })

  const createMutation = useMutation({
    mutationFn: createCompany,
    onSuccess: (company) => {
      queryClient.invalidateQueries({ queryKey: companiesOptions.queryKey })
      toast.success(`Company ${company.company_name} added`)
      setOpen(false)
      setForm(emptyForm)
      setPrefilled(null)
    },
    onError: (error: Error) => {
      toast.error('Could not create company', { description: error.message })
    },
  })

  const setField = (key: keyof CompanyFormState, value: string) =>
    setForm((prev) => ({ ...prev, [key]: value }))
  const setAddress = (key: keyof CompanyAddress, value: string) =>
    setForm((prev) => ({ ...prev, address: { ...prev.address, [key]: value } }))

  const handleSubmit = () => {
    const number = form.companyNumber.trim().toUpperCase()
    if (number.length !== 8) {
      toast.error('Company number must be 8 characters')
      return
    }
    createMutation.mutate({
      company_number: number,
      ...(form.companyName.trim() ? { company_name: form.companyName.trim() } : {}),
      ...(form.utr.trim() ? { utr: form.utr.trim() } : {}),
      ...(form.principalActivities.trim()
        ? { principal_activities: form.principalActivities.trim() }
        : {}),
      ...(Object.values(form.address).some((v) => Boolean(v?.trim()))
        ? {
            address: {
              line1: form.address.line1?.trim() || undefined,
              line2: form.address.line2?.trim() || undefined,
              line3: form.address.line3?.trim() || undefined,
              city: form.address.city?.trim() || undefined,
              postal_code: form.address.postal_code?.trim() || undefined,
            },
          }
        : {}),
    })
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button />}>
        <PlusIcon />
        Add company
      </DialogTrigger>
      <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>Add a company</DialogTitle>
          <DialogDescription>
            Enter the 8-character Companies House number. Optionally prefill name and address from
            Companies House, or leave them blank to let the backend fill them in.
          </DialogDescription>
        </DialogHeader>

        <div className="grid gap-4">
          <div className="flex items-end gap-2">
            <div className="grid flex-1 gap-2">
              <Label htmlFor="company-number">Company number</Label>
              <Input
                id="company-number"
                placeholder="e.g. 12345678"
                maxLength={8}
                value={form.companyNumber}
                onChange={(e) => setField('companyNumber', e.target.value.toUpperCase())}
              />
            </div>
            <Button
              variant="secondary"
              disabled={form.companyNumber.length !== 8 || prefillMutation.isPending}
              onClick={() => prefillMutation.mutate(form.companyNumber)}
            >
              {prefillMutation.isPending ? (
                <LoaderCircleIcon className="animate-spin" />
              ) : (
                <SearchIcon />
              )}
              Prefill
            </Button>
          </div>

          <div className="grid gap-2">
            <Label htmlFor="company-name">Company name</Label>
            <Input
              id="company-name"
              placeholder="Optional — filled from Companies House when left blank"
              value={form.companyName}
              onChange={(e) => setField('companyName', e.target.value)}
            />
          </div>

          <div className="grid gap-2">
            <Label htmlFor="utr">UTR (optional)</Label>
            <Input
              id="utr"
              placeholder="10-digit Unique Taxpayer Reference"
              inputMode="numeric"
              maxLength={10}
              value={form.utr}
              onChange={(e) => setField('utr', e.target.value.replace(/\D/g, ''))}
            />
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div className="grid gap-2">
              <Label htmlFor="addr-line1">Address line 1</Label>
              <Input
                id="addr-line1"
                value={form.address.line1 ?? ''}
                onChange={(e) => setAddress('line1', e.target.value)}
              />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="addr-city">Town / city</Label>
              <Input
                id="addr-city"
                value={form.address.city ?? ''}
                onChange={(e) => setAddress('city', e.target.value)}
              />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="addr-line2">Address line 2</Label>
              <Input
                id="addr-line2"
                value={form.address.line2 ?? ''}
                onChange={(e) => setAddress('line2', e.target.value)}
              />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="addr-postcode">Postcode</Label>
              <Input
                id="addr-postcode"
                value={form.address.postal_code ?? ''}
                onChange={(e) => setAddress('postal_code', e.target.value)}
              />
            </div>
          </div>

          <div className="grid gap-2">
            <Label htmlFor="activities">Principal activities</Label>
            <Input
              id="activities"
              placeholder="Optional"
              value={form.principalActivities}
              onChange={(e) => setField('principalActivities', e.target.value)}
            />
          </div>

          {prefilled?.prior_year && (
            <p className="text-muted-foreground rounded-md bg-muted px-3 py-2 text-xs">
              Prior year accounts found on Companies House
              {prefilled.prior_year.turnover != null
                ? ` (turnover £${prefilled.prior_year.turnover.toLocaleString()})`
                : ''}
              . You can use these figures as a starting point when entering financials.
            </p>
          )}
        </div>

        <DialogFooter>
          <Button variant="outline" onClick={() => setOpen(false)}>
            Cancel
          </Button>
          <Button disabled={createMutation.isPending} onClick={handleSubmit}>
            {createMutation.isPending && <LoaderCircleIcon className="animate-spin" />}
            Create company
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function CompaniesPage() {
  const companies = useQuery(companiesOptions)

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Companies</h1>
          <p className="text-muted-foreground text-sm">
            Companies registered for CT600 filing.
          </p>
        </div>
        <CreateCompanyDialog />
      </div>

      {companies.isLoading ? (
        <div className="space-y-2">
          {Array.from({ length: 4 }).map((_, i) => (
            <Skeleton key={i} className="h-12 w-full" />
          ))}
        </div>
      ) : companies.data && companies.data.length > 0 ? (
        <div className="rounded-lg border bg-card shadow-sm">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Company</TableHead>
                <TableHead>Number</TableHead>
                <TableHead>UTR</TableHead>
                <TableHead>Added</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {companies.data.map((company) => (
                <TableRow key={company.id}>
                  <TableCell>
                    <Link
                      to="/companies/$companyId"
                      params={{ companyId: company.id }}
                      className="font-medium underline-offset-4 hover:underline"
                    >
                      {company.company_name}
                    </Link>
                    {company.principal_activities && (
                      <p className="text-muted-foreground text-xs">
                        {company.principal_activities}
                      </p>
                    )}
                  </TableCell>
                  <TableCell className="font-mono text-xs">{company.company_number}</TableCell>
                  <TableCell className="font-mono text-xs">{company.utr ?? '—'}</TableCell>
                  <TableCell className="text-muted-foreground">
                    {new Date(company.created_at).toLocaleDateString()}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      ) : (
        <div className="flex flex-col items-center gap-3 rounded-lg border border-dashed py-16 text-center">
          <RefreshCwIcon className="text-muted-foreground size-6" />
          <div>
            <p className="font-medium">No companies yet</p>
            <p className="text-muted-foreground text-sm">
              Add your first company to start preparing a CT600.
            </p>
          </div>
          <CreateCompanyDialog />
        </div>
      )}
    </div>
  )
}
