import { Link } from '@tanstack/react-router'
import {
  ActivityIcon,
  BotIcon,
  Building2Icon,
  ClipboardListIcon,
  FileSearchIcon,
  LandmarkIcon,
  ShieldCheckIcon,
} from 'lucide-react'

import { buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'

const features = [
  {
    icon: Building2Icon,
    title: 'Companies House prefill',
    body: 'Type an 8-character company number and Kea pulls the registered name, address and status straight from Companies House before you enter anything.',
  },
  {
    icon: ClipboardListIcon,
    title: 'Guided CT600 preparation',
    body: 'A step-by-step wizard covers micro-entities (FRS 105), small companies (FRS 102) and dormant filings, validating each figure as you go.',
  },
  {
    icon: FileSearchIcon,
    title: 'Preview exactly what HMRC receives',
    body: 'Every return is rendered to its iXBRL document for a dry-run review — what you check is precisely what gets transmitted.',
  },
  {
    icon: ShieldCheckIcon,
    title: 'Sandbox first, live on purpose',
    body: 'Rehearse against HMRC\u2019s External Test Service as often as you like. Live submissions require typing an explicit confirmation phrase.',
  },
  {
    icon: ActivityIcon,
    title: 'Live filing status',
    body: 'Watch every filing move through Pending, Transmitting and Polling until HMRC accepts or rejects it — no portal logins required.',
  },
  {
    icon: BotIcon,
    title: 'API and AI assistants built in',
    body: 'Organization API keys unlock the REST API, and a bundled MCP server lets coding agents prepare and validate returns on your behalf.',
  },
]

const steps = [
  {
    title: 'Add your company',
    body: 'Register with your work email and add a company by number — the statutory details prefill automatically.',
  },
  {
    title: 'Enter the numbers',
    body: 'Fill in profit-and-loss and balance-sheet figures in the guided wizard, or push a trial balance over the REST API.',
  },
  {
    title: 'Preview, submit, track',
    body: 'Review the rendered iXBRL return, confirm the submission, then follow it until HMRC accepts it.',
  },
]

function Logo() {
  return (
    <Link to="/" className="flex items-center gap-2 font-semibold">
      <span className="bg-primary text-primary-foreground flex size-8 items-center justify-center rounded-lg">
        <LandmarkIcon className="size-4" />
      </span>
      Kea
    </Link>
  )
}

export function LandingPage() {
  return (
    <div className="min-h-screen bg-background">
      {/* Nav */}
      <header className="border-border/60 sticky top-0 z-40 border-b bg-background/80 backdrop-blur">
        <div className="mx-auto flex h-14 max-w-6xl items-center justify-between px-4">
          <Logo />
          <div className="flex items-center gap-2">
            <a
              href="/auth/login?screen_hint=sign-in"
              className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }))}
            >
              Sign in
            </a>
            <a
              href="/auth/login?screen_hint=sign-up"
              className={cn(buttonVariants({ size: 'sm' }))}
            >
              Get started
            </a>
          </div>
        </div>
      </header>

      {/* Hero */}
      <section className="relative overflow-hidden">
        <div className="from-primary/95 via-primary to-primary/80 absolute inset-0 bg-gradient-to-br" />
        <LandmarkIcon className="absolute -right-16 -bottom-24 size-96 rotate-12 text-white opacity-[0.06]" />
        <div className="relative mx-auto max-w-3xl px-4 py-20 text-center sm:py-28">
          <p className="mx-auto inline-flex items-center gap-2 rounded-full border border-white/25 bg-white/10 px-4 py-1.5 text-sm font-medium text-white">
            <span className="size-2 animate-pulse rounded-full bg-emerald-300" aria-hidden="true" />
            Free filing for a limited time
          </p>
          <p className="mt-3 text-sm font-medium tracking-wide text-white/70 uppercase">
            HMRC retired their free Company Tax Return service — we're stepping in
          </p>
          <h1 className="mt-3 text-4xl font-semibold tracking-tight text-white sm:text-5xl">
            The straightforward way to file your Company Tax Return
          </h1>
          <p className="mx-auto mt-4 max-w-xl text-base/7 text-white/75 sm:text-lg/8">
            Kea prepares CT600 returns and iXBRL accounts from your figures, shows you exactly
            what HMRC will receive, and submits directly to their Transaction Engine — sandbox
            first, live only when you say so.
          </p>
          <div className="mt-8 flex flex-wrap items-center justify-center gap-3">
            <a
              href="/auth/login?screen_hint=sign-up"
              className={cn(
                buttonVariants({ size: 'lg' }),
                'bg-white text-primary hover:bg-white/90 dark:bg-white dark:text-primary',
              )}
            >
              Create free account
            </a>
            <a
              href="/auth/login?screen_hint=sign-in"
              className={cn(
                buttonVariants({ variant: 'ghost', size: 'lg' }),
                'border border-white/25 text-white hover:bg-white/10 hover:text-white',
              )}
            >
              Sign in
            </a>
          </div>
          <p className="mt-6 text-xs/5 text-white/60">
            Government Gateway credentials are collected per filing and never stored.
          </p>
        </div>
      </section>

      {/* Features */}
      <section className="mx-auto max-w-6xl px-4 py-16 sm:py-20">
        <h2 className="text-center text-2xl font-semibold tracking-tight sm:text-3xl">
          Everything between your ledger and HMRC
        </h2>
        <p className="text-muted-foreground mx-auto mt-2 max-w-xl text-center text-sm/6">
          The GovTalk envelopes, iXBRL taxonomies, IRmark signing and polling state machine all
          happen behind the scenes. You deal in plain numbers.
        </p>
        <div className="mt-10 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {features.map((feature) => (
            <div
              key={feature.title}
              className="ring-border bg-card rounded-xl p-5 shadow-xs ring-1 transition-shadow hover:shadow-md"
            >
              <span className="bg-primary/10 text-primary flex size-9 items-center justify-center rounded-lg">
                <feature.icon className="size-4" />
              </span>
              <h3 className="mt-3 font-medium">{feature.title}</h3>
              <p className="text-muted-foreground mt-1.5 text-sm/6">{feature.body}</p>
            </div>
          ))}
        </div>
      </section>

      {/* How it works */}
      <section className="border-border/60 border-y bg-muted/30">
        <div className="mx-auto max-w-6xl px-4 py-16 sm:py-20">
          <h2 className="text-center text-2xl font-semibold tracking-tight sm:text-3xl">
            Three steps to an accepted return
          </h2>
          <div className="mt-10 grid gap-8 sm:grid-cols-3">
            {steps.map((step, i) => (
              <div key={step.title} className="relative pl-12">
                <span className="bg-primary text-primary-foreground absolute top-0 left-0 flex size-8 items-center justify-center rounded-full text-sm font-semibold">
                  {i + 1}
                </span>
                <h3 className="font-medium">{step.title}</h3>
                <p className="text-muted-foreground mt-1.5 text-sm/6">{step.body}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* Security */}
      <section className="mx-auto max-w-6xl px-4 py-16 sm:py-20">
        <div className="ring-border flex flex-col items-center gap-4 rounded-2xl bg-card px-6 py-10 text-center shadow-xs ring-1">
          <ShieldCheckIcon className="text-primary size-8" />
          <h2 className="text-xl font-semibold tracking-tight">Security by default</h2>
          <p className="text-muted-foreground max-w-xl text-sm/6">
            Sign-in is handled by WorkOS AuthKit with organization-scoped access. Your
            Government Gateway credentials authorize a single filing and are never written to
            disk, and API keys are shown exactly once at creation.
          </p>
        </div>
      </section>

      {/* Final CTA */}
      <section className="border-border/60 border-t">
        <div className="mx-auto max-w-3xl px-4 py-16 text-center">
          <h2 className="text-2xl font-semibold tracking-tight sm:text-3xl">
            Ready to file your next return?
          </h2>
          <p className="text-muted-foreground mx-auto mt-2 max-w-md text-sm/6">
            With HMRC's free filing service retired, we're offering filing free for a limited
            time. Create an account and have a sandbox-tested CT600 ready this afternoon.
          </p>
          <a
            href="/auth/login?screen_hint=sign-up"
            className={cn(buttonVariants({ size: 'lg' }), 'mt-6')}
          >
            Get started
          </a>
        </div>
      </section>

      {/* Footer */}
      <footer className="border-border/60 border-t py-8">
        <div className="text-muted-foreground mx-auto flex max-w-6xl flex-col items-center justify-between gap-3 px-4 text-sm sm:flex-row">
          <Logo />
          <p>Company Tax Return filing for UK limited companies.</p>
        </div>
      </footer>
    </div>
  )
}
