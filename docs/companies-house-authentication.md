# Companies House filing authentication

How `POST /filings/ch-accounts` authenticates to Companies House, and how an
operator obtains the credential the server needs.

## Key fact: the filing request carries no CH credentials

Companies House authentication is a **server-side** concern, the same way the
Government Gateway credentials belong to the CT600 request. The difference:
CT600 authenticates per-request with credentials in the body, while Companies
House authenticates with a single OAuth bearer token held by the server
(`CH_FILING_ACCESS_TOKEN`). The API caller only ever sends their Kea API key.

```
Caller ──(Kea API key)──► Kea server ──(OAuth bearer token)──► Companies House
```

Consequences:

- **Dry runs work without any CH credentials** — nothing is transmitted, so the
  token is never consulted.
- **Submissions fail closed** with `503 ch_submission_unavailable` when the
  server has no token configured.
- The token belongs to one Companies House presenter/user, so every filing this
  server transmits is attributed to that presenter.

## How the bearer token is obtained

Companies House issues OAuth 2.0 access tokens via the standard
authorization-code flow. A token is minted for a **Companies House user account
**who has been authorised to file for the relevant company(ies).

### 1. Developer setup (done once per application)

1. Register an application on the
   [Companies House Developer Hub](https://developer.company-information.service.gov.uk/).
2. Create an **OAuth web client** for the application. This yields a
   `client_id` and `client_secret` — store the secret securely; the web server
   must be configured with this pair.

### 2. User authorization (done once per presenter, or when scopes change)

1. The server redirects the user's browser to the Companies House
   `/oauth2/authorise` endpoint, carrying the `client_id`, the requested
   **scopes**, and a registered `redirect_uri`.
2. The user signs in with their Companies House account. If any requested scope
   names a specific company, the user is also prompted for that company's
   **authentication code** (the "Company PIN").
3. The user grants permission for the application to act on their behalf.
4. Companies House redirects back to the `redirect_uri` with a one-time `code`
   query parameter.

### 3. Token exchange (server-to-server, not in the browser)

1. The server POSTs the `code`, `client_id`, `client_secret` and
   `grant_type=authorization_code` to the Companies House `/oauth/token`
   endpoint.
2. On success Companies House returns an `access_token` and a `refresh_token`.
3. The `access_token` is what the filing client sends as
   `Authorization: Bearer <access_token>` on every Companies House call
   (create transaction, confirm company, set package type, upload, close,
   poll).

### 4. Refresh

Access tokens expire. When one does, the server re-POSTs to `/oauth/token` with
`grant_type=refresh_token` to obtain a new access token from the stored refresh
token. `CH_FILING_ACCESS_TOKEN` should be updated with the fresh value.

Companies House publishes an
[example third-party test harness](https://github.com/companieshouse/third-party-test-harness)
showing the full flow.

## Server configuration

| Env var                   | Meaning                                                        | Required |
| ------------------------- | -------------------------------------------------------------- | -------- |
| `CH_FILING_ACCESS_TOKEN`  | OAuth access token from the presenter's authorization flow     | For submissions |
| `CH_FILING_URL`           | Companies House API base (defaults to live)                    | No       |
| `CH_FILING_UPLOAD_URL`    | Accounts zip upload/validation endpoint                        | No       |

- Point `CH_FILING_URL` at the **sandbox** base while testing
  (`https://api-sandbox.company-information.service.gov.uk`) and at the **live**
  base for production. The token must come from the matching environment — a
  sandbox-issued token will not work against the live API and vice versa.
- With `CH_FILING_ACCESS_TOKEN` unset, submissions are disabled and previews
  keep working.

## Request lifecycle once the token is configured

1. Create a transaction (`POST /transactions`).
2. Attach the accounts-filing resource and confirm the company
   (`PUT .../accounts-filing/company/{number}/confirm`).
3. Declare the package type (`uksef`) and upload the packaged accounts.
4. Close the transaction (`PUT /transactions/{id}`) — the filing becomes
   immutable.
5. Poll `GET /transactions/{id}` until Companies House accepts or rejects.

Each step is recorded on the Kea filing as `ch_status`, and the Companies House
transaction reference surfaces as `ch_submission_number` via
`GET /filings/{filing_id}`.
