import { ApiError, logout, refreshSession } from '@/lib/api'

/**
 * WorkOS AuthKit access tokens expire after ~5 minutes. Refresh comfortably
 * before that while the user is active so the session never expires purely
 * from the passage of time.
 */
const REFRESH_INTERVAL_MS = 4 * 60 * 1000

/** Force a full sign-out after this much continuous inactivity. */
const IDLE_TIMEOUT_MS = 10 * 60 * 1000

/** How often to check activity against the thresholds above. */
const TICK_MS = 15 * 1000

const ACTIVITY_EVENTS = ['mousedown', 'keydown', 'wheel', 'touchstart', 'scroll'] as const

/**
 * Keeps the web session alive while the user is active by periodically
 * refreshing the access token, and forces a full sign-out (clearing cookies
 * and ending the upstream WorkOS session, so the next sign-in requires real
 * authentication) after a period of inactivity.
 *
 * Without this, sessions would either expire outright every ~5 minutes with
 * the AuthKit access token regardless of activity, or never really end while
 * a tab sits idle, since the refresh-token cookie lives for 30 days.
 *
 * Call once for the lifetime of the authenticated app shell; call the
 * returned cleanup function on unmount.
 */
export function startIdleSessionMonitor(): () => void {
  let lastActivity = Date.now()
  let lastRefresh = 0
  let stopped = false

  const markActive = () => {
    lastActivity = Date.now()
  }
  ACTIVITY_EVENTS.forEach((event) => window.addEventListener(event, markActive, { passive: true }))
  document.addEventListener('visibilitychange', markActive)

  const forceLogout = () => {
    if (stopped) return
    stopped = true
    window.clearInterval(intervalId)
    void logout()
  }

  const tick = () => {
    if (stopped) return
    const now = Date.now()

    if (now - lastActivity >= IDLE_TIMEOUT_MS) {
      forceLogout()
      return
    }

    if (now - lastRefresh >= REFRESH_INTERVAL_MS) {
      lastRefresh = now
      refreshSession().catch((err: unknown) => {
        if (err instanceof ApiError && err.status === 401) {
          // The refresh token itself is no longer valid (revoked or
          // expired); a real, full sign-out is required.
          forceLogout()
        } else {
          // Transient failure (e.g. briefly offline): retry next tick.
          lastRefresh = 0
        }
      })
    }
  }

  // Prime the refresh loop so a freshly-loaded tab doesn't wait a full
  // interval before its first keep-alive refresh.
  lastRefresh = Date.now()
  const intervalId = window.setInterval(tick, TICK_MS)

  return () => {
    stopped = true
    window.clearInterval(intervalId)
    ACTIVITY_EVENTS.forEach((event) => window.removeEventListener(event, markActive))
    document.removeEventListener('visibilitychange', markActive)
  }
}
