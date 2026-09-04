import { useQuery } from "@tanstack/react-query";
import { Outlet, Link, useRouterState } from "@tanstack/react-router";
import { useEffect, useRef, useState } from "react";
import {
  BookOpenIcon,
  Building2Icon,
  KeyRoundIcon,
  LogOutIcon,
  ScrollTextIcon,
} from "lucide-react";

import { KeaLogo } from "@/components/logo";
import { IdleSessionDialog } from "@/components/idle-dialog";

import { logout } from "@/lib/api";
import { startIdleSessionMonitor } from "@/lib/idle-session";
import { authMeOptions } from "@/lib/queries";
import { cn } from "@/lib/utils";
import { Skeleton } from "@/components/ui/skeleton";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";

const navLinks = [
  { to: "/companies", label: "Companies", icon: Building2Icon },
  { to: "/filings", label: "Filings", icon: ScrollTextIcon },
  { to: "/settings/keys", label: "API Keys", icon: KeyRoundIcon },
  { to: "/docs", label: "API Docs", icon: BookOpenIcon },
] as const;

function NavLink({
  to,
  label,
  icon: Icon,
  active,
}: {
  to: string;
  label: string;
  icon: typeof Building2Icon;
  active: boolean;
}) {
  return (
    <Link
      to={to}
      className={cn(
        "flex items-center gap-1.5 rounded-md px-3 py-1.5 text-sm font-medium transition-colors",
        active
          ? "bg-secondary text-secondary-foreground"
          : "text-muted-foreground hover:bg-accent hover:text-accent-foreground",
      )}
    >
      <Icon className="size-4" />
      {label}
    </Link>
  );
}

export function AppShell({ children }: { children: React.ReactNode }) {
  const { data } = useQuery(authMeOptions);
  const pathname = useRouterState({ select: (s) => s.location.pathname });

  const [idleState, setIdleState] = useState<{
    open: boolean;
    secondsRemaining: number;
  }>({
    open: false,
    secondsRemaining: 0,
  });

  const extendSessionRef = useRef<(() => void) | null>(null);

  // Extends the session while the user is active and triggers warning/logout
  // after inactivity thresholds.
  useEffect(() => {
    const monitor = startIdleSessionMonitor({
      onWarningStateChange: setIdleState,
    });
    extendSessionRef.current = monitor.extendSession;
    return () => {
      monitor.cleanup();
    };
  }, []);

  const displayName = data
    ? `${data.user.first_name} ${data.user.last_name}`.trim() || data.user.email
    : "";
  const initials = data
    ? (
        `${data.user.first_name?.[0] ?? ""}${data.user.last_name?.[0] ?? ""}` ||
        displayName[0] ||
        "?"
      ).toUpperCase()
    : "";

  const handleLogout = async () => {
    // logout() navigates away; clear the session cache regardless.
    await logout();
  };

  return (
    <div className="flex min-h-screen flex-col bg-muted/30">
      <header className="border-b bg-background">
        <div className="mx-auto flex h-14 max-w-6xl items-center gap-4 px-4">
          <Link to="/" className="flex items-center gap-2 font-semibold">
            <KeaLogo className="size-6" />
            Kea
          </Link>
          <nav className="flex items-center gap-1">
            {navLinks.map((link) => (
              <NavLink
                key={link.to}
                to={link.to}
                label={link.label}
                icon={link.icon}
                active={
                  link.to === "/filings"
                    ? pathname.startsWith("/filings")
                    : pathname === link.to || pathname.startsWith(`${link.to}/`)
                }
              />
            ))}
          </nav>
          <div className="ml-auto flex items-center gap-3">
            {data ? (
              <>
                <span className="hidden text-sm text-muted-foreground sm:inline">
                  {displayName}
                </span>
                <DropdownMenu>
                  <DropdownMenuTrigger
                    className="flex size-8 items-center justify-center rounded-full bg-secondary text-sm font-medium outline-none focus-visible:ring-ring/50 focus-visible:ring-[3px]"
                    aria-label="Account menu"
                  >
                    {initials}
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end" className="w-56">
                    <DropdownMenuLabel>
                      <p className="font-medium">{displayName}</p>
                      <p className="text-muted-foreground truncate text-xs font-normal">
                        {data.user.email}
                      </p>
                    </DropdownMenuLabel>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem onClick={() => void handleLogout()}>
                      <LogOutIcon />
                      Sign out
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </>
            ) : (
              <>
                <Skeleton className="hidden h-4 w-32 sm:block" />
                <Skeleton className="size-8 rounded-full" />
              </>
            )}
          </div>
        </div>
      </header>
      <main className="mx-auto w-full max-w-6xl flex-1 px-4 py-8">
        {children}
      </main>

      <IdleSessionDialog
        open={idleState.open}
        secondsRemaining={idleState.secondsRemaining}
        onExtendSession={() => extendSessionRef.current?.()}
      />
    </div>
  );
}

export function AuthedLayout() {
  return (
    <AppShell>
      <Outlet />
    </AppShell>
  );
}
