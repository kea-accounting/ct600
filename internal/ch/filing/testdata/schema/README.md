# Test schemas

Companies House XML schemas, vendored so the test suite can validate generated
messages offline.

## Provenance and licence

Fetched from `github.com/cybermaggedon/companies-house-filing`, which is licensed
**GNU General Public License v3.0**. The files are unmodified copies:

- `Egov_ch-v2-0.xsd` — from that repo's `schema/` directory
- `CompanyData-v3-4.xsd` — from that repo's `schema/` directory

This repository has no top-level licence file, so vendoring GPL-3.0 material is an
open question for whoever owns licensing for the project. The underlying schemas
are Companies House's own published interface definitions, but the copies here
came from a GPL-3.0 distribution. If that is a problem, delete this directory:
`TestEnvelopeValidatesAgainstXSD` skips when `xmllint` or the schema is absent, and
no other test depends on it. Fetching the schemas from
`http://xmlgw.companieshouse.gov.uk` at test time is the alternative, at the cost of
a network dependency in the test suite.

## Why only these two

`CompanyData-v3-4.xsd` `xsd:include`s three further files (`baseTypes-v3-5.xsd`,
`RegisterBaseTypes-v1-0.xsd`, `PSCBaseTypes-v1-2.xsd`) that are not published in
the upstream repository, so the company data schema cannot be used for validation
offline. The envelope schema `Egov_ch-v2-0.xsd` is self-contained — its only
import, for XML digital signatures, is commented out — so it is the one that
actually validates here.

`Egov_ch-v2-0.xsd` declares `Body` as `xsd:any processContents="lax"`, so an
envelope carrying any body document validates. That is exactly the property the
test relies on: it proves the envelope itself — element order, namespaces and
`xsi:schemaLocation` — is correct, independently of which operation is being sent.