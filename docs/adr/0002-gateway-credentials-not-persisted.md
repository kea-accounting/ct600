# Government Gateway credentials are collected per filing and never stored

Every CT600 submission needs the company's Government Gateway User ID and password, which authorize a legally binding filing. We decided to collect them at submission time and never persist them — not encrypted, not in the database, not in logs.

## Considered Options

- Store encrypted against the Company: one less field per filing, but makes the platform a honeypoint for credentials that authorize tax filings, with breach blast radius and key-management obligations that don't yet exist.

## Consequences

Users re-enter credentials once per filing (tolerable: filings are yearly per company). Any future partner/white-label flow that needs stored credentials must revisit this decision explicitly rather than work around it.
