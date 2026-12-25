<!-- Found a security issue? Don't open a pull request: report it privately (https://github.com/telark/telark/blob/main/SECURITY.md). -->

## Summary

<!-- What changes and why, in a few sentences. Add tradeoffs or follow-ups reviewers should know. -->

Closes #

## How it was tested

<!-- Commands, Kubernetes version or local cluster, manual steps. -->

## User impact

<!-- Breaking change, upgrade step, new or changed chart value, CLI flag or API field. Write "None" if there is none. -->

## Screenshots

<!-- UI changes only: before and after. Delete this section otherwise. -->

## Checklist

- [ ] One focused change, with [Conventional Commit](https://github.com/telark/telark/blob/main/CONVENTIONS.md#commits-branches-prs) messages
- [ ] New or changed code has tests, and `make lint` and `make test` pass
- [ ] Docs updated for any user-facing change
- [ ] Chart changes: `make helm-lint`, `make helm-validate` and `make values-docs` are clean
- [ ] UI changes: `npm run check-all-and-build` passes in `ui/`
- [ ] No version bumps or `replace` directives
