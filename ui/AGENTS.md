# Dashboard UI agent guide

Rules for every change in `ui/` (`CLAUDE.md` imports this file), on top of root [`AGENTS.md`](../AGENTS.md). The SPA (React 19, TypeScript 7, Vite, Redux Toolkit, Ant Design 6) has no backend logic; services, ports, scripts: [README.md](README.md).

## Read before you edit

Skills live in the root `.claude/skills/<name>/SKILL.md`. Read every one whose row matches, in full, before the first edit.

| Touching | Skill |
|---|---|
| Any TypeScript, CSS or markup | `verify-ui-change/references/sonar-rules.md`; before calling it done, `verify-ui-change` |
| Fetching, polling, streams, saves, session, permissions, navigation, loading and error states | `ui-data-and-state` |
| Colors, fonts, sizes, spacing, antd theme, layout, responsive behavior | `visual-and-layout-changes/references/styling-rules.md`; when the look is the task, `visual-and-layout-changes` |
| A list page, table, toolbar, filters, pills, cards | `list-and-table-pages` |
| A side panel, filter panel, dialog or form | `side-panels-and-forms` |
| A test, coverage, duplication | `ui-tests` |
| `Dockerfile`, `nginx/` | `images-and-releases` |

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

## Architecture

- Follow the surrounding patterns and naming; extend a shared component before building a sibling.
- Production code alone stays under the duplication bar (`npx jscpd src --ignore '**/*.test.ts,**/*.test.tsx,src/test/**'`). What two features need becomes one generic shared version (`useDeleteModal`, `AssignmentPanelBody`), never a copy.
- State: Redux Toolkit slices in a feature's `store/` only.
- A capability several features show (now or planned) gets its own feature folder (`insights/`); hosts import its `index.ts`.
- Never import another feature's internals; move shared code to a shared folder and update every caller.
- A component opening on a given choice takes it as a prop (`ImageCompare`'s `startPair`), never as reordered data.
- Toasts come from `App.useApp()` (`APP_CONFIGS.MESSAGE`), never static `message.config` or a per-toast `duration`.
- Colors come only from `DEFAULT_COLORS`, sizes and spacing only from the shared scales. The page follows the theme, overlays are always light: page text tokens there render white on white.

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

## Logging

- Log via the project logger (`import logger from '<relative path>/logging'`), never `console.*`; `no-console` is an error outside `src/logging/**`.
