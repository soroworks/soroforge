# Audit and deployment workflow features

The deployment workflow records failed deploy and upgrade attempts and exposes
them through the existing history tooling. History exports support CSV for
audits and spreadsheets, including the actor, contract ID, and source commit.
Formula-like text cells are prefixed with an apostrophe to prevent spreadsheet
formula evaluation. When a build command is configured, it runs before artifact
resolution and deployment so a stale WASM file cannot be published.

These features are independent of the network target and preserve the existing
confirmation, authorization, and failure redaction rules.
