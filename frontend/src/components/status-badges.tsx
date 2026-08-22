import { CircleCheckIcon, CircleXIcon, LoaderCircleIcon, TriangleAlertIcon } from 'lucide-react'

import type { Environment, FilingStatus } from '@/lib/types'
import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'

const statusConfig: Record<
  FilingStatus,
  { label: string; className: string; icon: 'spinner' | 'check' | 'x' }
> = {
  PENDING: { label: 'Pending', className: 'bg-slate-100 text-slate-700', icon: 'spinner' },
  TRANSMITTING: { label: 'Transmitting', className: 'bg-sky-100 text-sky-700', icon: 'spinner' },
  POLLING: { label: 'Awaiting HMRC response', className: 'bg-sky-100 text-sky-700', icon: 'spinner' },
  ACCEPTED: { label: 'Accepted', className: 'bg-emerald-100 text-emerald-800', icon: 'check' },
  REJECTED: { label: 'Rejected', className: 'bg-red-100 text-red-800', icon: 'x' },
}

export function StatusBadge({ status, className }: { status: FilingStatus; className?: string }) {
  const config = statusConfig[status]
  const Icon =
    config.icon === 'spinner' ? LoaderCircleIcon : config.icon === 'check' ? CircleCheckIcon : CircleXIcon
  return (
    <Badge variant="outline" className={cn('gap-1 border-transparent', config.className, className)}>
      <Icon className={cn('size-3', config.icon === 'spinner' && 'animate-spin')} />
      {config.label}
    </Badge>
  )
}

export function EnvironmentBadge({ environment }: { environment: Environment }) {
  return environment === 'sandbox' ? (
    <Badge variant="warning">
      <TriangleAlertIcon />
      Sandbox
    </Badge>
  ) : (
    <Badge variant="destructive">Live</Badge>
  )
}

export const NON_TERMINAL_STATUSES: ReadonlySet<FilingStatus> = new Set([
  'PENDING',
  'TRANSMITTING',
  'POLLING',
])
