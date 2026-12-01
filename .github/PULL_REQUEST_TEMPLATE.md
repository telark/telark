## What

<!-- What does this change do, and why? Link the issue it closes. -->

Closes #

## Type

- [ ] Feature
- [ ] Fix
- [ ] Refactor / chore
- [ ] Docs
- [ ] Chart / infra

## Checklist

- [ ] The change is scoped: every changed line traces to the goal above.
- [ ] `make lint` passes (golangci per service, zero errors; no `//nolint` workarounds).
- [ ] `make test` passes.
- [ ] Chart changes: `make helm-lint` is clean, `helm template` renders, and `make values-docs` shows no drift.
- [ ] UI changes: `npm run check-all-and-build` passes in `ui/`, and screenshots are attached for visible changes.
- [ ] No chart or service version bumps; no `replace` directives.
- [ ] Docs updated if behavior or values changed.

## Notes for reviewers

<!-- Anything non-obvious: tradeoffs, follow-ups, migration/upgrade impact. -->
