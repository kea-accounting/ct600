import type {
  ApiKeyCreated,
  ApiKeyInfo,
  AuthMe,
  Company,
  CreateCompanyRequest,
  DraftSaveResult,
  DryRunResult,
  Envelope,
  Filing,
  FilingViewResult,
  FieldIssue,
  LogoutResult,
  PrefillResult,
  SubmitResult,
  WebCT600Request,
} from "@/lib/types";

export class ApiError extends Error {
  status: number;
  code: string;
  requestId?: string;
  /** Field-level findings when code === "validation_error". */
  issues?: FieldIssue[];

  constructor(
    status: number,
    code: string,
    message: string,
    requestId?: string,
    issues?: FieldIssue[],
  ) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.requestId = requestId;
    this.issues = issues;
  }
}

function toLogin() {
  if (window.location.pathname !== "/login") {
    window.location.assign("/login");
  }
}

interface ApiRequestInit {
  method?: string;
  body?: unknown;
  headers?: Record<string, string>;
  /** Suppress the automatic /login redirect on 401 (used by boot-time /auth/me). */
  redirectOn401?: boolean;
}

/**
 * Same-origin fetch wrapper. Unwraps the `{success, data, error}` envelope
 * and throws ApiError for anything unsuccessful.
 *
 * Idempotency: per the contract every POST requires an `Idempotency-Key`
 * header except `/auth/*` routes and `dry_run` bodies. A caller-supplied key
 * (e.g. the wizard's per-attempt uuid) is never overridden.
 */
async function api<T>(path: string, init: ApiRequestInit = {}): Promise<T> {
  const { method = "GET", body, headers = {}, redirectOn401 = true } = init;

  const finalHeaders: Record<string, string> = {
    ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
    ...headers,
  };
  const isDryRun =
    typeof body === "object" &&
    body !== null &&
    "dry_run" in body &&
    body.dry_run === true;
  if (
    method === "POST" &&
    !path.startsWith("/auth") &&
    !isDryRun &&
    !("Idempotency-Key" in finalHeaders)
  ) {
    finalHeaders["Idempotency-Key"] = crypto.randomUUID();
  }

  let response: Response;
  try {
    response = await fetch(path, {
      method,
      credentials: "include",
      headers: finalHeaders,
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
  } catch {
    throw new ApiError(
      0,
      "network_error",
      "Network request failed. Check your connection and try again.",
    );
  }

  if (response.status === 401 && redirectOn401) {
    toLogin();
    throw new ApiError(401, "unauthenticated", "Session expired.");
  }

  // 204 No Content (deletes).
  if (response.status === 204) return undefined as T;

  const contentType = response.headers.get("content-type") ?? "";
  const envelope: Envelope<T> = contentType.includes("application/json")
    ? await response.json()
    : {
        success: false,
        error: {
          code: "unknown_error",
          message: `Unexpected response (${response.status})`,
        },
      };

  if (!response.ok || !envelope.success) {
    throw new ApiError(
      response.status,
      envelope.error?.code ?? "unknown_error",
      envelope.error?.message ??
        `Request failed with status ${response.status}`,
      envelope.request_id,
      envelope.error?.issues,
    );
  }

  return envelope.data as T;
}

// ---------------------------------------------------------------------------
// Auth
// ---------------------------------------------------------------------------

export const getMe = () => api<AuthMe>("/auth/me", { redirectOn401: false });

/**
 * Exchanges the refresh-token cookie for a fresh access token, keeping the
 * session alive without requiring the user to re-authenticate. Used by the
 * idle-session monitor to extend the session while the user is active.
 */
export const refreshSession = () =>
  api<{ refreshed: boolean }>("/auth/refresh", {
    method: "POST",
    body: {},
    redirectOn401: false,
  });

export async function logout(): Promise<void> {
  try {
    const data = await api<LogoutResult>("/auth/logout", {
      method: "POST",
      body: {},
    });
    if (data?.logout_url) {
      window.location.assign(data.logout_url);
      return;
    }
  } catch {
    // Fall through to a local redirect regardless.
  }
  window.location.assign("/login");
}

// ---------------------------------------------------------------------------
// Companies
// ---------------------------------------------------------------------------

export const listCompanies = async () =>
  (await api<{ companies: Company[] }>("/api/v1/companies")).companies;

export const getCompany = (id: string) =>
  api<Company>(`/api/v1/companies/${id}`);

export const createCompany = (body: CreateCompanyRequest) =>
  api<Company>("/api/v1/companies", { method: "POST", body });

export const deleteCompany = (id: string) =>
  api<void>(`/api/v1/companies/${id}`, { method: "DELETE" });

export const prefillCompany = (companyNumber: string) =>
  api<PrefillResult>("/api/v1/companies/prefill", {
    method: "POST",
    body: { company_number: companyNumber },
  });

// ---------------------------------------------------------------------------
// Filings
// ---------------------------------------------------------------------------

export const listFilings = async () =>
  (await api<{ filings: Filing[] }>("/api/v1/filings")).filings;

export const getFiling = (filingId: string) =>
  api<Filing>(`/api/v1/filings/${filingId}`);

export const getFilingView = (
  filingId: string,
  options?: { type?: string; includePL?: boolean },
) => {
  const params = new URLSearchParams()
  if (options?.type) params.set('type', options.type)
  if (options?.includePL !== undefined) params.set('include_pl', String(options.includePL))
  const query = params.toString() ? `?${params.toString()}` : ''
  return api<FilingViewResult>(`/api/v1/filings/${filingId}/view${query}`)
}

/** Stores the wizard's current state as a resumable DRAFT filing. */
export const saveFilingDraft = (
  request: WebCT600Request,
  draftId?: string | null,
) =>
  api<DraftSaveResult>("/api/v1/filings/drafts", {
    method: "POST",
    body: { ...request, ...(draftId ? { draft_id: draftId } : {}) },
  });

/** Permanently removes a filing; the backend only allows DRAFT filings. */
export const deleteFiling = (filingId: string) =>
  api<void>(`/api/v1/filings/${filingId}`, { method: "DELETE" });

export const previewFiling = (request: WebCT600Request) =>
  api<DryRunResult>("/api/v1/filings/ct600", {
    method: "POST",
    body: { ...request, dry_run: true },
  });

export const submitFiling = (
  request: WebCT600Request,
  options: { idempotencyKey: string; fraudHeaders: Record<string, string> },
) =>
  api<SubmitResult>("/api/v1/filings/ct600", {
    method: "POST",
    body: { ...request, dry_run: false },
    headers: {
      "Idempotency-Key": options.idempotencyKey,
      ...options.fraudHeaders,
    },
  });

// ---------------------------------------------------------------------------
// API keys
// ---------------------------------------------------------------------------

export const listKeys = async () =>
  (await api<{ keys: ApiKeyInfo[] }>("/api/v1/keys")).keys;

export const createKey = (name: string) =>
  api<ApiKeyCreated>("/api/v1/keys", { method: "POST", body: { name } });

export const deleteKey = (id: string) =>
  api<void>(`/api/v1/keys/${id}`, { method: "DELETE" });
