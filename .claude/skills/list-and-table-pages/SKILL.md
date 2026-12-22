---
name: list-and-table-pages
description: Use when building or changing a list page or table in the dashboard UI (`ui/`), including columns, sorting, grouping, filters, the list toolbar and its counts, row actions, pills or status chips.
---

# List and table pages

Rules, code to copy and checks. Paths relative to `ui/`.

- Sort, group and paginate client-side over the loaded, filtered set (`useSortState`, `sortData`, `generateColumn`); never send sort or group params.
- One fact per column; no table wider than its box (`scrollWidth` vs `clientWidth`).

## Reference implementations

- Roles, the baseline: `src/features/access-and-permissions/roles/pages/RolesListPage.tsx`; state `roles/hooks/list/useRoleListState.ts`, page config `roles/hooks/list/useRoleListPageConfig.tsx`, columns `roles/components/display/list/Columns.tsx`.
- Pages render through `PageLayout` (`src/components/display/views`) from a `PageLayoutConfig` (`src/interfaces/layout/page.ts`); it draws `ListToolbar`, `DataTable`, `TablePagination`.
- Insights (grouping, optional columns, triage, title ellipsis): `src/features/insights/components/ClusterInsightsView.tsx`, `InsightsTable.tsx`.

## How the pieces fit

