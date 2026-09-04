import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useForm, useStore } from '@tanstack/react-form'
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

function CreateCompanyDialog() {
  const queryClient = useQueryClient()
  const [open, setOpen] = useState(false)
  const [prefilled, setPrefilled] = useState<PrefillResult | null>(null)

  const form = useForm({
    defaultValues: {
      companyNumber: '',
      companyName: '',
      utr: '',
      address: {} as CompanyAddress,
      principalActivities: '',
    },
  })

  const formValues = useStore(form.store, (state) => state.values)

  const prefillMutation = useMutation({
    mutationFn: prefillCompany,
    onSuccess: (data) => {
      setPrefilled(data)
      form.setFieldValue('companyName', data.company_name)
      if (data.principal_activities) {
        form.setFieldValue('principalActivities', data.principal_activities)
      }
      if (data.address) {
        form.setFieldValue('address', data.address)
      }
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
      form.reset()
      setPrefilled(null)
    },
    onError: (error: Error) => {
      toast.error('Could not create company', { description: error.message })
    },
  })

  const handleSubmit = () => {
    const number = formValues.companyNumber.trim().toUpperCase()
    if (number.length !== 8) {
      toast.error('Company number must be 8 characters')
      return
    }
    createMutation.mutate({
      company_number: number,
      ...(formValues.companyName.trim() ? { company_name: formValues.companyName.trim() } : {}),
      ...(formValues.utr.trim() ? { utr: formValues.utr.trim() } : {}),
      ...(formValues.principalActivities.trim()
        ? { principal_activities: formValues.principalActivities.trim() }
        : {}),
      ...(Object.values(formValues.address).some((v) => Boolean(v?.trim()))
        ? {
            address: {
              line1: formValues.address.line1?.trim() || undefined,
              line2: formValues.address.line2?.trim() || undefined,
              line3: formValues.address.line3?.trim() || undefined,
              city: formValues.address.city?.trim() || undefined,
              postal_code: formValues.address.postal_code?.trim() || undefined,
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
                value={formValues.companyNumber}
                onChange={(e) =>
                  form.setFieldValue('companyNumber', e.target.value.toUpperCase())
                }
              />
            </div>
            <Button
              variant="secondary"
              disabled={formValues.companyNumber.length !== 8 || prefillMutation.isPending}
              onClick={() => prefillMutation.mutate(formValues.companyNumber)}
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
              value={formValues.companyName}
              onChange={(e) => form.setFieldValue('companyName', e.target.value)}
            />
          </div>

          <div className="grid gap-2">
            <Label htmlFor="utr">UTR (optional)</Label>
            <Input
              id="utr"
              placeholder="10-digit Unique Taxpayer Reference"
              inputMode="numeric"
              maxLength={10}
              value={formValues.utr}
              onChange={(e) =>
                form.setFieldValue('utr', e.target.value.replace(/\D/g, ''))
              }
            />
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div className="grid gap-2">
              <Label htmlFor="addr-line1">Address line 1</Label>
              <Input
                id="addr-line1"
                value={formValues.address.line1 ?? ''}
                onChange={(e) =>
                  form.setFieldValue('address', (prev) => ({
                    ...prev,
                    line1: e.target.value,
                  }))
                }
              />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="addr-city">Town / city</Label>
              <Input
                id="addr-city"
                value={formValues.address.city ?? ''}
                onChange={(e) =>
                  form.setFieldValue('address', (prev) => ({
                    ...prev,
                    city: e.target.value,
                  }))
                }
              />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="addr-line2">Address line 2</Label>
              <Input
                id="addr-line2"
                value={formValues.address.line2 ?? ''}
                onChange={(e) =>
                  form.setFieldValue('address', (prev) => ({
                    ...prev,
                    line2: e.target.value,
                  }))
                }
              />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="addr-postcode">Postcode</Label>
              <Input
                id="addr-postcode"
                value={formValues.address.postal_code ?? ''}
                onChange={(e) =>
                  form.setFieldValue('address', (prev) => ({
                    ...prev,
                    postal_code: e.target.value,
                  }))
                }
              />
            </div>
          </div>

          <div className="grid gap-2">
            <Label htmlFor="activities">Principal activities</Label>
            <Input
              id="activities"
              placeholder="Optional"
              value={formValues.principalActivities}
              onChange={(e) =>
                form.setFieldValue('principalActivities', e.target.value)
              }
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
