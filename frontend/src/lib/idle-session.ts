import { ApiError, logout, refreshSession } from "@/lib/api";

/**
 * WorkOS AuthKit access tokens expire after ~5 minutes. Refresh comfortably
 * before that while the user is active so the session never expires purely
 * from the passage of time.
 */
const REFRESH_INTERVAL_MS = 4 * 60 * 1000;

/** Total inactivity allowed before automatic logout (30 minutes). */
const IDLE_TIMEOUT_MS = 30 * 60 * 1000;

/** Warning dialog starts after 28 minutes of inactivity (leaving a 2-minute countdown). */
const WARNING_THRESHOLD_MS = 28 * 60 * 1000;

/** How often to check activity and tick countdown. */
const TICK_MS = 1000;

const ACTIVITY_EVENTS = [
  "mousedown",
  "keydown",
  "wheel",
  "touchstart",
  "scroll",
] as const;

export interface IdleSessionCallbacks {
  /** Called when the 2-minute countdown warning should open or update remaining seconds. */
  onWarningStateChange: (state: { open: boolean; secondsRemaining: number }) => void;
}

/**
 * Keeps the web session alive while the user is active by periodically
 * refreshing the access token. After 28 minutes of inactivity, triggers
 * a warning dialog with a 2-minute countdown.
 *
 * If the user explicitly clicks "Stay Logged In" (via extendSession), the inactivity
 * timer is reset and a token refresh is performed.
 *
 * If 30 minutes of inactivity is reached without extension, or the user clicks "Sign Out",
 * forces a full sign-out.
 */
export function startIdleSessionMonitor(
  callbacks?: IdleSessionCallbacks,
): { cleanup: () => void; extendSession: () => void } {
  let lastActivity = Date.now();
  let lastRefresh = Date.now();
  let stopped = false;
  let isWarningOpen = false;

  const markActive = () => {
    // Note: Ambient user actions do NOT dismiss the warning dialog if it is open,
    // as required (the user must explicitly click "Stay Logged In" when warning is open).
    if (!isWarningOpen) {
      lastActivity = Date.now();
    }
  };

  ACTIVITY_EVENTS.forEach((event) =>
    window.addEventListener(event, markActive, { passive: true }),
  );
  document.addEventListener("visibilitychange", markActive);

  const forceLogout = () => {
    if (stopped) return;
    stopped = true;
    window.clearInterval(intervalId);
    void logout();
  };

  const extendSession = () => {
    lastActivity = Date.now();
    lastRefresh = Date.now();
    isWarningOpen = false;
    callbacks?.onWarningStateChange({ open: false, secondsRemaining: 0 });
    refreshSession().catch((err: unknown) => {
      if (err instanceof ApiError && err.status === 401) {
        forceLogout();
      }
    });
  };

  const tick = () => {
    if (stopped) return;
    const now = Date.now();
    const idleDuration = now - lastActivity;

    if (idleDuration >= IDLE_TIMEOUT_MS) {
      forceLogout();
      return;
    }

    if (idleDuration >= WARNING_THRESHOLD_MS) {
      isWarningOpen = true;
      const secondsRemaining = Math.max(
        0,
        Math.ceil((IDLE_TIMEOUT_MS - idleDuration) / 1000),
      );
      callbacks?.onWarningStateChange({ open: true, secondsRemaining });
    } else {
      if (isWarningOpen) {
        isWarningOpen = false;
        callbacks?.onWarningStateChange({ open: false, secondsRemaining: 0 });
      }

      // Periodically refresh token while active
      if (now - lastRefresh >= REFRESH_INTERVAL_MS) {
        lastRefresh = now;
        refreshSession().catch((err: unknown) => {
          if (err instanceof ApiError && err.status === 401) {
            forceLogout();
          } else {
            lastRefresh = 0;
          }
        });
      }
    }
  };

  const intervalId = window.setInterval(tick, TICK_MS);

  const cleanup = () => {
    stopped = true;
    window.clearInterval(intervalId);
    ACTIVITY_EVENTS.forEach((event) =>
      window.removeEventListener(event, markActive),
    );
    document.removeEventListener("visibilitychange", markActive);
  };

  return { cleanup, extendSession };
}
