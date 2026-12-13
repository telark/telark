---
name: list-and-table-pages
description: Use when building or changing a list page or table in the dashboard UI (`ui/`), including columns, sorting, grouping, filters, the list toolbar and its counts, row actions, pills or status chips.
---

# List and table pages

Goal: a list page that behaves like the existing ones, with client-side sorting and grouping, stable column widths and one fact per column. The rules are in `ui/AGENTS.md` → Tables & lists; this skill holds the detail, the code to copy and the checks to run. Paths are relative to `ui/`.

## Reference implementations

- Roles, the baseline: `src/features/access-and-permissions/roles/pages/RolesListPage.tsx`, with state in `roles/hooks/list/useRoleListState.ts`, page config in `roles/hooks/list/useRoleListPageConfig.tsx` and columns in `roles/components/display/list/Columns.tsx`.
- Pages render through `PageLayout` (`src/components/display/views`) from a `PageLayoutConfig` (`src/interfaces/layout/page.ts`). It draws `ListToolbar`, `DataTable` and `TablePagination`.
- Insights, for grouping, optional columns, triage and title ellipsis: `src/features/insights/components/ClusterInsightsView.tsx` and `InsightsTable.tsx`.

## How the pieces fit

- Sorting and paging: load the filtered set once, then use `useSortState` and `sortData` from `src/utils/layout/sort`, with `generateColumn(cfg, { activeSortKey, sortOrder, onSort })` for the headers (it sets their `aria-sort`). `sortData` is stable, so pre-sorting by the default order keeps ties in a sensible order (as `InsightsTable` does). Grouping is also computed in the UI from the loaded rows (`groupKeyOf` in `ClusterInsightsView.tsx`).
- `PageLayout` renders the table from a deferred copy of its config, so a keystroke re-renders only the toolbar, and the table re-renders only when `columns`, `data`, `rowKey`, `empty`, `rowSelection` or `onRowClick` change identity. Memoize them (and anything derived from a measured width on what it decides, like `fittingInsightColumns`), because an inline one re-renders every cell on each parent render. Give each its own memo or a module constant, never the memo that builds the whole config: that one also holds the toolbar, which is new on every render, so a table prop built there re-renders the table whenever a panel opens. Handlers built on `setSearchParams` change with every URL change, so read it through a ref (`ClusterInsightsView`). Card grids do the same with `useDeferredValue` on the search (Applications).
- The free-text (title) column is one line with an ellipsis and the full text on hover (`title`). The shared list table (`PageLayout` → `DataTable`) uses `scroll: { x: 'max-content' }`, so antd `ellipsis` alone doesn't stop long text widening the column; give the cell content `width: 0; min-width: max(100%, <floor>px)` (see `TitleCell` in `src/features/insights/components/InsightsTable.tsx`). Content-driven widths make the table jump between pages. Its one-line ellipsis styles are `titleCellStyle` in the same file.
- A table never runs wider than its box, because the horizontal scrollbar is an overlay that rarely shows, so the overflow reads as clipped (an Images detail table once cut its "+N" pills at 1440px). Give its columns widths from constants and one column none, whose content (`width: 0` with a floor) takes the rest, and drop the least important columns against the measured width: a `PageLayout` list names them in `droppableColumns` (least important first, as Roles, Groups, Members and Categories do), and a page measuring its own uses `useElementWidth` (`fittingImageColumns`, the Images detail tables' `fittingColumns`). A title cell uses `TRUNCATED_CELL_STYLE`, or a long name widens its column past the sum. Check `scrollWidth` against `clientWidth` at 1440, 1280 and 1024px. Insights drops its optional columns the same way (`fittingInsightColumns` in `InsightsTable.tsx`).
- Status cells are antd `Tag`s colored from `STATUS_COLORS` (`src/constants/shared/statusColors.ts`, `DEFAULT_COLORS` accents): `<Tag color={getPillColor(STATUS_COLORS.INSIGHT_SEVERITY[severity])}>`. Add a new status map there, not in the feature (pill rules: `ui/AGENTS.md` → Colors and surfaces, detail in `visual-and-layout-changes` → Pills).
- Toolbar counts are pluralized with `CountLabel { one, other }` (`src/interfaces/layout/toolbar.ts`, passed as `countSuffix` to `ListToolbar`, both strings in the feature's constants), not by string concatenation. `compactWidth` thresholds are compared against the toolbar row's measured width, so set them from measured need.
- `Toolbar` shows a button's `tooltip` only while the button is disabled (or `iconOnly`), so pass `tooltip: allowed ? undefined : MESSAGE` for a permission hint. Its `loading` flag also blocks repeat clicks.
- The "More" overflow menu holds rarely used or irreversible actions (reset sits there so it is never one slip from a neighboring button). A mode's exit, such as "Exit bulk", stays inline, because hiding it strands users.
- An empty state shows the feature's sidebar icon from `Icons`, and one shown under a toolbar repeats none of its actions (Protection plans), because a second Create button is noise.
- A card grid under the list toolbar goes in `PageLayout`'s `content` (the Images cards), so the toolbar, counts and empty state stay the shared ones.
- List pages share one toolbar position, measured from Plans and Insights: a `LIST_PAGE.SUBHEADER_ROW_HEIGHT_PX` row sits between the page header and the toolbar (tabs, the Applications discovery status, or `PageLayout`'s empty slot). A page that adds or drops that row moves its toolbar; re-measure live against Plans after such a change.
- Icon-only row actions are antd `Button`s with `type="text"`, a `ROW_ICON_BUTTON_SIZE` square (`src/constants/layout/controls.ts`) and a muted color (`TEXT_ON_SURFACE_MUTED` on light surfaces), wrapped in a `Tooltip` and given an `aria-label`. The list pages' actions cell (Roles, Groups, Members, categories) uses `RowIconButton` (`src/components/display/buttons/`), which also takes a click `menu`. Examples: `ApplicationSnapshotRow.tsx` and the triage buttons in `InsightDetailsPanel.tsx`.

## Cards and Home boxes

- Card tag rows go through `CardTagList` (`src/components/display/card/`): up to `max` tags (`CARD_LAYOUT.MAX_TARGET_TAGS`, or `PLAN_CARD_MAX_TAGS` on plan cards), then one focusable "+N" pill whose tooltip lists the rest. `CardChipSection` caps chips at `MAX_POLICY_CHIPS` the same way, so a card never grows with its data. Its chips are neutral outlines (`BORDER_HOVER` border, `TEXT_SECONDARY` label) and only an icon carries an accent: an Enforce plan's X stays red, an Audit plan's eye is neutral (user decision). Both cards pin their meta line and "Updated …" footer with `marginTop: 'auto'` (no divider), and share their words in `CARD_TEXTS`.
- Home's boxes (`DashboardBox`) wear the entity card shell (`getCardShellStyle`, `CARD_TITLE_STYLE`, the `CARD_LAYOUT` gaps) without its click. Each row is as tall as its tallest box, and a shorter box centers its content, so no box keeps a gap at its foot. A box's value or count follows its title in the title's style (Storage has none: each meter is one line, name, amounts and percent, over its bar), a zero count keeps its place in gray, and an empty, all-clear or failed box centers `BoxEmpty` (a `SECTION` empty state: the filled success check only for good news, text alone for a failure). A box renders one element type in every state (one `SummaryBox` with an empty-state child, never a swap to `DashboardBox`), because a swap remounts its `<section>` when data lands, which drops focus and detaches any node a test holds.

## Clickable rows and cards

- A row or card that opens something on click and holds other controls (a menu, a link, a checkbox) takes its keyboard path from `ClickTargetButton` (`src/components/display/buttons/`), its first child: a native button over the row, named after it, that lets the pointer through, so its click from Enter or Space bubbles to the row's own `onClick`. The row stays a `div` with `role="none"`, no `onKeyDown` and `position: relative`, and `CLICK_TARGET_INSET` covers its border so the ring traces its edge (the app, plan and notification rows, `DashboardRow`). Never `role="button"` with `tabIndex` (S6819), and never a `<button>` around the row, which can't hold other controls.
- A control inside such a row stops only the click (`onClick={(e) => e.stopPropagation()}`), never the keydown: Enter and Space reach it as a click anyway, and a keydown stopper also keeps the key from document and window listeners, which kept the notification panel's Escape and the sidebar shortcut from working there.
- A status dot beside a named control is `aria-hidden`, and what it means joins that control's name (`NOTIFICATIONS_TEXTS.UNREAD_LABEL`), not a `span` with `role="img"` (S6819 asks for an `<img>`).
- Test each converted row with Enter and Space on its button (`Dashboard.test.tsx`, `GlobalView.test.tsx`, `ProtectionPlanCard.test.tsx`, `NotificationBell.test.tsx`), and one of its inner controls with Enter, which must not open the row.

## Before you finish, check

- No request sends sort or group params; header clicks only change client-side state.
- Each column holds one fact, and a second independent status has its own column.
- Long titles ellipsize and never change column widths, on every page of results.
- Counts read correctly for 1 and for many.
- User ids are shown as usernames (`useUsernamesByIds`).
- Rarely used or irreversible actions sit in the "More" overflow, and a mode's exit stays inline.
- A clickable row or card opens with a click, Enter and Space, and its focus ring shows in both themes.
- `npm run check-all` passes; ask the user for a screenshot to confirm widths and wrapping.
