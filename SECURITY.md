# Security Policy

## Reporting a vulnerability

Report security vulnerabilities privately to
**security@axiovexsystems.com**. Do not open a public issue for a
vulnerability, and do not include a SAM.gov API key (yours or anyone
else's) in a report.

Please include what you found, the version or commit it affects, and the
steps to reproduce it. We aim to acknowledge reports within two business
days.

## Supported versions

| Version | Supported |
| --- | --- |
| 0.1.x | Yes |

## Security model notes

- The scanner reads public SAM.gov notices. It holds no SAM.gov login and
  takes no action in SAM.gov.
- The only secret the software handles is the operator's own SAM.gov API
  key. By design it reaches a request only inside the transport module
  (connector credential exchange, or the `SAM_GOV_API_KEY` environment
  variable) and never appears in code, logs, output, or the seen ledger.
  A report that the key leaks anywhere is a vulnerability; report it as
  above.
- The seen ledger contains public notice metadata only (IDs, titles,
  deadlines). It holds no credentials and no personal data.
