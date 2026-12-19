## What this changes

<!-- One or two sentences. Link the issue: "Closes #123". -->

Example:

```text
Adds a `--dry-run` flag to `soroforge upgrade` so CI can preview an upgrade
without submitting a transaction.

Closes #123
```

## How it was tested

<!-- The tests you added, and anything you ran by hand. -->

Example:

```bash
make check
go test ./internal/deploy -run TestUpgradeDryRun
```

## Checklist

- [ ] `make check` passes locally (gofmt, vet, tests)
- [ ] New behaviour has tests that need neither a network nor a database
- [ ] README / `.env.example` updated if a flag, variable or output changed

Example of a completed checklist:

```text
- [x] `make check` passes locally (gofmt, vet, tests)
- [x] Added a test that needs neither a network nor a database
```
