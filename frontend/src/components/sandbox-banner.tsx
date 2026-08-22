import { TriangleAlertIcon } from 'lucide-react'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'

/** Persistent amber banner marking sandbox (test-mode) surfaces. */
export function SandboxBanner({ className }: { className?: string }) {
  return (
    <Alert variant="warning" className={className}>
      <TriangleAlertIcon />
      <AlertTitle>Test mode — no real submission</AlertTitle>
      <AlertDescription>
        This filing is sent to HMRC&apos;s sandbox environment. Nothing here reaches HMRC for real.
      </AlertDescription>
    </Alert>
  )
}
