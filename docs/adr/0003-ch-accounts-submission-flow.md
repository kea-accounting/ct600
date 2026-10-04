# Status: Superseded

Companies House does not publish a public API for filing annual accounts (the
Manipulate Company Data (API Filing) suite covers only transactions, registered
office address, registered email address and insolvency). The ch-accounts
submission flow described here was removed; Kea filed only with HMRC.

Superseded by ADR 0004. Companies House does run the Software Filing gateway for
approved software filers, which is the route now used. The transactions model
below is withdrawn, not reinstated.

# Companies House accounts filing: transactions model with a configurable upload hop

`POST /filings/ch-accounts` submits annual accounts to Companies House through their public filing contract: create a transaction (`POST /transactions`), attach the accounts-filing resource (`PUT .../accounts-filing/company/{number}/confirm`), declare the `uksef` package type, upload the packaged accounts, close the transaction (`PUT /transactions/{id}`), then poll `GET /transactions/{id}` for accept/reject. Auth is an OAuth bearer token from a Companies House presenter account (`CH_FILING_ACCESS_TOKEN`), never the public-data API key. The upload hop is the exception: Companies House does not publicly document the zip upload endpoint of their accounts-filing service, so it sits behind `CH_FILING_UPLOAD_URL` with the assumed multipart contract (transaction/filing IDs + zip of iXBRL XHTML + metadata sidecar) until verified against a real CH environment. The whole path fails closed with `ch_submission_unavailable` when credentials are absent, keeping previews unaffected.
