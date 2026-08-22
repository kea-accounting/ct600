# WorkOS is the single authority for identity and API keys

The platform needs user sign-in, tenancy, and machine API keys. We decided that WorkOS owns all three: AuthKit hosted sign-in for users, one auto-provisioned Organization per user for tenancy, and WorkOS-issued org-scoped API keys validated at request time. Our Postgres stores only domain state (companies, filings) and never credentials, users, or keys.

## Considered Options

- Own users/keys tables in Postgres: full control, but rebuilds validation, MFA, and splits billing (credits live in WorkOS org metadata) from keys.
- WorkOS for identity only, own API keys table: two sources of truth for authorization; key validation already depends on WorkOS, so this adds a second path to maintain.

## Consequences

Key validation, credits gating, and provisioning depend on WorkOS availability and API shape (the validation response's `owner` nesting already changed once). The backend proxies key CRUD; the raw key value exists only in WorkOS and is shown exactly once at creation.
