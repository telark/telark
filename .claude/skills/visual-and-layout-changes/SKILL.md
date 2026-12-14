---
name: visual-and-layout-changes
description: Use when a request or bug report in the dashboard UI (`ui/`) is about how the UI looks or moves, such as colors, invisible or wrong-colored text, fonts, control sizes, spacing, alignment, compact or responsive behavior, flashes, or content that shifts.
---

# Visual, color and layout changes

Goal: fix what the user sees, checked against what they see rather than against what the code suggests should render. The rules behind this skill are in `ui/AGENTS.md` → Styling & theme and Layout & responsiveness; this skill holds the detail behind them. Paths are relative to `ui/`.

## Start from a screenshot

For a reported visual bug, ask the user for a screenshot before editing, and read it with your image tool. Visual bugs usually depend on which surface an element sits on, which the code alone doesn't show, and guessing costs rounds that change nothing. Measure the screenshot (pixel offsets, bounding boxes) rather than eyeballing it.

Fix only what was reported, with no side adjustments to opacity, spacing or color along the way. If two requests conflict through a single token, say so and ask which wins.

## Colors: surface first

- Identify the surface the element renders on: the page and cards (dark or light, by theme), or a light surface (slide-out panel, modal, dropdown, popover, tooltip). Portals such as dropdowns and popovers render outside the panel that opened them.
- Pick from that surface's palette in `DEFAULT_COLORS` (the surface table in `ui/AGENTS.md`). Text that seems missing but can be copied is white on white: a dark-surface token such as `TEXT_PRIMARY` used on a light surface.
- If an antd component spans two surfaces (a `Select`'s control on the page, its dropdown portal on white), don't set its `colorText`, because one `Select.colorText` drives both; pin the portal side in `src/styles/antd.css` as the existing `.ant-select-dropdown` and `.ant-select-multiple` rules do. Option group titles read `colorTextDescription`, which antd uses nowhere else in Select, so `SELECT_THEME` pins it to `TEXT_ON_SURFACE_MUTED` (the dark theme's is white at 45% on the white dropdown). Panels are scoped by `PANEL_SURFACE_CLASS` (`app-panel-surface`) and portals render outside it, so style against that seam.
- If only autofilled inputs are white on white, the light surface is missing `color-scheme: light` (see `src/styles/index.css`); no other CSS reaches that color.

## Theme

Before a change that touches the theme setting or its saves, `PAGE_COLORS`, antd base colors, focus rings, or date and time pickers, read [references/theme.md](references/theme.md) in full.

## Pills

- The pill look comes from `TAG_THEME` in the `App.tsx` `ConfigProvider` plus the `tk-pill` class it puts on every Tag, and the `TAG_CLASS` modifiers' rules are in `antd.css`: 11px and capitalized by default, `MEDIUM` 12px, `XSMALL` 10px, `AS_IS` keeps the text's case. The accent is a `DEFAULT_COLORS` value (`SUCCESS`, `DANGER`, `WARNING`, `INFO`, `NEUTRAL`, `TEXT_MUTED`); any other value, or none, gives the neutral pill. Card status pills are standard pills too, capitalized, never uppercase (user decision). A list toolbar's quick-filter pills are `QuickFilterPills` (`src/components/display/toolbar/`), colored by `getQuickFilterPillColors`.
- Pill text follows the fill for WCAG AA contrast (user decision): `TEXT_ON_SURFACE` on the light fills (`WARNING`, `TEXT_MUTED`, `NEUTRAL`), white on `INFO`, `DANGER` (4.6:1) and the neutral pill. The `SUCCESS` fill is the exception: every green pill has white text, though it is 2.1:1 (user decision). `getPillTextColor` decides it: `TAG_STYLES` in the `ConfigProvider` applies it to every Tag, and `getPillSurface` returns it for pills that aren't Tags. `INFO` renders as `INFO_STRONG`, since the light `INFO` can't carry white text.
- Pill text is centered on its cap height: the `@supports` rule after the pill rules in `antd.css` trims it with `text-box-trim`, puts the baseline on a whole pixel and picks the whole-pixel height nearest the old one that centers the rounded cap height on it (22px default, 23px `MEDIUM`, 19px `XSMALL` and `MEDIUM` in a table). Every pill geometry rule, the flex pills' line included, stays inside that `@supports` block, so browsers without `text-box-trim` keep every pill as it was. A new modifier with other block padding or a border sets `--tk-pill-padding-block` (edge to line, border included) and `--tk-pill-border`, and no pill rule sets `box-sizing`, since antd's Tag is already `border-box`. A trimmed pill that clips uses `overflow: clip`, never `hidden` (`TRUNCATE` card tags grew by half). The flex pills (`META`, `ICON`), which the trim doesn't reach, center through their 18px line (22px, `META` 20px), so they hold 11px text only. That line ignores the parent's, so a flex pill under a pixel line height changes size (a 24px line made `META` 26px before, 20px now): measure such a site as "Text a pixel off-center" describes.

## Fonts

- `src/styles/index.css` sets Geist on `#root *` with `!important`, which beats inline styles, so inside `#root` an inline `fontFamily` has no effect. Don't add one, and don't read an existing one as what renders.
- Portals (tooltips, popovers, dropdowns, Select and DatePicker popups, messages) render under `body`, outside `#root`. They take the root `token.fontFamily`, which is `FONT_FAMILY` (`src/constants/layout/fonts.ts`), the same stack.
- Monospace text uses `MONOSPACE_CLASS` (same file, the `manifest-code` class), whose `!important` rule is the only way past the global one. Its bare-class selector also reaches portals.

## Sizes

If a control has the wrong height, check the four things below before anything else.

- Every control's height, radius and font size come from `src/constants/layout/controls.ts` (`CONTROL_HEIGHT`, `CONTROL_RADIUS`, `CONTROL_FONT_SIZE`): through the `App.tsx` tokens for antd controls, and through `TOOLBAR_CONTROL` (`src/constants/layout/buttons.ts`) for the app's own buttons. The auth pages opt out with `AUTH_CONTROL_HEIGHT`. Borders aren't part of it; they stay surface-scoped in `antd.css`.
- Four things silently defeat it: a `size="large"` prop on a form control (antd switches to its large height), an inline `height`, a nested `ConfigProvider`, and a global rule on the control's selector in `src/styles/*.css` (one starting from `#root` or `:root`, or a remaining `!important`). `size="small"` is the one compact step (antd's small height) and is never combined with an inline `height`, which would override it.
- Toolbar sizing and spacing come from `TOOLBAR_CONTROL` and `TOOLBAR_ITEM_GAP`; change the constants, not the components. Toolbar controls need `boxSizing: 'border-box'` (bordered variants otherwise render 2px taller) and `lineHeight: TOOLBAR_CONTROL.LINE_HEIGHT` (otherwise the label's half-leading pushes it off-center against icons). `BUTTON_COLORS.TOOLBAR_TEXT` defaults to white, so an active button with a white background needs `TEXT_ON_SURFACE` text.

## Text a pixel off-center

Before a change that touches text or a pill that sits off-center, or any pill height, padding, line height or trim rule, read [references/text-centering.md](references/text-centering.md) in full.

## Responsive and timing behavior

- Measure rather than guess breakpoints and timings. A viewport media query (`useMediaQuery`, e.g. `TOOLBAR_CONTROL.COMPACT_QUERY`) is right only for behavior that depends on the window. The sidebar (collapsible and resizable, `SIDEBAR_LAYOUT`) and open panels change the available width without changing the viewport, so compact modes read the container's measured width with `useElementWidth` (`src/hooks/layout/useElementWidth.ts`), as `ListToolbar` does with its `compactWidth` thresholds.
- Layout that depends on an animated width, such as an expanding panel, reads the measured element width, not the expand flag, because the flag flips before the animation finishes (see `InsightPanelSections.tsx`).
- To make one element give way before its sibling, prefer CSS to any threshold: `flexShrink: 100000` with `minWidth: 0` on the less important sibling (see `ApplicationDetailsIdentity.tsx`).
- When a threshold is unavoidable, derive it from the measured content need, not from a constant borrowed from another component.
- The sidebar's width is `--sidebar-width`, a non-inherited `@property` (`index.css`) set on the content pane, so a toggle restyles that one element, not the whole document. Below `SIDEBAR_LAYOUT.FORCE_COLLAPSE_QUERY` the sidebar is a fixed rail, and each main nav icon shows its short name under it (`MENU_RAIL_LABELS`, `SidebarButton`'s `railLabel`), because touch can't open a tooltip. Sidebar items read the location only in a small inner button, because `useNavigate` re-renders its caller on every navigation. `useElementWidth` reports resizes as a transition, so a sliding sidebar doesn't re-render every measured consumer in each frame. During an edge drag, `body[data-sidebar-dragging]` turns both edge transitions off.
- A scroller that sets only `overflowY: 'auto'` scrolls sideways too, since CSS turns its `overflow-x` from `visible` to `auto`, so set `overflowX: 'hidden'` with it wherever a sideways scroll is wrong (the sidebar's menu scrollers). A part faded to opacity 0 keeps its width: the collapsed rail's hidden tag gave the rail a horizontal scrollbar this way.
- A sidebar item's accessible name carries only what its state shows: the count shows in every state and joins the name in each, a `MENU_TAGS` tag shows only expanded and joins it only there ("Inventory, Beta"), because a name that announces a tag the rails hide tells screen reader users something the screen doesn't.
- A `SettingsCard` `headerAction` never shrinks beside the title: on a narrow card it wraps under it (the title keeps `CARD_TITLE_MIN_WIDTH_PX`), so variable-length text still goes in the card body.
- For an animation that feels slow or janky, measure before retuning it: from the click, sample frame gaps with `requestAnimationFrame` and log `animationstart`, `animationend` and long tasks. Modals were slow from antd's motion steps and janky from the mask blur, not from their duration.
- For sub-second flashes, add temporary `logger.debug` calls with `performance.now()` at the suspected mount points, reproduce, read the log, then remove them. Two loading states in one wait must render identically (`FullPageLoader`, same label or none).

## Page frame

- Pages scroll in the content pane below the header (`APP_CONFIGS.LAYOUT.CONTENT_ID` in `App.tsx`), never the window, so the header, sidebar and panels span the full viewport and the scrollbar runs beside the content only. The pane reserves its gutter (`scrollbar-gutter: stable`) so content never shifts when a scrollbar appears. Page offsets and sticky `top` values are relative to the pane: no header-height offsets, and `HEADER_LAYOUT.MIN_HEIGHT` fills it. Scroll-to-top targets the pane.
- A details page's breadcrumb names the record by its short name, never a full reference: an image by its repository's last path segment (`imageName`, "Inventory / checkout"), while the identity header under it shows the whole reference (user decision).
- The details pages (Applications, Protection plans) share that position: an empty subheader slot, then a sticky row on the list toolbar's padding and height, so the first card lands where a list's content does. The row's main verb is outlined, never a filled primary, rarer actions sit in More, and the summary is one card on `SummaryColumns` with every moment through `DateAndAge`.
- The Inventory detail page follows its approved mock instead: no subheader slot, so its identity header starts right under the breadcrumb (user decision).

## Layout-shift check

Before finishing, check the change against these:
- Opening a panel doesn't move the page (the `useScrollLock` lock and the content pane's `scrollbar-gutter: stable` are intact).
- Column widths don't change between rows or pages (long text ellipsizes).
- Nothing renders a placeholder that later widens; render nothing until the value is known (as `ListToolbar` does before the first count).
- The first paint uses the real width (`useElementWidth` measures in a layout effect).
- Optional flex children render conditionally, because a zero-width child still takes a `gap`.

## Verify

Run `npm run check-all`, then ask the user for a screenshot of the result in the states that matter: sidebar collapsed and expanded, panel open, narrow and wide.
