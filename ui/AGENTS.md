# Dashboard UI agent guide

Rules for agents in `ui/` (`CLAUDE.md` imports this file), on top of root [`AGENTS.md`](../AGENTS.md); procedures live in the root `.claude/skills/` ([index](#skills-index)). The SPA (React 19, TypeScript 7, Vite, Redux Toolkit, Ant Design 6) has no backend logic; services, ports, scripts: [README.md](README.md).

## Repository map

- `src/features/<feature>/`: `clients/`, `components/`, `constants/`, `hooks/`, `models/`, `pages/`, `store/`, `utils/`; public surface `index.ts`. `src/features/shared/`: cross-feature code.
- `src/components/`: shared UI (`display/`, `layout/`, `animation/`, `error-boundary/`, `shared/`).
- `src/constants/` (via `index.ts`), `src/hooks/`, `src/interfaces/`, `src/utils/`: app-wide constants, hooks, interfaces, helpers.
- `src/api/` HTTP client; `src/store/` root store; `src/routes/AppRoutes.tsx` routes; `src/logging/` logger; `src/test/` harness; `src/App.tsx` global antd tokens.
- `src/styles/`: `index.css` (font, `color-scheme`, gutter), `antd.css` (surface-scoped antd overrides).
- `scripts/generate-licenses.mjs` writes `public/licenses.json` on build; `Dockerfile` and `nginx/` make the image.

## In this repo

- Root `AGENTS.md` → Working agreements (scope, comments, tests, strict gates, spelling, sub-agents) applies as is.
- A refactor keeps the behavior it moves (a refresh on section open); dropping it is a scope change, named as a follow-up.
- Headless only: no headed browser, extension or `npm run dev` (its `--open` starts the browser) unless asked.
- Commits follow [CONVENTIONS.md](../CONVENTIONS.md#commits-branches-prs): plain words, no AI formatting or agent references. Release notes keep only `feat`, `fix`, `perf`, `security`, `docs`.
- A code-review-graph older than your edits gets `build_or_update_graph` first (some versions add `_tool`).

## Architecture & feature folders

- Follow the surrounding patterns and naming; extend a shared component before building a sibling.
- Production code alone stays under the duplication bar (`npx jscpd src --ignore '**/*.test.ts,**/*.test.tsx,src/test/**'`). What two features need becomes one generic shared version (`useDeleteModal`, `AssignmentPanelBody`), never a copy.
- State: Redux Toolkit slices in a feature's `store/` only.
- A capability several features show (now or planned) gets its own feature folder (`insights/`); hosts import its `index.ts`.
- Never import another feature's internals; move shared code to a shared folder and update every caller.
- A component opening on a given choice takes it as a prop (`ImageCompare`'s `startPair`), never as reordered data.
- Loaders: `FullPageLoader` (pages), `ListLoader` (lists), `FancySpinner` elsewhere, never antd `Spin` or `LoadingOutlined`. Consecutive loaders look identical: no nested route `Suspense`, nothing during rehydration (`PersistGate loading={null}`), and a details page shows `FullPageLoader minHeight={HEADER_LAYOUT.MIN_HEIGHT}` until its record is known.
- A list page picks its state from the slice's `loaded` flag (passed to `PageLayout`), never `loading`; a page-sized empty state also sets `fullPageLoading`.
- A failed load renders `DataViewError`, never a card or a toast. Connectivity failures all show `CONNECTIVITY_CONSTANTS.UNREACHABLE`; `ListToolbar`'s `unreachable` disables its actions.
- Check "feature off" before "no data yet". A value missing for a known reason names it ("No pull seen"), never a bare dash.
- A resource is gone only on `error.normalized.isNotFound`, never any rejection.
- Custom failure text still shows the server's reason for an unmapped refusal (`serverMessage`).
- A fetching effect cancels on cleanup (`canceled` flag), then sets no state and toasts nothing.
- Toasts come from `App.useApp()` (`APP_CONFIGS.MESSAGE`), never static `message.config` or a per-toast `duration`.
- Pollers use `pollWhileVisible` in their effect, one per source (other consumers share its data). A state-dependent rate gets its own effect (`useApplicationDetails`); an unchanged answer keeps the old state object (`useDiscoveryStatus`).
- Server-sent events use `keepEventStream`, never `EventSource` or a URL token; 401 or 403 raises `SESSION_CHECK_EVENT`. Streams close while hidden (a port-forward puts every API on one origin, and browsers allow 6 HTTP/1.1 connections per origin), reconnect as the refetch, and poll while down (`useNotifications`); insights streams stay open.
- The session is auth's HttpOnly cookie; no JS touches a token. Requests use `src/api/client/instances.ts`; a raw `fetch` adds `credentials: 'include'`, plus `X-Requested-With` for a change. Signed in = `isSignedIn`; this device's session = `GET auth/sessions/self`. Only auth can clear the cookie, so logout clears local state only once auth answers; a failed one keeps the user signed in and shows a retry error.
- Permission checks (`usePermission`, `PermissionGate`) use the last known permissions, never `permissions.loading`; `ProtectedRoute` holds gated routes until `ready`. A refetch after an access change that reads as denied swaps the route for `NoPermissionCard`, unmounting the page and any open panel.
- A PATCH sends only changed fields, never a spread stored record (`{ ...user.status, phase }`): the exporter refuses service-only fields.
- Repeatable saves of one record run serially and store every answer for rollback (`useSaveThemePreference`).
- People show as usernames (`useUsernamesByIds`, `ActorDisplay`); raw ids only in a hover `title`.
- Clear a one-shot `navigate` state after reading it: `navigate(location, { replace: true, state: null })`.
- `AuthLayout` uses `useOutlet()`: `<Outlet/>` renders the incoming page inside the exiting card mid-animation.
- The rendered settings nav is `SettingsMenuItems.tsx`, not `SETTINGS_CONSTANTS.SECTIONS`.
- An nginx location with `add_header` repeats the server's full header set and serves its file without a `try_files` redirect.

## Constants & strings

- User-facing text, log messages and config values (thresholds, sizes, timeouts, storage keys, meaningful pixels) live in the feature's `constants/` or `src/constants/`, never inline.
- A literal in two or more files moves to shared constants; one used outside its feature moves to `src/constants/`.
- Help under a control stays short; more goes in a `Tooltip` (`trigger={KEYBOARD_TOOLTIP_TRIGGER}`) on an `InfoCircleOutlined` with `tabIndex={0}` and the text as `aria-label`.
- UI text never names internal vendors or tools (Kyverno): "the policy engine", or the effect.
- A label reused mid-sentence is lowercased where the sentence is built (`buildConfirmMessage`).

## Types

- No `any`, though lint only warns; existing ones are no pattern.
- Known typings: antd `Rule` from `antd/es/form`; DiceBear `Style<object>`; form values as an interface or `Record<string, unknown>`; request errors `ExtendedAxiosError`; actions `PayloadAction<T>`. No `ReturnType<typeof genericFn>` without type arguments.
- Shared interfaces in `src/interfaces/`, feature types in `models/`.
- Fallbacks (`?? []`, `|| ''`, `?.`) only on types that can be missing: elsewhere Codecov counts a dead partial branch.
- A flag map read key by key is typed `as const` (`MENU_TAGS`), never `Partial<Record<…>>` over another map's keys, which type-checks an entry no code reads.

## Styling & theme

### Colors and surfaces

- Colors come only from `DEFAULT_COLORS` (`src/constants/shared/colors.ts`; lint enforces). Status maps to `SUCCESS`, `DANGER`, `WARNING`, `INFO`, `NEUTRAL`; opacity via `withAlpha`, never `rgba()`. Add no keys.
- CSS reads `var(--color-<kebab-key>)` (set by `applyColorVariables()`), with alpha via `color-mix(in srgb, var(--color-…) N%, transparent)`.
- The page follows the theme; overlays are light in both. Pick the surface, then its palette:

  | Surface | Tokens | Traps |
  |---|---|---|
  | Page, cards, settings cards | `PAGE_BG`, `SURFACE_ELEVATED*`, `BORDER_ELEVATED`, `TEXT_PRIMARY`, `TEXT_SECONDARY`, `TEXT_MUTED`, `TEXT_DISABLED`, `CHIP_CUSTOM_BG` | `TEXT_PRIMARY` flips with the theme, so never on an accent fill (`PILL_TEXT`, `TEXT_ON_SURFACE`); dark `BORDER_SUBTLE` is darker than `BORDER_DEFAULT` |
  | Light: panels, modals, dropdowns, popovers, tooltips | `SURFACE_WHITE`, `SURFACE_SUBTLE`, `SURFACE_HOVER`, `SURFACE_BORDER*`, `TEXT_ON_SURFACE*`, `CHIP_ON_SURFACE_*` | Page text tokens render white on white |

  A wrong palette passes every check: if something "shows nothing", suspect white on white.
- Every light surface declares `color-scheme: light` (`.app-panel-surface`, `.auth-root[data-theme='light']`), or Chrome autofills white on white.
- A `settings` save spreads `getCurrentUser()`'s settings at save time (the theme changes from any page). New page colors go in both `PAGE_COLORS` sets and `DEFAULT_COLORS`; only `switchPage` animates a theme switch.
- Status text or icons on the page use the `*_TEXT` tokens; fills, dots and pills keep plain ones.
- A shared control on both surfaces reads a `BUTTON_COLORS` `var()` re-pointed by `.app-panel-surface`, never a `light` prop. Portals use light tokens directly.
- Pills are `<Tag color={getPillColor(accent)}>`, varied only by `TAG_CLASS` modifiers, never call-site styling; pill rows set `align-items`.
- Status → color mappings live only in `STATUS_COLORS`.
- One meaning per color (user decision). Teal (`SUCCESS`): logo, primary actions, success; selection and decoration are neutral, except the green "New" tag. Red (`DANGER`): down, failed, refused, incident. Amber (`WARNING`): degraded, drifted, pending, "Beta" tags (a sidebar `MENU_TAGS` tag fades with its label). Scheduled, in progress: `NEUTRAL`.
- Red is never text on the dark page (under 4:1): a red dot or icon beside `TEXT_PRIMARY` (`INCIDENT_DOT_STYLE`, `CloseCircleFilled`).
- Headings skip no level and are styled inline: h1 page title; h2 `SettingsCard` and `PAGE` empty-state titles; h3 `SettingsSubsectionHeader` and `SECTION` empty-state titles.
- Empty states: antd `Empty` with an `EMPTY_CLASS` (`PAGE`, `PANEL`, `SECTION`), icon in `image`, title and text in `description`, buttons as children. A page-ending `PAGE` empty state centers in the content pane, at least 24px below the list toolbar.
- No button box-shadow unless asked.
- Detail: `visual-and-layout-changes` → Theme, Colors, Pills.

### Ant Design theme

- Theme antd via `App.tsx`'s `token` and `components`, reusing existing tokens.
- No `ConfigProvider` around a single control (it loses `controlHeight`). Nested providers exist only for the panel surface (`PANEL_THEME`, `OVERLAY_THEME`) and auth pages.
- Base colors go in the root `token`. One focus ring color per surface (`TEXT_SECONDARY` page, `TEXT_ON_SURFACE_MUTED` light). No `colorText` on a component spanning surfaces (`Select`). Every date or time picker (raw `TimePicker` too) passes `DATE_PICKER_POPUP_CLASS` and keeps brand-green selection (user decision).
- antd's CSS-in-JS loads first, so our equal selector wins and a deeper antd one beats it. Fix the token first; CSS goes in `antd.css` by surface, starting from `#root` (app, panels) or `:root` (portals) to beat deeper selectors, never `!important`.
- Reuse `src/styles/` classes (`form-item-compact`, `no-asterisk`, `manifest-code`, `tk-scroll-hidden`) before adding one.

### Fonts, sizing and scales

- Control height, radius and font size come from `controls.ts` and `TOOLBAR_CONTROL`: change constants, not components. `size="small"` is the one compact step; no `size="large"`, inline `height` or nested `ConfigProvider` on form controls. Inline `fontFamily` does nothing in `#root`; monospace uses `MONOSPACE_CLASS`.
- Inline values use the scales: `FONT_SIZE`, `FONT_WEIGHT`, `LINE_HEIGHT`, `SPACING`, `RADIUS`, `MOTION`, `Z_INDEX` (the one stacking order; header 100 stays below the panel backdrop 1000). Off-scale values stay literal with a one-line reason. antd tokens stay in `App.tsx`.
- Spread, never rebuild, the composites: `SECTION_LAYOUT.SUBTLE_DIVIDER` and `HAIRLINE.<token>` borders, `STATUS_DOT`, `UNSTYLED_BUTTON` (keeps the focus ring, unlike `all: 'unset'`).
- Settings cards share one spacing scale (`SETTINGS_CONSTANTS.CONTENT`, user decision):

-4 title or label to its description (`CARD_TITLE_TO_DESCRIPTION_GAP_PX`, only under text: 0 under a pill row); 4 label to control, control to error or hint, toggle to what it reveals (`FORM_LABEL_GAP`); 12 field to field, heading to content, last field to actions (`FIELD_GAP`); 24 group to group (`GROUP_GAP`); 20 card to card (`GAP_BETWEEN_CARDS`). Build cards from `SettingsField`, `SettingsToggle`, `SettingsStack`, with no inner dividers; inline load failures are `FieldError`s.
- Detail: `visual-and-layout-changes` → Fonts and Sizes.

## Tables & lists

- Sort, group and paginate client-side over the loaded, filtered set (`useSortState`, `sortData`, `generateColumn`); never send sort or group params.
- One fact per column; no table wider than its box (`scrollWidth` vs `clientWidth`).
- A Home box keeps one element type in every state (`SummaryBox` with an empty child), or data arrival remounts it and drops focus.
- Everything else: `list-and-table-pages`.

## Panels & forms

- Side panels use `SlideOutPanel` (`contentOnly` for non-forms), `AnimationWrapper` or `FilterPanel`, never a hand-built frame; contents use the light palette.
- An edit panel mounted per open owns its form (`Form.useForm` inside); a page-owned form resets before the fields exist and merges in the previous record. Change checks compare only registered fields.
- `SlideOutPanel` closes when `onSubmit` resolves: a handler showing its own error rethrows, shows it once and leaves the slice's `error` alone. Submits while `disabled` are dropped, Enter included.
- Dialogs use `BaseModal`, confirmations `ActionConfirmModal`: no raw antd `Modal`, hand-styled frame, modal motion or mask blur.
- A role or group list without read access shows a no-access card instead of its field; its panel hides search, toggles and filter and disables submit, or Save sends an empty selection that removes every assignment. Such panels set `listScope` (and `aboveCaller` when blocking removals above the viewer) in their `describeAssignmentPanel` entry.
- A selection list showing a message instead of options keeps its field registered (`<Form.Item name noStyle />`, as `RoleList`), or it drops out of `Form.useWatch` and the submit. A search box never submits its form (`SearchInput` stops Enter).
- A confirm over an expanding panel offsets from `panelWidth`, not the collapsed constant.
- A fix in a shared list or control is tested in every panel hosting it, inside the assignment contract or not.
- Everything else: `side-panels-and-forms`.

## Layout & responsiveness

- Measure, don't guess: compact modes read the container width (`useElementWidth`); viewport queries only for window-dependent behavior.
- Pages scroll in the content pane (`APP_CONFIGS.LAYOUT.CONTENT_ID`), never the window.
- A control that can't apply to the data is not rendered (one version: no compare button); one awaiting a choice the user can still make is disabled with a hint (user decision).
- No layout shift: widths never depend on changing content, no placeholder later widens, optional flex children render conditionally.
- Detail: `visual-and-layout-changes`; toolbar position: `list-and-table-pages`.

## Testing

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

## Logging

- Log via the project logger (`import logger from '<relative path>/logging'`), never `console.*`; `no-console` is an error outside `src/logging/**`.
- Browser debug output: `localStorage.setItem('loglevel', 'debug')` and reload, or `DEFAULT_LOG_LEVELS.DEVELOPMENT` in `src/logging/levels.ts`.

## SonarCloud rules

Don't reintroduce these; a rule with a core ESLint equivalent is enabled in `eslint.config.mjs`.

- Regex: no nested or overlapping quantifiers (root `AGENTS.md`; S5852, S8786); prefer string methods and prove a rewrite matches the same groups. `\d`, not `[0-9]` or `[\d]` (S6353, S6397); `[cm]`, not `(c|m)` (S6035).
- `sort()`/`toSorted()` take a comparator (S2871): `localeCompare` for read text, `(a, b) => a - b` for numbers, `compareCodeUnits` for keys and equality checks and generated files (`localeCompare` equates some distinct strings).
- `Number.parseFloat`, `parseInt`, `isNaN` (S7773); `replaceAll` for literal global replaces (S7781).
- Inline `svg`: `aria-hidden` as decoration, else `role="img"` and `aria-label` (S1077).
- `Dockerfile`: root `AGENTS.md` → Images (S6505, S6504); nginx owns only paths it writes at runtime.
- A self-handling async helper returns `void` and ends in `.catch` (S9383); never `void somePromise` (S3735).
- No new `!important` (S9423): use an antd part's inline `style`, or a `#root`/`:root` selector. Only rules beating inline styles keep it (focus rings over `all: unset`, the `#root *` font, `.manifest-code`, sidebar-drag and theme-switch `transition: none`); an inline style they override is dead, delete it.
- Keyboard-reachable tooltip text is a `<button type="button">` with `TOOLTIP_TEXT_BUTTON` and `KEYBOARD_TOOLTIP_TRIGGER`, not a `tabIndex` span (S6845).
- No nested ternaries (S3358); one import per module (S3863); `Set` for membership lists (S7776); a named `renderX` const for JSX prop functions not named `render*` (`popupRender`, `optionRender`, `quickFilter`, `trigger`; S6478).
- Cognitive complexity: new or modified functions stay at 12 or less (Sonar flags 15, S3776; measure per `verify-ui-change`, no lint enforces it). Extract helpers, child components or a `let body`. Nesting at most five deep (S2004): store a component as `{ Controls }`, not via a `() => loaded` updater.
- Narrow `unknown` or objects before `String()` or templates (S6551); catch parameters are `error` or `err` (S7718).
- Modern idioms: `a?.b !== x` (S6582), `??` (S6606), `.at(-1)` (S7755), `Date.now()` (S7759), `.includes` (S7765), `.map(String)` (S7770), one multi-item `push` (S7778), default parameters (S7760), `Array.from(str, fn)` (S7747), `RegExp.exec()` (S6594), `String.raw` (S7780); no `?? {}` before a spread (S7744) or length check before `some`/`every` (S7745).
- No redundant union members (S6571), `?:` with `| undefined` (S4782) or single-child fragments (S6749); props `Readonly<…>` (S6759); `[x, setX]` pairs (S6754); `useReducer` forces re-renders.
- `while` for loops not testing a counter (S1994); no duplicate function bodies (S4144) or nested template literals (S4624); remove no-ops, never `void state` (S3735) or unread props (S6767).
- Keys use identity (id, offset), not the index (S6479).
- Native elements over ARIA roles (S6819, S6847, S6848): the panel frame is `<dialog open>` reset by `SLIDE_OUT.PANEL`; compare native looks in Chromium and Firefox. A click-stopping wrapper is `role="none"`; clickable rows holding controls follow `list-and-table-pages` → Clickable rows and cards.
- `await` in a loop only when steps depend on each other (S9382, the stream's reconnect backoff); else `Promise.all`.

## Verification & done criteria

- `npm run check-all` after each change set; `npm run check-all-and-build` (the CI gate) before handing off, zero errors (`verify-ui-change`).
- Root `AGENTS.md` → Gates stay strict covers `eslint-disable` and config bypasses (`eslint.config.mjs`, `tsconfig.json`, `.prettierrc`).
- Add no warnings; fix prettier ones in touched code only.
- A page from an approved mock matches it element by element: add missing API fields to the backend read, and compare headless light and dark screenshots before handing off.
- Done: surrounding structure followed; strings and config only in `constants/`; no new `any`, `console.*`, dead or commented-out code, unused imports or TODOs; complexity target met; new logic tested.

## Skills index

UI skills, described in root `AGENTS.md` → Skills index: `verify-ui-change`, `visual-and-layout-changes`, `list-and-table-pages`, `side-panels-and-forms`.
