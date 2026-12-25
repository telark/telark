---
name: verify-ui-change
description: Use before reporting any dashboard UI (`ui/`) change as done, or when type-check, lint or the build fails. Holds the done criteria, runs the repo's checks and covers what they miss. Its `references/sonar-rules.md` holds the SonarCloud rules to read before writing UI code.
---

# Verify a UI change

Goal: the change passes the same gate telark's CI and UI build run on `ui/`, and anything the checks can't see is either verified another way or named as still open. Run every command from `ui/`; paths are relative to it.

## Done criteria

- `npm run check-all` after each change set; `npm run check-all-and-build` (the CI gate) before handing off, zero errors (`verify-ui-change`).
- Root `AGENTS.md` → Gates stay strict covers `eslint-disable` and config bypasses (`eslint.config.mjs`, `tsconfig.json`, `.prettierrc`).
- Add no warnings; fix prettier ones in touched code only.
- A page from an approved mock matches it element by element: add missing API fields to the backend read, and compare headless light and dark screenshots before handing off.
- Done: surrounding structure followed; strings and config only in `constants/`; no new `any`, `console.*`, dead or commented-out code, unused imports or TODOs; complexity target met; new logic tested.

## SonarCloud rules

Read [references/sonar-rules.md](references/sonar-rules.md) before writing any UI code.

## Commands

```sh
npm run check-all            # tsc --noEmit, then eslint .
npm test                     # the tests, once (npm run test:coverage adds the 40% floor)
npm run check-all-and-build  # check-all, the tests with coverage, the duplication check, then generate:licenses and vite build (the pipeline gate)
```

Run `check-all` after every change set and `check-all-and-build` before handing off. The bar is zero errors. `check-all-and-build` is what CI (the `ui` job of telark's `.github/workflows/ci.yaml`, on every pull request that changes `ui/`) and `build-images.yaml` run, through the shared `ui-gate` action.

## Fixing failures

- Fix the code, not the rule: no `eslint-disable` comments, no `--no-eslintrc`, `--config` or `--rule` flags, no edits to `eslint.config.mjs` that relax a rule (such as `no-console`). The checked-in config is what CI runs: read it when output is unclear.
- Prettier findings are auto-fixable warnings: run `npx eslint --fix <files you touched>`. `npm run lint:f` and `npm run format` rewrite the whole repo, which breaks the surgical-change rule. If one edited line makes prettier want a whole block reflowed (a `memo(({ … }) =>` signature pushed past `printWidth` 100 re-indents the entire component), shorten that line instead of accepting hundreds of whitespace-only hunks.
- `@typescript-eslint/no-explicit-any` is only a warning, so a new `any` passes `check-all`: check your diff for `any` and give it a real type (`ui/AGENTS.md` → Types lists the known ones).

## Debug output

- Browser debug output: `localStorage.setItem('loglevel', 'debug')` and reload, or `DEFAULT_LOG_LEVELS.DEVELOPMENT` in `src/logging/levels.ts`.

## Build side effects

The build scripts regenerate the tracked `public/licenses.json` from the installed runtime dependencies, so expect it in the diff only when dependencies changed. `dist/` is build output and is git-ignored.

## Cognitive complexity

No repo check measures S3776, so measure what Sonar will: eslint-plugin-sonarjs's `cognitive-complexity` rule, installed in a scratch folder and run with a scratch flat config (`eslint --no-config-lookup -c <config>`, `settings: { sonarRuntime: true }` to list every increment), never as a dependency or in `eslint.config.mjs`. It scores each function on its own: a callback, a `useMemo` body or a hook inside a component counts apart, so a component's score is the ternaries, `&&` and `||` runs and `if`s in its render. Before choosing what to move out, read which of those branches `coverage/lcov.info` already hits: every moved line is a patch line (`ui-tests`), and a branch no test reaches needs a test first.

## What the checks don't cover

- Rendering, colors, sizes and layout: follow the `visual-and-layout-changes` skill and look at headless screenshots of the result, or ask the user for a screenshot.
- Behavior against real data needs the backend services running (`ui/README.md` → Develop). Headless runs are allowed and expected. Don't start `npm run dev` or open a headed browser window unless the user asks, because `dev` opens the system's default browser (`--open`) and takes over their screen. Ask the user to exercise the change, or say what remains unverified.
- Docs: if the change alters something `ui/README.md` states (scripts, main areas, services, ports, conventions), update it in the same change.

## Report

Say which commands ran and their result, and list anything still unverified, such as visual checks waiting on a screenshot.
