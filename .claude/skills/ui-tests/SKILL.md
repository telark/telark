---
name: ui-tests
description: Use when writing, changing or fixing any test in `ui/` (`*.test.ts`, `*.test.tsx`, `ui/src/test/`), or when UI coverage or the duplication check fails.
---

# UI tests

Paths relative to `ui/`.

Vitest on jsdom with Testing Library, user-event, MSW and V8 coverage. `npm run test:coverage` enforces a 40% floor; `npm run check:duplication` fails above 0.5% duplicated lines, in `src` and in tests alone.

- Test what users see and do: query by role, label or text, act through `user`, assert the screen or the requests. No state, hook-internal or class-name assertions, no snapshots.
- Mock only the network and missing browser APIs, never axios, clients, hooks or slices. Declare endpoints with `src/test/api.ts` (`mockEndpoint`, `mockList`, `mockServerError`, `mockNetworkError`, `mockPendingEndpoint`, `mockHeldEndpoint` to land an older answer after a newer one…) and check its `calls`; undeclared endpoints fail.
- `renderApp` and `renderAppHook` give the real store, a router, antd's `App` and an Owner seed (`permissionsSeed(level, deny)`); assert navigation with `currentLocation()`. They skip `useAppliedTheme` (see `ThemeToggleButton.test.tsx`).
- Reuse `src/test/contracts/`, `createFactory`, `src/test/antd.ts` (`clickButton`, `fillFields`, `selectOption`, `findDialog`, which unnamed returns the newest dialog…) and `src/test/helpers/`. Data-only variants share one `it.each`; a flow two features share becomes a shared helper or contract.
- antd-forced DOM access (a Select portal) lives in `src/test/`; `eslint-plugin-testing-library` bans it, unawaited events and `container` queries in `*.test.*`.
- Expected text comes from the feature's constants.
- antd icons add their `aria-label` to a button's name ("search Search"): `clickButton` handles it, raw `getByRole` needs a regex.
- A control added to the header or sidebar gets a test mounting that layout and checking its place (`Header.test.tsx`). Sidebar items are tested expanded, collapsed and on the phone rail (`matchMedia` spy on `SIDEBAR_LAYOUT.FORCE_COLLAPSE_QUERY`).
- Chart tests mock `@ant-design/plots` and fire the `ResizeObserver` (`CompareCharts.test.tsx`).
- Tests use in-cluster URLs (`__IN_CLUSTER__`); `setLayoutWidth` exercises compact layouts.
- Tests sit beside their source as `Name.test.ts(x)`. No sleeps: `findBy*` or `waitFor` on something only the awaited answer sets; fake timers only for time the code owns.
- Lines a refactor moves or reindents are patch lines: cover every branch moved. Delete unreachable branches, with the reason; a branch only a bug reaches is named as a follow-up. In `coverage/lcov.info`, a changed line counts only when its `DA` and every `BRDA` are above 0 (Codecov scores an unhit branch as partial).
