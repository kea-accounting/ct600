import { useEffect, useState } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { CircleXIcon, LandmarkIcon } from 'lucide-react'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'

export function LoginPage() {
  const navigate = useNavigate()
  // Captured once on mount so clearing the query string doesn't drop the alert.
  const [authFailed] = useState(
    () => new URLSearchParams(window.location.search).get('error') === 'auth_failed',
  )

  useEffect(() => {
    if (authFailed) {
      // Clean the query string so a refresh doesn't resurface the error.
      navigate({ to: '/login', replace: true })
    }
  }, [authFailed, navigate])

  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-muted/30 px-4">
      <div className="w-full max-w-sm">
        <div className="mb-6 flex flex-col items-center gap-2">
          <div className="flex size-12 items-center justify-center rounded-xl bg-primary text-primary-foreground">
            <LandmarkIcon className="size-6" />
          </div>
          <h1 className="text-xl font-semibold">Kea</h1>
          <p className="text-muted-foreground text-sm">File your Company Tax Return (CT600)</p>
        </div>
        <Card>
          <CardHeader>
            <CardTitle>Welcome</CardTitle>
            <CardDescription>Sign in to manage your company filings.</CardDescription>
          </CardHeader>
          <CardContent className="flex flex-col gap-2">
            {authFailed && (
              <Alert variant="destructive" className="mb-2">
                <CircleXIcon />
                <AlertTitle>Sign-in failed</AlertTitle>
                <AlertDescription>We could not sign you in. Please try again.</AlertDescription>
              </Alert>
            )}
            <Button
              className="w-full"
              onClick={() => window.location.assign('/auth/login?screen_hint=sign-in')}
            >
              Sign in
            </Button>
            <Button
              variant="outline"
              className="w-full"
              onClick={() => window.location.assign('/auth/login?screen_hint=sign-up')}
            >
              Create an account
            </Button>
          </CardContent>
        </Card>
        <p className="text-muted-foreground mt-4 text-center text-xs">
          Authentication is handled securely via WorkOS AuthKit.
        </p>
      </div>
    </div>
  )
}
