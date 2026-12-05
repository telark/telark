---
name: list-and-table-pages
description: Use when building or changing a list page or table in the dashboard UI (`ui/`), including columns, sorting, grouping, filters, the list toolbar and its counts, row actions, pills or status chips.
---

# List and table pages

Goal: a list page that behaves like the existing ones, with client-side sorting and grouping, stable column widths and one fact per column. The rules are in AGENTS.md → Tables & lists; this skill points at the code to copy and the checks to run.

## Reference implementations

- Roles, the baseline: `src/features/access-and-permissions/roles/pages/RolesListPage.tsx`, with state in `roles/hooks/list/useRoleListState.ts`, page config in `roles/hooks/list/useRoleListPageConfig.tsx` and columns in `roles/components/display/list/Columns.tsx`.
- Pages render through `PageLayout` (`src/components/display/views`) from a `PageLayoutConfig` (`src/interfaces/layout/page.ts`). It draws `ListToolbar`, `DataTable` and `TablePagination`.
- Insights, for grouping, optional columns, triage and title ellipsis: `src/features/insights/components/ClusterInsightsView.tsx` and `InsightsTable.tsx`.

## How the pieces fit

- Sorting and paging: load the filtered set once, then use `useSortState` and `sortData` from `src/utils/layout/sort`, with `generateColumn(cfg, { activeSortKey, sortOrder, onSort })` for the headers (it sets their `aria-sort`). `sortData` is stable, so pre-sorting by the default order keeps ties in a sensible order (as `InsightsTable` does). Grouping is also computed in the UI from the loaded rows (`groupKeyOf` in `ClusterInsightsView.tsx`).
- The title column's cell content gets `width: 0` and `min-width: max(100%, <floor>px)` alongside the one-line ellipsis styles, with the full text in `title` (`titleCellStyle` and `TitleCell` in `InsightsTable.tsx`).
- When the table runs out of room, drop the least important columns against the measured width rather than squeezing them (`fittingInsightColumns` in `InsightsTable.tsx`).
- Status cells are antd `Tag`s colored from `STATUS_COLORS` (`src/constants/shared/statusColors.ts`, `DEFAULT_COLORS` accents): `<Tag color={getPillColor(STATUS_COLORS.INSIGHT_SEVERITY[severity])}>`. Add a new status map there, not in the feature (see the pill rule in AGENTS.md).
- The toolbar count takes `countSuffix: { one, other }` with both strings in the feature's constants; `compactWidth` thresholds are compared against the toolbar row's measured width, so set them from measured need.
- Icon-only row actions: see `ApplicationSnapshotRow.tsx` and the triage buttons in `InsightDetailsPanel.tsx` (`type="text"`, `ROW_ICON_BUTTON_SIZE` square, muted color, `Tooltip` and `aria-label`).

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
