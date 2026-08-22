// HMRC fraud prevention headers (web app connection method).
// Spec: https://developer.service.hmrc.gov.uk/guides/fraud-prevention
// Values are collected best-effort; unobtainable headers are omitted.

const DEVICE_ID_KEY = 'gov-client-device-id'

/** Stable per-browser device id, persisted in localStorage. */
export function getDeviceId(): string {
  let id = localStorage.getItem(DEVICE_ID_KEY)
  if (!id) {
    id = crypto.randomUUID()
    localStorage.setItem(DEVICE_ID_KEY, id)
  }
  return id
}

/** e.g. "UTC+00:00" or "UTC+02:00" */
function timezoneHeader(): string {
  const offset = -new Date().getTimezoneOffset()
  const sign = offset >= 0 ? '+' : '-'
  const abs = Math.abs(offset)
  const hours = String(Math.floor(abs / 60)).padStart(2, '0')
  const minutes = String(abs % 60).padStart(2, '0')
  return `UTC${sign}${hours}:${minutes}`
}

function screenDimensions(): string {
  const colourDepth = window.screen.colorDepth ?? 24
  const scaling = window.devicePixelRatio > 1 ? window.devicePixelRatio.toFixed(2) : '1'
  return [
    `width=${window.screen.width}`,
    `height=${window.screen.height}`,
    `scaling=${scaling}`,
    `colour-depth=${colourDepth}`,
  ].join(';')
}

/**
 * Best-effort local IP discovery via WebRTC. Omit silently when blocked
 * (or when no candidate surfaces within the deadline).
 */
async function localIps(timeoutMs = 1500): Promise<string[]> {
  if (typeof RTCPeerConnection !== 'function') return []
  try {
    return await new Promise<string[]>((resolve) => {
      const ips = new Set<string>()
      const pc = new RTCPeerConnection({ iceServers: [] })
      const timer = window.setTimeout(() => {
        finish()
      }, timeoutMs)
      const finish = () => {
        window.clearTimeout(timer)
        try {
          pc.close()
        } catch {
          // already closed
        }
        resolve([...ips])
      }
      pc.onicecandidate = (event) => {
        const candidate = event.candidate?.candidate
        if (!candidate) {
          finish()
          return
        }
        const match = candidate.match(
          /(?:\d{1,3}\.){3}\d{1,3}|[0-9a-fA-F:]{2,}:[0-9a-fA-F:]+/,
        )
        if (match && !match[0].startsWith('0.0.0') && !match[0].includes('::')) {
          ips.add(match[0])
          finish()
        }
      }
      pc.onicegatheringstatechange = () => {
        if (pc.iceGatheringState === 'complete') finish()
      }
      pc.createDataChannel('')
      pc.createOffer()
        .then((offer) => pc.setLocalDescription(offer))
        .catch(() => finish())
    })
  } catch {
    return []
  }
}

/**
 * Collects the client-side Gov-Client-* fraud prevention headers for a
 * submission attempt. Call at submit time so window-size reflects the moment
 * of submission.
 */
export async function buildFraudHeaders(): Promise<Record<string, string>> {
  const headers: Record<string, string> = {
    'Gov-Client-Device-Id': getDeviceId(),
    'Gov-Client-Timezone': timezoneHeader(),
    'Gov-Client-Screens': screenDimensions(),
    'Gov-Client-Window-Size': `width=${window.innerWidth};height=${window.innerHeight}`,
    'Gov-Client-Browser-Js-User-Agent': navigator.userAgent,
    'Gov-Client-Browser-Plugins': '',
  }

  const nav = navigator as Navigator & { doNotTrack?: string | null }
  const dnt = nav.doNotTrack
  if (dnt !== undefined && dnt !== null) {
    headers['Gov-Client-Browser-Do-Not-Track'] = dnt === '1' || dnt === 'yes' ? 'true' : 'false'
  }

  const ips = await localIps()
  if (ips.length > 0) {
    headers['Gov-Client-Local-Ips'] = ips.join(',')
  }

  return headers
}
