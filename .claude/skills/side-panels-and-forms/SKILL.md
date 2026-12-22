---
name: side-panels-and-forms
description: Use when adding or changing a slide-out side panel, a filter panel, a modal dialog, or the form fields inside a panel in the dashboard UI (`ui/`).
---

# Side panels and forms

Every panel looks and behaves alike (light surface, header aligned with the app header, edge-to-edge frame that doesn't shift the page, compact vertical form). Paths relative to `ui/`.

## Rules

- Side panels use `SlideOutPanel` (`contentOnly` for non-forms), `AnimationWrapper` or `FilterPanel`, never a hand-built frame; contents use the light palette.
- An edit panel mounted per open owns its form (`Form.useForm` inside); a page-owned form resets before the fields exist and merges in the previous record. Change checks compare only registered fields.
- `SlideOutPanel` closes when `onSubmit` resolves: a handler showing its own error rethrows, shows it once and leaves the slice's `error` alone. Submits while `disabled` are dropped, Enter included.
- Dialogs use `BaseModal`, confirmations `ActionConfirmModal`: no raw antd `Modal`, hand-styled frame, modal motion or mask blur.
- A role or group list without read access shows a no-access card instead of its field; its panel hides search, toggles and filter and disables submit, or Save sends an empty selection that removes every assignment. Such panels set `listScope` (and `aboveCaller` when blocking removals above the viewer) in their `describeAssignmentPanel` entry.
- A selection list showing a message instead of options keeps its field registered (`<Form.Item name noStyle />`, as `RoleList`), or it drops out of `Form.useWatch` and the submit. A search box never submits its form (`SearchInput` stops Enter).
- A confirm over an expanding panel offsets from `panelWidth`, not the collapsed constant.
- A fix in a shared list or control is tested in every panel hosting it, inside the assignment contract or not.

## Pick the shared component

- Form panel: `SlideOutPanel` (`src/components/display/panels/slide-out`): antd vertical `Form`, `useSlideOutPanelForm` (initial values, submit, cancel), footer with cancel and primary. It closes when `onSubmit` resolves, so a handler toasting its own error must rethrow (else a failed save closes the panel). Toast once, in one place, and keep the failure out of the slice's `error` (the page reads it as a failed load and toasts again).
- Other content: `SlideOutPanel` with `contentOnly`, or `AnimationWrapper` directly. A panel with its own form state (plans, roles) passes actions as data, `footer={{ onCancel, onPrimary, primaryLabel, … }}`; the frame pins `PanelFooter` below the scrolling body. Never render `PanelFooter` or an inner scroll container yourself: the padded body is the scroller, so its scrollbar runs along the panel edge.
- Every panel (create, edit, manage, attach, filter) has a title only; the shared header has no subtitle prop.
- Filters: `FilterPanel` (`src/components/display/panels/filter`) with `FilterField[]` (`multiSelect`, `dropdown`, `buttonGroup`, `dateRange`), rendered through `AnimationWrapper`. Full example: `ClusterInsightsView.tsx`.

These apply `PANEL_SURFACE_CLASS`, the light `PANEL_THEME_TOKENS`, the scroll lock and the shared header; a hand-built frame loses all four.

## Keep these intact when extending the shared panels

- Scroll lock: `useScrollLock(open)` (`src/hooks/panel/useScrollLock.ts`) is counted, so stacked panels work (first lock applies, last release restores). It hides the content pane's (`APP_CONFIGS.LAYOUT.CONTENT_ID`) overflow; the pane's `scrollbar-gutter: stable` keeps the page in place. Panels are fixed and reach the real screen edge without offsets: no negative `right`.
- Header height: `SLIDE_OUT.HEADER.height` is `HEADER_LAYOUT.HEIGHT_PX` (lines up with the app header). Change `HEADER_LAYOUT`, not the panel.
- Footer: panels and dialogs share `ActionButtons` (`src/components/display/buttons/`): Cancel, then the primary, on the right, 8px apart. Plain antd `Button`s, so height, radius, font, colors and spinner come from the `App.tsx` theme; layout in `PANEL_FOOTER` (`src/constants/layout/panels.ts`), Cancel's muted look and inverted hover in one `antd.css` rule (`PANEL_FOOTER.CANCEL_CLASS`). Pass a label, `loading`, `disabled`; never an icon, inline size or color, or a "Saving..." label: a running action keeps its label with the theme spinner, Cancel disabled meanwhile. Edit panels say "Save changes" (`BUTTON_TEXTS.SAVE_CHANGES`); create and assignment panels name their action.
- Footer bar: the frame pins that footer in `PanelFooter` (header-tall, full-width top line): `SlideOutPanel` builds it from its submit props, `AnimationWrapper` takes `footer` (the `PanelFooter` props), `FilterPanel` renders through `AnimationWrapper`. Read-only panels have no footer; the header X closes them.
- Surface: all on white: `SURFACE_*` and `TEXT_ON_SURFACE*`; dark-surface text tokens render invisible.
- Width: animated expand and collapse: width-dependent layout reads `useElementWidth`, not the expand flag. Clamp a transitioned width inside `width` (`min(<px>, <max>)`), never `max-width` (the transition animates the set value, so an outer clamp makes the panel hold still, then stop dead).
- Motion: `AnimationWrapper` paints its frame on the click and renders body and footer a frame later, so a heavy form never holds the panel back (rendered inside the click, one held the first frame up to 1.6 s in prod). Durations and curves in `SLIDE_OUT` (enter, `EXIT`, `NO_MOTION` under `prefers-reduced-motion`). A closed panel slides out inert. Effects on open set values through the form instance (works before fields mount).
- Keyboard: the frame is a modal dialog (`<dialog open>` with `aria-modal`, not `showModal()`, so the page's own focus and Escape handling stay) named by the panel title; the panel takes focus on open, so Tab reaches its header first, not the page behind. Header icon buttons are plain buttons with an `aria-label` (X uses `BUTTON_TEXTS.CLOSE`) and `SLIDE_OUT.HEADER_BUTTON_CLASS` (slate panel focus ring, `index.css`); a new one needs both. Any other plain button in a panel takes that class too (inline `all: unset` removes the browser ring).
- Focus return: on close the frame focuses what had focus at open, so the trigger stays the same DOM node while its panel is open: never key a button on its disabled state or swap its wrapper when it disables itself (a remount sends focus to the body). Focus moves in the frame wait for React's commit to end (an antd Tooltip around the trigger calls `flushSync` from its focus handlers, refused mid-commit). antd moves a modal's focus in during its opening commit, so `BaseModal` takes focus off the trigger in a microtask after its own commit, then opens antd's modal; that microtask is canceled if the modal closes or unmounts first, or its blur steals focus from wherever it is. A panel or modal opened from a dropdown menu item returns focus to the menu's button (where focus entered the `role="menu"` from), since antd keeps the closed menu hidden in the DOM; `BaseModal` has antd's own return off (it went to the hidden item, leaving focus on the body). Both read the target from `focusReturnTarget` (`src/utils/helpers/focusReturn.ts`), never a second listener.
- Host page: opening a panel re-renders its host page, so the page's table props must not change with it (list-and-table-pages → How the pieces fit).
- Theme: the frame's `ConfigProvider` takes `PANEL_THEME`; never inline a theme object.
- antd generates a control's styles on first render under a theme (the first panel on a page paid it while sliding in). `PanelThemePrewarm` (mounted in `App.tsx`) renders the common panel controls (`PanelThemeControls`) offscreen under `PANEL_THEME` once the app is idle; that theme's css-var key is fixed so every panel reuses those styles (antd otherwise keys each provider by its id). A provider on that key must use that exact theme (two themes on one key overwrite each other's variables). The prewarm loads its chunk before rendering in a transition (a transition suspending on a lazy chunk holds back the page's deferred renders: it delayed the Members list by 210 ms).

## View panels

- Related lists (a member's roles and groups, a group's members and roles, a role's scopes and protection) go as `tabs` to `ViewPanel`: `ViewPanelTabs` puts a Details tab with its `details` first, then antd `Tabs` with label and count badge (dark on the selected tab), no icons, styled by `PANEL_TABS_THEME` in the panel theme.
- Header: left-aligned identity row (avatar or icon in the shared `avatarRingStyle` ring, then name and description) on a `SURFACE_SUBTLE` band bleeding to the panel edges; the tab bar (`VIEW.TAB_BAR`) continues the band, closed by the tab line.
- Each feature builds tabs in a hook (`useUserViewTabs`, `useGroupViewTabs`, `useRoleViewTabs`); read-only lists reuse the Manage panels' assigned views without a remove handler; an unreadable list shows its `NoPermissionCard`.
- A listed item's view button (`onViewClick`) opens its view panel on top, same page, never via navigation: the hook returns it as `stackedPanel`, rendered after the first; the stacked panel (`stacked`) is read-only and opens nothing further, so its X returns to the first. Built-in roles get no view button (`isBuiltInRole`: the Roles page lists custom roles only).
- Role rows render through `AssignedRoleContent`: a protected role shows a lock icon (`LockedRoleIcon`, as in the role pickers) with the detail in its tooltip; granting groups as plain "Via …" text at the bottom right, never tags.

## Dialogs

- `BaseModal` (`src/components/display/modal/`), confirmations `ActionConfirmModal` on top. It owns the frame, light-surface theme, title and text styles and its `footer` placement (the same `ActionButtons` panels pin, solid primary or danger): never antd `Modal` directly or a hand-styled frame. It animates in CSS from the mounted frame (`.app-modal` and `MODAL_CHROME.FRAME.ROOT_CLASS_NAME` in `antd.css`: 24px drop from above, mask fade) with antd motion off (`transitionName=""`) and no mask blur: antd's motion delayed the first frame about 70ms, the blur held opening to about 15 fps. Keep both off.

## Form fields

- Each field: antd vertical `Form.Item` with `className="form-item-compact"`, 16px apart (`FORM_ITEM_GAP`, root `components.Form.itemMarginBottom`); `no-asterisk` hides the required mark, keeps validation.
- Filter fields get the same through `FilterFieldRenderer` (`FILTER_PANEL.ITEM_CLASS`, `FILTER_PANEL.ITEM`). The filter panel uses `Form component={false}`, not a `<form>`, since it can open inside a form panel.
- Filter labels: sentence case ("Filter by severity"), in the feature's constants.
- Inputs, selects, pickers: no `size` prop, no inline `height` (global tokens size them).

## Before you finish, check

- Opening and closing doesn't move the page; the panel reaches the screen's right edge.
- After opening, one or two Tabs reach the X (slate ring); Enter closes the panel.
- Panel header lines up with the app header; footer shows Cancel then the primary on the right, both 30px tall.
- Text and controls inside are visible (no dark-surface tokens).
- `npm run check-all` passes; ask the user for a screenshot with the panel open.
