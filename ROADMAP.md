# Helm Drift Roadmap

This is a working backlog, not a release schedule.

## Shipped

- [x] Add the experimental `--diff-backend=go` for local charts and installed releases. The comparison needs neither the `kubectl` executable nor system `diff`. Local chart rendering still uses Helm, and custom diff tools remain opt-in.
- [x] Keep `kubectl` as the default backend, with no automatic fallback. Collect comparison results in [Discussion #67](https://github.com/nikhilsbhat/helm-drift/discussions/67).
- [x] Add `--show-secrets` as an opt-in. Secret values are masked by default.
- [x] Improve table summaries with a consistent `DRIFT` column, resource and release counts, a `DRIFT STATUS` footer, and the original red/green colors.
- [x] Add the table-only `--drift-only` filter. It hides clean rows without changing summary counts.
- [x] Document existing exit codes and update CLI help and completion. Default text output exits `1` on drift unless `--disable-error-on-drift` is set. Completed table, JSON, and YAML checks exit `0` on drift. No separate `--exit-on-drift` flag is planned.

## Reliability and Diagnostics

- [ ] Fix the potential `helm drift all --limit-threads` hang when a release worker fails. Add a regression test with a small concurrency limit.
- [ ] Remove full subprocess environment dumps from debug logs. Log the backend, resource, namespace, and failure stage instead.
- [ ] Add backend parity tests for unchanged and missing resources, HPA scaling, CRDs, admission mutations, and Secret masking. Include the Traefik case. Use the results and community feedback to decide when Go can become the default and `kubectl` an explicit fallback.
- [ ] Report partial failures: retain successful results, identify failed releases by name and namespace, and exit nonzero when any check fails. Preserve compatibility for JSON and YAML consumers.
- [ ] Explain failures by cause: RBAC denial, unsupported dry-run webhook, missing API type, or apply conflict.

## Feature Backlog

- [ ] Let `helm drift all` select releases by Helm release labels. Apply the selector to release metadata, not to labels on the Kubernetes resources managed by the release.
- [ ] Add Go-only resource-scoped field ignores via `--ignore-fields-file`. Support exact API version, kind, namespace, and name matches, with multiple JSON Pointer paths per rule. Apply ignores to both comparison copies after the dry-run. Reject invalid paths or rules targeting identity fields, report unmatched rules without logging values, and never let ignores hide a missing resource. Defer wildcards and list selectors.
- [ ] Add explicit `--config` loading for backend selection, filters, and ignore rules. CLI flags take precedence.
- [ ] Distinguish `MISSING` from `CHANGED` in detailed and structured output without cluttering the table.
- [ ] Add opt-in detection of unexpected live resources. Distinguish resources with confirmed release ownership from candidates. Never delete resources.
- [ ] Improve CI reports with stable ordering and separate counts for checked, drifted, skipped, and failed entries. Distinguish an empty scan from a clean scan. Version any new structured report format.
- [ ] Show the Helm release revision used and clearly label comparisons against historical revisions.
- [ ] Separate upgrade impact from existing drift. Given an installed release and a candidate chart, report differences between the live cluster and the installed manifest separately from changes introduced by the candidate chart. Use the report for pre-upgrade review without applying changes.
- [ ] Summarize changed field paths before the full diff without exposing masked Secret values.
- [ ] Keep input manifests in memory on normal Go runs, while preserving explicit file retention and the temporary files custom diff tools need.
- [ ] Check long-name wrapping in narrow terminals. Keep the existing table layout and red/green contrast.

## Suggested Order

1. Fix the worker hang and remove unsafe debug logging.
2. Build the backend parity suite before changing the default.
3. Pair resource-scoped field ignores with reusable configuration.
