import { Outlet } from '@tanstack/react-router'

import { Toaster } from '@/components/ui/sonner'

export function RootLayout() {
  return (
    // `isolate` keeps Base UI's portaled overlays stacked above the app content.
    <div className="isolate">
      <Outlet />
      <Toaster position="top-right" />
    </div>
  )
}

export function RootError({ error }: { error: Error }) {
  return (
    <div className="flex min-h-screen flex-col items-center justify-center gap-2 px-4">
      <p className="text-lg font-semibold">Something went wrong</p>
      <p className="text-muted-foreground text-sm">{error.message}</p>
      <a className="text-primary text-sm underline underline-offset-4" href="/">
        Go to the dashboard
      </a>
    </div>
  )
}
