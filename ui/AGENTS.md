# Dashboard UI agent guide

Instructions for coding agents in `ui/` (`CLAUDE.md` only imports this file). Telark's root `AGENTS.md` applies here too; this file adds only the UI rules. Procedures and detail live in the repository's root `.claude/skills/<name>/SKILL.md`, and the [skills index](#skills-index) says when each applies.

The operator-facing SPA for telark (React 19, TypeScript 7, Vite, Redux Toolkit, Ant Design 6), with no backend logic of its own. Backend services, dev ports, scripts and contributing: [README.md](README.md).

## Repository map

| Path | Contents |
|---|---|
| `src/features/<feature>/` | One folder per feature: `clients/`, `components/`, `constants/`, `hooks/`, `models/`, `pages/`, `store/`, `utils/` as needed, public surface in `index.ts` |
| `src/features/shared/` | Constants, retry logic and utils shared by features |
| `src/components/` | Shared UI: `display/` (table, toolbar, panels, views, buttons, `card/`, `details/`…), `layout/` (header, sidebar), `animation/`, `error-boundary/`, `shared/` (`DataViewError`, `NoPermissionCard`, `PageContainer`) |
| `src/constants/` | App-wide constants, re-exported from `index.ts`: `shared/colors.ts` (palette, pills), `layout/` (controls, buttons, panels, header, sidebar), `rest/`, `store/`, `pages/`, `config/` |
| `src/hooks/` | `layout/` (`useElementWidth`, `useMediaQuery`…), `panel/` (`useScrollLock`, `useSlideOutPanelForm`) and `useUsernamesByIds` |
| `src/interfaces/` | Shared prop and config interfaces (`layout/toolbar.ts`, `layout/panels.ts`, `layout/page.ts`…) |
| `src/utils/` | Shared helpers, including `layout/sort` (`useSortState`, `sortData`) |
| `src/api/` | HTTP client (`client/request.ts`, `client/normalize.ts`) and health checks |
| `src/store/` | Root Redux store: combines the slices from each `features/*/store/`, plus the persist config |
| `src/routes/AppRoutes.tsx` | Routes and the route-level `Suspense` |
| `src/styles/` | `index.css` (global font, `color-scheme`, scrollbar gutter), `antd.css` (surface-scoped antd overrides) |
| `src/logging/` | The project logger |
| `src/test/` | Test harness: setup, `renderApp`, MSW helpers, antd interactions, shared contracts and factories |
| `src/App.tsx` | Root `ConfigProvider`: the global antd theme tokens |
| `scripts/generate-licenses.mjs` | Writes `public/licenses.json` in every build script |
| `Dockerfile`, `nginx/` | Production image, built from this folder by telark's `build-ui.yaml` |

## In this repo

- A refactor keeps the behavior it moves (a refresh when a section opens), even when the new code makes it look redundant. Dropping one is a scope change: name it as a possible follow-up.
- Headless runs are allowed and expected. Don't open a headed browser window or tab (Playwright with a window, a browser extension, or `npm run dev`, whose `--open` starts the default browser) unless the user asks, because it takes over their screen.
- Commit messages follow [CONVENTIONS.md](../CONVENTIONS.md#commits-branches-prs), in plain words, with no AI formatting and no agent references. The release notes list only `feat`, `fix`, `perf`, `security` and `docs` commits, and drop a subject without a type.
- When the code-review-graph server is in use and its last update predates your edits, refresh it with `build_or_update_graph` first; some server versions add a `_tool` suffix to the tool names.

## Architecture & feature folders

- Read the surrounding files first and follow their component, hook and store patterns, naming and folder structure. Before adding a component, look in `src/components/` and `src/features/shared/` for one to extend instead of building a sibling.
- Production code alone stays under the duplication bar (`npx jscpd src --ignore '**/*.test.ts,**/*.test.tsx,src/test/**'`), because `check:duplication` counts all of `src` and test lines can hide production clones. A hook, panel body or control two features need moves into one generic shared version that both use, never a copy (`useDeleteModal`, `useListFilters` and `AssignmentPanelBody` in `features/access-and-permissions/shared/`, `LabeledIconButton`).
- Redux state lives in Redux Toolkit slices in a feature's `store/`, combined in `src/store/index.ts`. Don't introduce a second state library or store pattern.
- A capability shown by more than one feature, now or planned, gets its own `src/features/<name>/` folder, like `src/features/insights/`; host features import its public pieces through its `index.ts` and keep only their own wiring.
- Don't import another feature's internals (anything not exported from its `index.ts`). When something becomes shared, move it to `src/constants/`, `src/components/` or `src/features/shared/`, remove the old definition and update every caller.
- Full-page loading uses `FullPageLoader` (`src/components/display/views/FullPageLoader.tsx`), and a list or table waiting on its rows `ListLoader` (same folder), never its own spinner block. Loaders that can follow each other render identically (same size, same label or none), because a switch between spinners reads as a glitch. So: no second `Suspense` around a lazy route that `src/routes/AppRoutes.tsx` covers, nothing shown during store rehydration (`PersistGate loading={null}` in `main.tsx`), and a details page shows the route's loader (`FullPageLoader minHeight={HEADER_LAYOUT.MIN_HEIGHT}`) until its record is known, never a not-found or empty page first.
- A component that opens on a given choice takes it as its own prop (`ImageCompare`'s `startPair`), never as its data reordered so the default lands on it, because the reorder also changes what the data shows.
- A list page picks loading, empty or populated from its slice's `loaded` flag (set when the list arrives), never from `loading`, which is false before the first fetch and true on every refetch or poll. `PageLayout` takes the flag as `loaded`: until it is true the page shows its loader and ignores the rows `redux-persist` restored. A page whose empty state is a page of its own also sets `fullPageLoading`, to load behind `FullPageLoader`.
- A failed load renders `DataViewError` (`src/components/shared`), a page empty state, never a card and never also a toast. Every connectivity failure shows the one "Can't reach the server" state (`CONNECTIVITY_CONSTANTS.UNREACHABLE`): a hook that catches a load error keeps a network error's own text instead of its fallback, and the list toolbar disables every action with that state's tooltip (`ListToolbar`'s `unreachable`).
- A read whose answer can mean both "feature off" and "no data yet" checks the off state first (discovery answers an off sampler with an empty read). A value missing for a known reason names it ("No pull seen"), never a bare dash.
- Pollers run through `pollWhileVisible` (`src/utils/helpers/poll.ts`) inside their effect: no requests while the tab is hidden, one poll on return. One poller per data source: a second consumer takes the first one's data (the notifications bell passes its feed to the panel), never a second hook call. A poll whose rate depends on state gets its own effect, apart from the one that loads and clears the record, or a change of rate wipes the page (`useApplicationDetails`). A poll or revalidation that returns what is shown keeps the old state object (`useDiscoveryStatus`), or every subscriber re-renders.
- The session is auth's HttpOnly cookie: no JS stores, reads or sends a session token. Requests go through the shared clients in `src/api/client/instances.ts`, which send credentials and `X-Requested-With` (the backends refuse a change without that header or a header credential), and a raw `fetch` adds `credentials: 'include'`, plus `X-Requested-With` for a change. "Signed in" is the stored current user (`isSignedIn`), and "this device's session" comes from `GET auth/sessions/self`. Only auth can clear the cookie, so a logout clears local state (and signs out other tabs) only once auth answers: a failed one keeps the user signed in and shows a retry error.
- Server-sent event streams go through `keepEventStream` (`src/api/client/eventStream.ts`): fetch with the session cookie, never `EventSource` or a token in the URL. A refused stream (401 or 403) raises `SESSION_CHECK_EVENT`, which runs the session check at once. A stream is closed while the tab is hidden, its connect makes the one refetch on return, and its consumer polls with `pollWhileVisible` while it is down (`useNotifications`). Browsers allow 6 HTTP/1.1 connections per origin, and a port-forward puts every API on one origin, so hidden tabs must not hold streams open. The insights streams (`useApplicationInsights`, `useAnalyzerRuntime`) are the exception and stay open while hidden.
- Permission checks (`usePermission`, `PermissionGate`) use the last known permissions and never read `permissions.loading`. Access mutations refetch permissions, and a check that reads that refetch as denied swaps the route for its `NoPermissionCard`, unmounting the page (and any open panel) and remounting it when the refetch lands. The first load is `ProtectedRoute`'s job: it holds gated routes until `ready`.
- Toasts come from `App.useApp()`, which reads `<AntdApp message>` in `App.tsx` (`APP_CONFIGS.MESSAGE`: under the header, at most 3). The static `message.config` reaches none of them, and no toast needs its own `duration`.
- An effect that fetches cancels on cleanup (a `canceled` flag, as in `ReportStorageSection`) and then sets no state and shows no toast: `StrictMode` runs every effect twice in development, and a page left mid-load would still toast.
- Every spinner is `FancySpinner` (`src/components/animation`), never antd `Spin` or `LoadingOutlined`; antd Button and Select loading icons come from the `ConfigProvider` in `App.tsx`.
- React Router keeps `navigate` state in `history.state.usr`, so a reload or a return delivers it again: read a one-shot message into component state, then clear it with `navigate(location, { replace: true, state: null })` (see `Login.tsx`).
- Login and register are card content inside `AuthLayout` (`src/features/auth/components/shared/AuthLayout.tsx`), which owns the theme, brand panel and card transition. It uses `useOutlet()`, since `<Outlet/>` renders the incoming page inside the exiting card.
- A page that puts a failure in its own words still shows the server's reason for a refusal it doesn't map (a 409 carries the exporter's, through `serverMessage`), never only a generic retry line: the reason is often the only way out (`ENROLL_REFUSED`).
- The settings navigation that renders is `src/components/layout/sidebar/SettingsMenuItems.tsx`; `SETTINGS_CONSTANTS.SECTIONS` (`src/features/settings/constants/settings.ts`) drives only the section content, so a nav change made there never appears.
- Treat a resource as gone only on a definite not-found (`error.normalized.isNotFound`, from `src/api/client/normalize.ts`), not on any rejected request, because transient failures would disable actions on healthy items (see the snapshot `unavailable` flag in `src/features/applications/clients/snapshots.ts`).
- Show people by username, resolving ids with `useUsernamesByIds` (`src/hooks/useUsernamesByIds.ts`), never as a raw user id, which goes only in the hover `title`. `ActorDisplay` (`src/components/display/users/`) renders an actor field with its avatar.
- A PATCH sends only the fields it changes. The exporter refuses a session write that carries a field only services write (`bootstrap`, `identities`, `status.invite`), even with its stored value, so never spread a stored record back (`{ ...user.status, phase }`).
- Saves of one record that a user can repeat quickly (a toggle) run one at a time, never in parallel, because two PATCHes in flight can reach the server in either order and the older one would win. Store every answer, not only the latest, so a newer save that fails rolls back to what the server holds (`useSaveThemePreference`).
- In `nginx/nginx.conf`, a location's `add_header` replaces the server's whole header set, so a location that adds a header repeats the full set (like the asset location) and serves its file in place: a `try_files` fallback redirect drops the headers.

## Constants & strings

- User-facing text (labels, tooltips, messages, empty states, notifications) and log messages live in constants, never inline in components or hooks: feature text in the feature's `constants/` (for example `src/features/insights/constants/texts.ts`), shared text under `src/constants/`.
- Config values (thresholds, sizes, timeouts, storage keys) are constants too. Pixel values that carry meaning (shared sizes, breakpoints, minimum widths) go in `src/constants/layout/` or the feature's constants.
- A literal repeated in two or more files moves into a shared constants file, and a constant needed outside its feature moves to the root `src/constants/`.
- Help text under a control stays short and plain. A longer explanation goes behind an info icon: antd `Tooltip` with `trigger={KEYBOARD_TOOLTIP_TRIGGER}` (a Tooltip opens on hover alone by default) around `InfoCircleOutlined` with `tabIndex={0}` and `aria-label` set to the text.
- UI text doesn't name internal vendors or tools (for example Kyverno). Say "the engine" or "the policy engine", or describe the effect, because naming them leaks implementation details and ties the copy to swappable infrastructure. Non-UI code and internal constants may use the names.
- A label reused mid-sentence is lowercased where the sentence is built, as `buildConfirmMessage` does with a confirm's `action`, which is also its button label.

## Types

- No `any`. Lint only warns on it (`@typescript-eslint/no-explicit-any: warn`), so `check-all` won't stop you; `any` hides the errors TypeScript is there to catch. Existing `any` (such as the `render` parameter of `generateColumn` in `src/components/display/table/utils.tsx`) is not a pattern to copy.
- Known typings: antd form `Rule` from `antd/es/form` (the `antd` root doesn't export it); DiceBear `Style<object>` from `@dicebear/core` (`Style<unknown>` fails its `{}` constraint); form values as a typed interface or `Record<string, unknown>`; request errors as `ExtendedAxiosError` from `src/api/client/normalize.ts`; Redux actions as `PayloadAction<ActualPayload>`. Avoid `ReturnType<typeof genericFn>` without type arguments, which resolves with the defaults.
- Shared interfaces go in `src/interfaces/`, feature types in the feature's `models/`.
- A fallback (`?? []`, `|| ''`, `?.`) goes only on a value whose type can be missing. On a non-nullable one no lint flags it, and it is a branch no input reaches that Codecov counts as partial.
- A map of flags that code reads key by key is typed by its literal (`as const`, like `MENU_TAGS`), never as a `Partial<Record<…>>` over another map's keys, which type-checks an entry no code reads.

## Styling & theme

### Colors and surfaces

- Colors come from `DEFAULT_COLORS` in `src/constants/shared/colors.ts`, the only file where a color literal may appear (ESLint `no-restricted-syntax` enforces it). Map status meaning to `SUCCESS`, `DANGER`, `WARNING`, `INFO` or `NEUTRAL`. Vary opacity with `withAlpha(token, alpha)` instead of writing `rgba()`. Don't add keys: every status maps to an existing token (green is always `SUCCESS`).
- CSS files read the same tokens as `var(--color-<kebab-key>)` (for example `SUCCESS_HOVER` → `--color-success-hover`), set on `:root` by `applyColorVariables()` (`src/features/theme`); for alpha in CSS use `color-mix(in srgb, var(--color-…) N%, transparent)`.
- The page follows the theme, dark or light, and overlays are light in both, so some token names lie. Decide the surface first, then pick from its palette:

  | Surface | Tokens | Traps |
  |---|---|---|
  | Page, cards, settings cards (change with the theme) | `PAGE_BG`, `SURFACE_ELEVATED*`, `BORDER_ELEVATED`, `TEXT_PRIMARY`, `TEXT_SECONDARY`, `TEXT_MUTED`, `TEXT_DISABLED`, `CHIP_CUSTOM_BG` | `TEXT_PRIMARY` is white in the dark theme and near-black in the light one, so it never goes on an accent fill (use `PILL_TEXT` or `TEXT_ON_SURFACE`); `BORDER_SUBTLE` is darker than `BORDER_DEFAULT` in the dark theme |
  | Light: slide-out panels, modals, dropdowns, popovers, tooltips | `SURFACE_WHITE`, `SURFACE_SUBTLE`, `SURFACE_HOVER`, `SURFACE_BORDER*`, `TEXT_ON_SURFACE`, `TEXT_ON_SURFACE_MUTED`, `TEXT_ON_SURFACE_DISABLED`, `CHIP_ON_SURFACE_*` | Dark-surface text tokens here render white on white |

  The wrong palette fails silently: `check-all` passes and the text still copies. When something "shows nothing", suspect white on white first.

- The theme (`settings.theme` on the user record: Dark by default, Light or System) can change from any page, so every `settings` save spreads the stored user's settings when it saves (`getCurrentUser()`), never a copy taken when its page loaded, which would send the old theme back. A new page color goes in both `PAGE_COLORS` sets and `DEFAULT_COLORS`. A switch is one fade of the whole page (`switchPage`), so no component animates its own theme change. Detail: `visual-and-layout-changes` → Theme.
- Status color as text or as a meaningful icon on the page is `SUCCESS_TEXT`, `WARNING_TEXT` or `NEUTRAL_TEXT`, because the brand green and amber are about 2:1 on white. Fills, dots and pills keep the plain tokens, and `getPillColor` only knows those.
- A shared control that renders on both surfaces takes its colors from a `BUTTON_COLORS` `var()` (`src/constants/layout/buttons.ts`) that `.app-panel-surface` re-points to the light token in `antd.css` (as `Toolbar` and `Switch` do), not from a `light` prop, which fails silently where it is forgotten. Panels, filter panels and modals carry that class; dropdowns, popovers and tooltips are portals outside it, so their content uses the light tokens directly.
- Pills are antd `Tag`s: `<Tag color={getPillColor(accent)}>`, with no color for the neutral pill. Vary them only with `TAG_CLASS` modifiers (`src/constants/layout/tags.ts`): no pill spans, no wrapper around `Tag`, and no text color, line height, height or vertical padding at a call site. A flex row of pills sets `align-items` (usually `center`), because a stretched pill keeps its text at the bottom. Detail: `visual-and-layout-changes` → Pills.
- Every status → color mapping lives in `STATUS_COLORS` (`src/constants/shared/statusColors.ts`); add a status there, not in a feature.
- Each color keeps one meaning across features (user decision). Teal (`SUCCESS`) is the logo, primary actions and success only, so selection (table rows, the current page) and decoration take neutral tokens; the one exception is the green "New" tag (`NEW_TAG_TEXT`). Red (`DANGER`) means down, failed, refused or an incident; amber (`WARNING`) means degraded, drifted or pending, and marks the "Beta" tags (a sidebar item's `MENU_TAGS` tag fades with its label); scheduled and in-progress states are `NEUTRAL`.
- Red is never text on the dark page, where `DANGER` is under 4:1: put a red dot or icon beside `TEXT_PRIMARY` text (`INCIDENT_DOT_STYLE`, `CloseCircleFilled`). As a fill under white text and as an icon it passes.
- Headings follow the page outline with no skipped level, styled inline (empty states by their `antd.css` rule) so the level never changes the look: h1 is the page title (`PageContainer`, `SectionHeader`), h2 `SettingsCard` titles and a `PAGE` empty state's title (`Typography.Title level={2}`), h3 `SettingsSubsectionHeader` and a `SECTION` empty state's title.
- Empty states are antd `Empty` with an `EMPTY_CLASS` (`src/constants/layout/empty.ts`) for their surface: `PAGE`, `PANEL` or `SECTION`. The icon goes in `image` (`image={false}` for none), a `Typography.Title` and `Typography.Text` in `description`, and buttons as children, styled with `EMPTY_ACTION_STYLE` on a page. A `PAGE` empty state that ends its page centers in the content pane (`antd.css`, under `PageContainer`'s `tk-page` box), never within 24px of the list toolbar above it (`LIST_TOOLBAR.ANCHOR_NAME`, or `LIST_TOOLBAR.BOTTOM_VAR` without CSS anchor positioning); one followed by more content stays in the flow.
- No box-shadow on buttons unless the user asks for it.

### Ant Design theme

- Work with antd rather than replacing it. Global theming lives in the `ConfigProvider` in `src/App.tsx` (`token` and `components`): match the existing token usage before adding tokens, and put per-component tweaks in its `components` blocks.
- Don't wrap a single control in its own `ConfigProvider`, because it doesn't reliably inherit the global `controlHeight`. The only nested providers are the panel surface (`PANEL_THEME` in `AnimationWrapper` and `FilterPanel`, `OVERLAY_THEME` in `modals.ts` for `BaseModal` and `FeatureErrorBoundary`) and the auth pages (`src/features/auth/constants/theme.ts`).
- Base colors go in the root `token`, not per component. Each surface has one focus ring color (`TEXT_SECONDARY` on the page, `TEXT_ON_SURFACE_MUTED` on light surfaces). No `colorText` on a component whose parts render on different surfaces, such as a `Select`. Every date or time picker passes `DATE_PICKER_POPUP_CLASS` as its popup class (a raw antd `TimePicker` must do it itself), and its selection stays brand green (user decision). Why: `visual-and-layout-changes` → Theme and Colors.
- antd's CSS-in-JS is injected before `src/styles/*.css`, so an equal selector of ours wins and a deeper antd one beats it. Fix the token first; CSS goes in `antd.css`, scoped by surface, and a rule that must beat a deeper antd selector starts from `#root` (in the app, panels included) or `:root` (portals: dropdowns, popups, modals), never `!important`.
- Reuse the global classes in `src/styles/` (`form-item-compact`, `no-asterisk`, `manifest-code`, `tk-scroll-hidden`) before adding a new one.

### Fonts and control sizing

- Every control's height, radius and font size come from `src/constants/layout/controls.ts` and, for the app's own buttons and toolbars, `TOOLBAR_CONTROL`: change the constants, not the components. `size="small"` is the one compact step; a form control takes no `size="large"`, inline `height` or nested `ConfigProvider`. An inline `fontFamily` has no effect inside `#root`; monospace text uses `MONOSPACE_CLASS`. Detail: `visual-and-layout-changes` → Fonts and Sizes.

### Scales

- Inline font sizes, weights and line heights come from `FONT_SIZE`, `FONT_WEIGHT` and `LINE_HEIGHT` (`src/constants/layout/fonts.ts`), gaps, paddings, margins and corners from `SPACING` and `RADIUS` (`controls.ts`), transition timings from `MOTION` and stacking from `Z_INDEX`, the one stacking order: add a layer there, never a literal, and keep the header (100) below the panel backdrop (1000), so an open panel dims it. A value off its scale stays literal with a one-line reason. The scales don't feed antd tokens, which stay in `App.tsx`.
- Shared composites: 1px borders are `SECTION_LAYOUT.SUBTLE_DIVIDER` (dark page) and `HAIRLINE.<token>` (`sections.ts`), the 8px status dot is `STATUS_DOT` (`icons.ts`, color per site), and a plain button resets with `UNSTYLED_BUTTON` (`buttons.ts`, which keeps the focus ring, unlike `all: 'unset'`). Spread and override them, never rebuild them inline.
- Settings cards share one spacing scale (`SETTINGS_CONSTANTS.CONTENT`, user decision), so no section sets its own gaps:

  | Relation | Gap |
  |---|---|
  | A title or label to its description or hint (card, subsection, field, toggle, a list row's subline) | -4 (`CARD_TITLE_TO_DESCRIPTION_GAP_PX`) |
  | A label to its control, a control to its error, hint or preview line, a toggle to what it reveals | 4 (`FORM_LABEL_GAP`) |
  | Field to field, a heading to its content, the last field to the actions | 12 (`FIELD_GAP`) |
  | Group to group inside one card | 24 (`GROUP_GAP`) |
  | Card to card | 20 (`GAP_BETWEEN_CARDS`) |

  The -4 pull-up absorbs a text line's leading, so it applies only under text: under a row a pill sets (a title beside its state pill), the hint starts at 0.

  Build cards from `SettingsField`, `SettingsToggle` (label and hint on the left, the switch on the right) and `SettingsStack` (`SettingsFields.tsx`), with no dividers inside a card. An inline load failure is a `FieldError`.

### Light surfaces and color-scheme

- The document is `color-scheme: dark`, so every light surface declares `color-scheme: light`, as `.app-panel-surface` and `.auth-root[data-theme='light']` do in `src/styles/index.css`. Without it Chrome paints autofilled input text white on white, through a user-agent rule no author CSS can override.

## Tables & lists

- Sort, group and paginate in the UI over the loaded, filtered set, like the Roles list (`useSortState` and `sortData` from `src/utils/layout/sort`, `generateColumn`). Never send sort or group params to the backend: no list client does, and the Insights client reads the whole filtered set for this reason.
- One fact per column, and no table wider than its box (check `scrollWidth` against `clientWidth`).
- A Home box renders one element type in every state (one `SummaryBox` with an empty-state child, never a swap to `DashboardBox`), because a swap remounts its `<section>` when data lands and drops focus.
- Table props and memoization, title cells, column dropping, counts, the toolbar, row actions, empty states, card tags and Home boxes: `list-and-table-pages`.

## Panels & forms

- Side panels use `SlideOutPanel` (form panel; `contentOnly` for other content), `AnimationWrapper` (its frame) or `FilterPanel` from `src/components/display/panels/`, never a hand-built frame, which loses the light surface class and theme, the scroll lock and the header. Everything inside uses the light palette.
- An edit panel that mounts per open creates its own form (`Form.useForm` inside the panel), never one passed in from the page: the body renders a frame after the panel, so a reset or `setFieldsValue` in an on-open effect runs before the fields exist, and they later merge their values under the previous record's. Change checks compare only the fields the panel has: a stored field the form never registers reads as changed forever.
- `SlideOutPanel` closes the panel when `onSubmit` resolves, so a handler that shows its own error rethrows, or a failed save drops the input. It shows the error once and leaves the slice's `error` alone, because the page reads that as a failed load. A submit that arrives while `disabled` is dropped, so a Save-off rule holds for Enter too.
- Dialogs use `BaseModal` (`src/components/display/modal/`), and confirmations `ActionConfirmModal` on top of it: don't render antd `Modal` directly, style a modal frame by hand, or turn antd's modal motion or the mask blur back on (`side-panels-and-forms` → Dialogs).
- A role or group list without read access renders its own no-access card instead of its form field, which unregisters the field. A panel hosting it shows its search, toggles and filter only with that read permission and disables submit without it, because the form would otherwise send an empty selection that removes every assignment. An assignment panel with such a gate sets `listScope` in its `describeAssignmentPanel` entry (`src/test/contracts/assignmentPanel.tsx`), and one that blocks a removal above the viewer's access sets `aboveCaller`, so each gate is tested once for every panel that has it.
- A selection list that shows a message instead of its options (loading, a search or filter that matches nothing) keeps its field registered beside it (`<Form.Item name noStyle />`, as `RoleList` does), because antd leaves an unregistered field out of `Form.useWatch` and the submitted values: Save turned on and sent an empty list that removed every assignment. A search box never submits the form around it (`SearchInput` stops Enter), since a form's only text field submits on Enter even with Save off. A confirm over a panel that expands stands off its current width (`panelWidth`), never the collapsed constant. A fix in a shared list or control is tested in every panel that hosts it, the ones outside the assignment contract too (Create member's role picker).
- Panel motion, focus, width, scroll lock, footer, view-panel tabs, dialogs and form-field layout: `side-panels-and-forms`.

## Layout & responsiveness

- Measure rather than guess breakpoints and timings: compact modes read the container's width (`useElementWidth`), and a viewport media query is right only for behavior that depends on the window.
- Pages scroll in the content pane below the header (`APP_CONFIGS.LAYOUT.CONTENT_ID`), never the window.
- A control whose action can't apply to the data at all is not rendered, never shown disabled (one version: no pick checkboxes, no "Compare 2 versions" button). One that waits on a choice the user can still make renders disabled with its hint (user decision).
- Avoid layout shift: widths never depend on content that changes between pages or loads, nothing renders a placeholder that later widens, and optional flex children render conditionally.
- Detail on all of these, the sidebar, scrollers, animated widths and shrink order: `visual-and-layout-changes`; the list toolbar's position: `list-and-table-pages`.

## Testing

Vitest on jsdom, with Testing Library, user-event, MSW and V8 coverage. `npm test` runs once, `npm run test:watch` watches, `npm run test:coverage` enforces the 40% floor over all of `src`, and `npm run check:duplication` (jscpd, SonarCloud's 10-line and 100-token block) fails above 0.5% duplicated lines, for `src` and for the test code alone.

- Test what a user sees and does: find elements by role, label or text, act through `user`, and assert what is on screen or what the app sent. Don't assert on component state, hook internals or class names, and don't write snapshots: those break on refactors and pass on real bugs.
- Mock only the network and what the browser lacks, never axios, a client, a hook or a slice of this app. Declare the API with the helpers in `src/test/api.ts` (`mockEndpoint(service, Endpoints.X, body)`, `mockList`, `mockEmptyEndpoint`, `mockServerError`, `mockNetworkError`, `mockPendingEndpoint`, `mockEmptyLists`, and `mockHeldEndpoint`, which answers on `release()`, to land an older answer after a newer one) and read what was sent from the returned `calls`. An endpoint no test declared fails the request and prints its URL.
- A G2 chart draws on a canvas jsdom can't give it, and renders only once `useSettledSize` measures its container: a test of what a chart is handed mocks `@ant-design/plots` and fires the `ResizeObserver` (`CompareCharts.test.tsx`).
- `renderApp` and `renderAppHook` (`src/test/render.tsx`) give the real store singleton, reset on each render, a router and antd's `App`, and seed an Owner on every scope unless `seed` says otherwise (`permissionsSeed(level, deny)`). Let a page load its data through MSW, and assert navigation with `currentLocation()`, never by mocking the router. They don't mount `useAppliedTheme`: a test of the page following the stored user renders a component that calls it (`ThemeToggleButton.test.tsx`).
- A control added to a shared layout (the header, the sidebar) gets a test that mounts that layout and checks where the control sits (`Header.test.tsx`): a test of the control alone passes when it is dropped or moved. A sidebar item is tested expanded, collapsed and on the phone rail (a `matchMedia` spy that matches `SIDEBAR_LAYOUT.FORCE_COLLAPSE_QUERY`, as in `MenuItems.test.tsx`).
- Reuse before writing: the contracts in `src/test/contracts/` (`describeClients`, `describeListPage`, access pages, plan actions, settings sections), `createFactory` for typed records (`src/test/factories/<domain>.ts`), the antd interactions in `src/test/antd.ts` (`clickButton`, `fillFields`, `selectOption`, `pickSelectOption`, `searchList`, `findDialog`, which without a name returns the newest dialog, a modal over a panel), and the rest in `src/test/helpers/`. Cases that differ only by data go in one `it.each` table, and a flow two features share becomes a generic helper or contract in `src/test/`.
- DOM access that antd forces (a Select's portal, for example) belongs in `src/test/`: `eslint-plugin-testing-library` forbids it in `*.test.*` files, along with unawaited events and `container` queries.
- Expected text comes from the feature's constants, not a copied string.
- An antd icon is `role="img"` with its own `aria-label`, so a Search button's accessible name is "search Search". `clickButton` allows for that; a raw `getByRole('button', { name })` needs a regex.
- Tests use the in-cluster API URLs (`__IN_CLUSTER__` is true in `vitest.config.ts`), because jsdom enforces CORS and the dev ports are cross-origin. jsdom measures nothing, so `getBoundingClientRect` reports a desktop width; `setLayoutWidth` exercises compact layouts.
- Test files sit beside their source as `Name.test.ts(x)`. No sleeps: wait with `findBy*` or `waitFor` on something only the awaited answer sets, never a value the start state already has, and use fake timers only for time the code under test owns, such as a poller.
- A refactor that moves, splits or reindents code makes those lines patch lines: cover every branch it moves in the same change, even one no test reached before. A branch no input can reach is deleted, with the reason in the change. A branch only a bug reaches is neither tested nor deleted: name the bug as a follow-up. Check the patch in `coverage/lcov.info`: a changed line counts as covered only when its `DA` count and every `BRDA` on it are above 0, because Codecov scores a hit line with an unhit branch (the `: null` of a permission gate, a `?? id` fallback) as partial.

## Logging

- Log through the project logger (`import logger from '<relative path>/logging'`, then `logger.debug`, `info`, `warn` or `error`), not `console.*`, which bypasses its levels, environment gating and persistence. `no-console` is an error everywhere except `src/logging/**`; keep it that way.
- To see debug output in the browser, run `localStorage.setItem('loglevel', 'debug')` and reload, or change `DEFAULT_LOG_LEVELS.DEVELOPMENT` in `src/logging/levels.ts`.

## SonarCloud rules

Don't bring these findings back. A rule with a core ESLint equivalent is switched on in `eslint.config.mjs` rather than kept here as prose only:

- No regex with nested or overlapping quantifiers on the same characters (`(a+)+`, `\s+\d.*$`): S5852 rates it a critical vulnerability and S8786 flags it as super-linear, because a crafted string makes it backtrack for seconds. Use `indexOf`, `startsWith`, `slice` or `split`, or a linear pattern, and prove a rewrite returns the same matches and groups.
- `sort()` and `toSorted()` take a comparator (S2871): `localeCompare` for text people read, `(a, b) => a - b` for numbers, and `compareCodeUnits` (`src/utils/layout/sort`) for order that is only compared or used as a key (change detection, form-state equality) and in generated files, because `localeCompare(b, 'en')` treats some distinct strings as equal (safe only where every key is `[a-z0-9]`).
- `Number.parseFloat`, `Number.parseInt` and `Number.isNaN`, not the globals (S7773), and `replaceAll` with a string pattern for a literal global replace (S7781); a regex-literal site may keep `replace`.
- An inline `svg` is `aria-hidden` when it is decoration, or `role="img"` with an `aria-label` when it carries information (S1077).
- The `Dockerfile` follows root `AGENTS.md` → Images (S6505, S6504): the build and `nginx.conf` stay root-owned and read-only for nginx, and only the paths it writes at runtime belong to it.
- A helper that handles its own errors returns `void` and ends its chain in `.catch`, so its callers hold no floating promise (S9383); `void somePromise` is not the way out (S3735).
- No new `!important` (S9423). An antd part usually takes an inline `style` prop (`menu.style`, a divider item's `style`), and that beats its CSS-in-JS; a stylesheet rule that must beat a deeper antd selector starts from `#root` or `:root` (see "Ant Design theme"). Only rules that must beat an inline style keep it: the focus rings over `all: unset` resets, the `#root *` font and `.manifest-code`, and the `transition: none` of a sidebar drag and a theme switch. An inline style such a rule overrides is dead: delete it rather than keep a value nothing renders.
- Plain text with a tooltip that keyboard users must reach is a `<button type="button">` styled with `TOOLTIP_TEXT_BUTTON` (`buttons.ts`), not a span with `tabIndex` (S6845). Give its `Tooltip` `trigger={KEYBOARD_TOOLTIP_TRIGGER}`.
- No nested ternaries (S3358, enforced by `no-nested-ternary`), one import per module, types included (S3863), a `Set` for a list only checked for membership (S7776), and a named `renderX` const for a JSX prop function whose prop name doesn't start with `render`, such as `popupRender`, `optionRender`, `quickFilter` or `trigger` (S6478).
- Cognitive complexity: Sonar flags a function above 15 (S3776); a new or modified function stays at 12 or less, the house target (measure it as `verify-ui-change` → Cognitive complexity shows). Move pure logic to module-level helpers, and a large branch of JSX to a child component or a `let body` set by `if`/`else`. Functions nest at most five deep (S2004): keep a component in state as `{ Controls }`, not through a `() => loaded` updater.
- A value typed `unknown` or as an object is narrowed before `String()` or a template (S6551). A catch parameter is `error` or `err` (S7718).
- Prefer the modern idiom: `a?.b !== x` (S6582), `??` (S6606), `.at(-1)` (S7755), `Date.now()` (S7759), `.includes(v)` (S7765), `.map(String)` (S7770), one `push` of several items (S7778), default parameters (S7760), `Array.from(str, fn)` (S7747), `RegExp.exec()` (S6594) and `String.raw` for escaped backslashes (S7780); no `?? {}` before a spread (S7744) and no length check before `some`/`every` (S7745).
- Regex classes stay concise: `\d`, not `[0-9]` or `[\d]` (S6353, S6397), and `[cm]`, not `(c|m)` (S6035).
- No redundant union members (`unknown | null`, `T | unknown`, S6571) and no `?:` with `| undefined` (S4782). A plain function component's props are `Readonly<…>` (S6759). `useState` pairs are `[x, setX]` (S6754), and a re-render forcer is `useReducer`. No fragment around a single child (S6749).
- A loop whose condition doesn't test its counter is a `while` (S1994). No two functions with the same body (S4144): wire both cases to one. No template literal inside another (S4624): name the inner one. A no-op is removed, not `void state` (S3735), and not traded for a prop nobody reads (S6767): a component that must re-render after a change it can't see triggers that itself (as `PasskeyPanel` does).
- A list item with an identity keys on it (an id, a token's offset), not its index (S6479).
- A native element over an ARIA role (S6819, S6847, S6848): the panel frame is a `<dialog open>`, and `SLIDE_OUT.PANEL` undoes the user-agent dialog box, which `AnimationWrapper.test.tsx` pins. Compare a native element's look in Chromium and Firefox. A wrapper that only stops a click from reaching its row takes `role="none"`, and a clickable row or card that holds other controls follows `list-and-table-pages` → Clickable rows and cards.
- `await` in a loop only when each step needs the one before (S9382), like the event stream's reconnect backoff; otherwise `Promise.all`.

## Verification & done criteria

- Run `npm run check-all` after every change set and `npm run check-all-and-build`, the gate CI runs, before handing off, and fix every error (`verify-ui-change` has the commands and what they miss).
- Fix causes, not rules: no `eslint-disable` comments, and no CLI flags or config edits that bypass `eslint.config.mjs`, `tsconfig.json` or `.prettierrc`, because the checked-in configs are what CI runs. If output is unclear, read the config.
- Don't add warnings: fix the auto-fixable ones (prettier) in code you touched, and leave pre-existing ones elsewhere alone.
- A page built from a mock the user approved matches it element by element. When the API lacks a field the mock shows, add it to the backend read rather than leaving the element out, and compare headless screenshots against the mock (light and dark) before handing off: "lighter than the mock" is not done.

Done means:

- The change follows the naming and structure of the surrounding files, and no string or config value is defined outside `constants/`.
- No new `any`, no `console.*`, and no dead code, commented-out blocks, unused imports or TODOs left behind.
- Every new or modified function meets the cognitive complexity target in "SonarCloud rules" (S3776). No lint rule enforces it, so judge it while reading.
- New or changed logic ships with a test. If a test asserted wrong behavior, flag it explicitly instead of silently changing it.
- `npm run check-all-and-build` passes with zero errors.

## Skills index

Open these from the repository root's `.claude/skills/<name>/SKILL.md`; the root `AGENTS.md` index lists the rest.

| Skill | Use when |
|---|---|
| `verify-ui-change` | Before reporting any change as done, or when type-check, lint or the build fails |
| `visual-and-layout-changes` | How the UI looks or moves: colors, invisible text, fonts, sizes, spacing, compact behavior, flashes, layout shift |
| `list-and-table-pages` | A list page or table: columns, sorting, grouping, the toolbar, row actions, pills |
| `side-panels-and-forms` | A slide-out panel, filter panel or modal dialog, and the form fields inside it |