- Sort and page: load the filtered set once; `useSortState` and `sortData` (`src/utils/layout/sort`), `generateColumn(cfg, { activeSortKey, sortOrder, onSort })` for headers (sets `aria-sort`). `sortData` is stable: pre-sort by the default order for sensible ties (`InsightsTable`). Grouping is also computed from loaded rows (`groupKeyOf` in `ClusterInsightsView.tsx`).
- `PageLayout` renders the table from a deferred config copy: a keystroke re-renders only the toolbar; the table re-renders only when `columns`, `data`, `rowKey`, `empty`, `rowSelection` or `onRowClick` change identity. Memoize each (and anything derived from a measured width on what it decides, like `fittingInsightColumns`; an inline one re-renders every cell), in its own memo or a module constant, never the whole-config memo (it holds the toolbar, new each render, so the table re-renders whenever a panel opens). `setSearchParams`-based handlers change with every URL change: read it through a ref (`ClusterInsightsView`). Card grids use `useDeferredValue` on the search (Applications).
- Title (free-text) column: one line, ellipsis, full text on hover (`title`). The shared table (`PageLayout` → `DataTable`) uses `scroll: { x: 'max-content' }`, so antd `ellipsis` alone lets long text widen the column: cell content gets `width: 0; min-width: max(100%, <floor>px)` (`TitleCell` in `src/features/insights/components/InsightsTable.tsx`, `titleCellStyle` holds the ellipsis). Content-driven widths make the table jump between pages.
- Never wider than its box (the overlay scrollbar rarely shows, so overflow reads as clipped; an Images detail table cut its "+N" pills at 1440px): columns get widths from constants, one column none (its `width: 0` content with a floor takes the rest); drop least important columns against the measured width: `droppableColumns` in a `PageLayout` list (least important first, as Roles, Groups, Members, Categories), `useElementWidth` on a self-measuring page (`fittingImageColumns`, Images detail tables' `fittingColumns`, `fittingInsightColumns` in `InsightsTable.tsx`). Title cells use `TRUNCATED_CELL_STYLE` (else a long name widens past the sum). Check `scrollWidth` vs `clientWidth` at 1440, 1280, 1024px.
- Status cells: antd `Tag`s from `STATUS_COLORS` (`src/constants/shared/statusColors.ts`, `DEFAULT_COLORS` accents): `<Tag color={getPillColor(STATUS_COLORS.INSIGHT_SEVERITY[severity])}>`. New status maps go there, not in the feature (pills: `visual-and-layout-changes` → Pills and its `references/styling-rules.md` → Colors and surfaces).
- Toolbar counts: `CountLabel { one, other }` (`src/interfaces/layout/toolbar.ts`, `countSuffix` on `ListToolbar`, strings in the feature's constants), never concatenation. `compactWidth` thresholds compare to the toolbar row's measured width: set from measured need.
- `Toolbar` shows a button's `tooltip` only while disabled (or `iconOnly`): `tooltip: allowed ? undefined : MESSAGE` for a permission hint. `loading` also blocks repeat clicks.
- "More" overflow holds rare or irreversible actions (reset, so it's never one slip from a neighbor). A mode's exit ("Exit bulk") stays inline (hiding it strands users).
- Empty state shows the feature's sidebar icon from `Icons`; under a toolbar it repeats none of its actions (Protection plans: a second Create is noise).
- A card grid under the list toolbar goes in `PageLayout`'s `content` (Images cards), keeping the shared toolbar, counts, empty state.
- One toolbar position for all lists, measured from Plans and Insights: a `LIST_PAGE.SUBHEADER_ROW_HEIGHT_PX` row between page header and toolbar (tabs, Applications discovery status, or `PageLayout`'s empty slot). Adding or dropping that row moves the toolbar: re-measure live against Plans.
- Icon-only row actions: antd `Button` `type="text"`, `ROW_ICON_BUTTON_SIZE` square (`src/constants/layout/controls.ts`), muted color (`TEXT_ON_SURFACE_MUTED` on light surfaces), in a `Tooltip`, with an `aria-label`. List actions cells (Roles, Groups, Members, categories) use `RowIconButton` (`src/components/display/buttons/`, also takes a click `menu`). Examples: `ApplicationSnapshotRow.tsx`, triage buttons in `InsightDetailsPanel.tsx`.

## Cards and Home boxes

- Card tag rows: `CardTagList` (`src/components/display/card/`): up to `max` tags (`CARD_LAYOUT.MAX_TARGET_TAGS`, `PLAN_CARD_MAX_TAGS` on plan cards), then one focusable "+N" pill whose tooltip lists the rest. `CardChipSection` caps chips at `MAX_POLICY_CHIPS` likewise, so cards never grow with data. Chips are neutral outlines (`BORDER_HOVER` border, `TEXT_SECONDARY` label); only an icon carries an accent (Enforce plan's X red, Audit plan's eye neutral). Both cards pin meta line and "Updated …" footer with `marginTop: 'auto'` (no divider) and share words in `CARD_TEXTS`.
- Home boxes (`DashboardBox`) wear the entity card shell (`getCardShellStyle`, `CARD_TITLE_STYLE`, `CARD_LAYOUT` gaps) without its click. Rows are as tall as their tallest box; a shorter box centers its content (no foot gap). Value or count follows the title in its style (Storage has none: each meter one line, name, amounts, percent, over its bar); a zero count keeps its place in gray; an empty, all-clear or failed box centers `BoxEmpty` (a `SECTION` empty state: filled success check only for good news, text alone for a failure). One element type in every state (one `SummaryBox` with an empty-state child, never a swap to `DashboardBox`): a swap remounts its `<section>` when data lands, dropping focus and detaching nodes tests hold.

## Clickable rows and cards

- A row or card that opens on click and holds other controls (menu, link, checkbox) gets its keyboard path from `ClickTargetButton` (`src/components/display/buttons/`) as first child: a native button over the row, named after it, pointer passes through, so Enter or Space clicks bubble to the row's `onClick`. The row stays a `div` with `role="none"`, no `onKeyDown`, `position: relative`; `CLICK_TARGET_INSET` covers its border so the ring traces its edge (app, plan, notification rows, `DashboardRow`). Never `role="button"` with `tabIndex` (S6819), never a `<button>` around the row (can't hold other controls).
- A control inside such a row stops only the click (`onClick={(e) => e.stopPropagation()}`), never the keydown: Enter and Space reach it as a click anyway, and a keydown stopper also hides the key from document and window listeners (it broke the notification panel's Escape and the sidebar shortcut).
- A status dot beside a named control is `aria-hidden`; its meaning joins that control's name (`NOTIFICATIONS_TEXTS.UNREAD_LABEL`), never a `span` with `role="img"` (S6819 asks for an `<img>`).
- Test each converted row with Enter and Space on its button (`Dashboard.test.tsx`, `GlobalView.test.tsx`, `ProtectionPlanCard.test.tsx`, `NotificationBell.test.tsx`), and an inner control with Enter, which must not open the row.

## Before you finish, check

- No request sends sort or group params; header clicks change client state only.
- One fact per column; a second independent status gets its own column.
- Long titles ellipsize, never change column widths, on every results page.
- Counts read right for 1 and many.
- User ids show as usernames (`useUsernamesByIds`).
- Rare or irreversible actions in "More"; a mode's exit inline.
- A clickable row or card opens with click, Enter and Space; focus ring shows in both themes.
- `npm run check-all` passes; ask the user for a screenshot to confirm widths and wrapping.
