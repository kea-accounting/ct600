import { CircleCheckIcon, CircleXIcon, LoaderCircleIcon, PenLineIcon, TriangleAlertIcon } from 'lucide-react'

import type { Environment, FilingStatus } from '@/lib/types'
import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'

const statusConfig: Record<
  FilingStatus,
  { label: string; className: string; icon: 'spinner' | 'check' | 'x' | 'pencil' }
> = {
  DRAFT: { label: 'Draft', className: 'bg-violet-100 text-violet-700', icon: 'pencil' },
  PENDING: { label: 'Pending', className: 'bg-slate-100 text-slate-700', icon: 'spinner' },
  TRANSMITTING: { label: 'Transmitting', className: 'bg-sky-100 text-sky-700', icon: 'spinner' },
  POLLING: { label: 'Awaiting HMRC response', className: 'bg-sky-100 text-sky-700', icon: 'spinner' },
  ACCEPTED: { label: 'Accepted', className: 'bg-emerald-100 text-emerald-800', icon: 'check' },
  REJECTED: { label: 'Rejected', className: 'bg-red-100 text-red-800', icon: 'x' },
}

const statusIcons = {
  spinner: LoaderCircleIcon,
  check: CircleCheckIcon,
  x: CircleXIcon,
  pencil: PenLineIcon,
} as const

export function StatusBadge({ status, className }: { status: FilingStatus; className?: string }) {
  const config = statusConfig[status]
  const Icon = statusIcons[config.icon]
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

/** True for statuses that should keep polling; static lookup, not a Set. */
export const NON_TERMINAL_STATUSES: Record<FilingStatus, boolean> = {
  DRAFT: false,
  PENDING: true,
  TRANSMITTING: true,
  POLLING: true,
  ACCEPTED: false,
  REJECTED: false,
}
