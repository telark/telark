---
name: visual-and-layout-changes
description: Use when a request or bug report in the dashboard UI (`ui/`) is about how the UI looks or moves, such as colors, invisible or wrong-colored text, fonts, control sizes, spacing, alignment, compact or responsive behavior, flashes, or content that shifts.
---

# Visual, color and layout changes

Before any edit, read [references/styling-rules.md](references/styling-rules.md) in full: the color, surface, antd theme, sizing and layout rules this file adds detail to. Check against what the user sees, not what the code suggests. Paths relative to `ui/`.

## Start from a screenshot

For a reported visual bug, ask for a screenshot before editing and read it with your image tool: the surface an element sits on doesn't show in code, and guessing wastes rounds. Measure it (pixel offsets, bounding boxes), don't eyeball. Fix only what was reported (no side tweaks to opacity, spacing, color); if two requests conflict through one token, ask which wins.

## Colors: surface first

- Find the surface: page and cards (dark or light by theme) or a light surface (slide-out panel, modal, dropdown, popover, tooltip). Portals render outside the panel that opened them.
- Pick from that surface's `DEFAULT_COLORS` palette (surface table in [references/styling-rules.md](references/styling-rules.md)). Missing text that can be copied = white on white (a dark-surface token like `TEXT_PRIMARY` on a light surface).
- antd component spanning two surfaces (`Select`: control on the page, dropdown portal on white): no `colorText` (one `Select.colorText` drives both); pin the portal side in `src/styles/antd.css` like the `.ant-select-dropdown` and `.ant-select-multiple` rules. Option group titles read `colorTextDescription` (used nowhere else in Select), so `SELECT_THEME` pins it to `TEXT_ON_SURFACE_MUTED` (dark theme's is white at 45% on the white dropdown). Panels are scoped by `PANEL_SURFACE_CLASS` (`app-panel-surface`), portals render outside it: style against that seam.
- Only autofilled inputs white on white: the light surface lacks `color-scheme: light` (`src/styles/index.css`); no other CSS reaches that color.

## Theme

Before touching the theme setting or its saves, `PAGE_COLORS`, antd base colors, focus rings, or date and time pickers, read [references/theme.md](references/theme.md) in full.

## Pills

- Look: `TAG_THEME` in the `App.tsx` `ConfigProvider` plus the `tk-pill` class it puts on every Tag; `TAG_CLASS` modifier rules in `antd.css`: 11px capitalized by default, `MEDIUM` 12px, `XSMALL` 10px, `AS_IS` keeps case. Accent = a `DEFAULT_COLORS` value (`SUCCESS`, `DANGER`, `WARNING`, `INFO`, `NEUTRAL`, `TEXT_MUTED`); anything else or none = neutral pill. Card status pills are standard pills, capitalized, never uppercase. List toolbar quick-filter pills: `QuickFilterPills` (`src/components/display/toolbar/`), colored by `getQuickFilterPillColors`.
- Text follows the fill for WCAG AA: `TEXT_ON_SURFACE` on light fills (`WARNING`, `TEXT_MUTED`, `NEUTRAL`), white on `INFO`, `DANGER` (4.6:1) and the neutral pill; exception `SUCCESS`, always white (2.1:1). `getPillTextColor` decides: `TAG_STYLES` in the `ConfigProvider` applies it to every Tag, `getPillSurface` returns it for non-Tag pills. `INFO` renders as `INFO_STRONG` (light `INFO` can't carry white text).
- Text centers on its cap height: the `@supports` rule after the pill rules in `antd.css` trims with `text-box-trim`, puts the baseline on a whole pixel and picks the whole-pixel height nearest the old one that centers the rounded cap height (22px default, 23px `MEDIUM`, 19px `XSMALL` and `MEDIUM` in a table). Every pill geometry rule (flex pills' line included) stays inside that `@supports` block, so browsers without `text-box-trim` keep pills unchanged. A new modifier with other block padding or a border sets `--tk-pill-padding-block` (edge to line, border included) and `--tk-pill-border`; no pill rule sets `box-sizing` (antd Tag is already `border-box`). A trimmed pill that clips uses `overflow: clip`, never `hidden` (`TRUNCATE` card tags grew by half). Flex pills (`META`, `ICON`), out of the trim's reach, center through their 18px line (22px, `META` 20px), so hold 11px text only; that line ignores the parent's, so under a pixel line height a flex pill changes size: measure per "Text a pixel off-center".

## Fonts

- `src/styles/index.css` sets Geist on `#root *` with `!important` (beats inline styles): inline `fontFamily` inside `#root` does nothing; don't add one or trust an existing one.
- Portals (tooltips, popovers, dropdowns, Select and DatePicker popups, messages) render under `body`, outside `#root`, and take root `token.fontFamily` = `FONT_FAMILY` (`src/constants/layout/fonts.ts`), same stack.
- Monospace: `MONOSPACE_CLASS` (same file, `manifest-code` class); its `!important` rule is the only way past the global one, and its bare-class selector reaches portals.

## Sizes

- Every control's height, radius, font size: `src/constants/layout/controls.ts` (`CONTROL_HEIGHT`, `CONTROL_RADIUS`, `CONTROL_FONT_SIZE`), via `App.tsx` tokens for antd controls and `TOOLBAR_CONTROL` (`src/constants/layout/buttons.ts`) for our buttons. Auth pages opt out with `AUTH_CONTROL_HEIGHT`. Borders aren't part of it (surface-scoped in `antd.css`).
- Wrong height: first check the four silent breakers: `size="large"` on a form control, inline `height`, nested `ConfigProvider`, a global rule on the control's selector in `src/styles/*.css` (from `#root` or `:root`, or a leftover `!important`). `size="small"` is the one compact step, never with an inline `height` (it overrides it).
- Toolbar sizing and spacing: `TOOLBAR_CONTROL`, `TOOLBAR_ITEM_GAP`; change constants, not components. Toolbar controls need `boxSizing: 'border-box'` (bordered variants render 2px taller otherwise) and `lineHeight: TOOLBAR_CONTROL.LINE_HEIGHT` (half-leading pushes the label off-center vs icons). `BUTTON_COLORS.TOOLBAR_TEXT` defaults to white: an active button on white needs `TEXT_ON_SURFACE` text.

## Text a pixel off-center

Before touching off-center text or a pill, or any pill height, padding, line height or trim rule, read [references/text-centering.md](references/text-centering.md) in full.

## Responsive and timing behavior

- Measure breakpoints and timings, don't guess. Viewport queries (`useMediaQuery`, e.g. `TOOLBAR_CONTROL.COMPACT_QUERY`) only for window-dependent behavior: the sidebar (collapsible, resizable, `SIDEBAR_LAYOUT`) and open panels change width without the viewport, so compact modes read the container width with `useElementWidth` (`src/hooks/layout/useElementWidth.ts`), as `ListToolbar` does with its `compactWidth` thresholds.
- Layout on an animated width (expanding panel) reads the measured width, not the expand flag, which flips before the animation ends (`InsightPanelSections.tsx`).
- One element yields before its sibling: prefer CSS to thresholds, `flexShrink: 100000` with `minWidth: 0` on the lesser sibling (`ApplicationDetailsIdentity.tsx`). An unavoidable threshold derives from the measured content need, never a constant borrowed from another component.
- Sidebar width is `--sidebar-width`, a non-inherited `@property` (`index.css`) on the content pane, so a toggle restyles one element, not the document. Below `SIDEBAR_LAYOUT.FORCE_COLLAPSE_QUERY` the sidebar is a fixed rail; each main nav icon shows its short name under it (`MENU_RAIL_LABELS`, `SidebarButton`'s `railLabel`): touch can't open a tooltip. Sidebar items read the location only in a small inner button (`useNavigate` re-renders its caller on every navigation). `useElementWidth` reports resizes as a transition, so a sliding sidebar doesn't re-render every consumer each frame. During an edge drag, `body[data-sidebar-dragging]` turns both edge transitions off.
- A scroller with only `overflowY: 'auto'` also scrolls sideways (`overflow-x` turns `visible` → `auto`): add `overflowX: 'hidden'` where sideways scroll is wrong (sidebar menu scrollers). A part faded to opacity 0 keeps its width (a hidden tag in the collapsed rail still adds a horizontal scrollbar).
- A sidebar item's accessible name carries only what its state shows: the count (every state) joins it in each, a `MENU_TAGS` tag (expanded only) joins only there ("Inventory, Beta"), so screen readers aren't told what the rail hides.
- A `SettingsCard` `headerAction` never shrinks beside the title: on a narrow card it wraps under it (title keeps `CARD_TITLE_MIN_WIDTH_PX`), so variable-length text goes in the card body.
- Slow or janky animation: measure before retuning: from the click, sample frame gaps with `requestAnimationFrame`, log `animationstart`, `animationend` and long tasks.
- Sub-second flashes: temporary `logger.debug` with `performance.now()` at suspected mount points, reproduce, read the log, remove them. Two loading states in one wait render identically (`FullPageLoader`, same label or none).

## Page frame

- Pages scroll in the content pane below the header (`APP_CONFIGS.LAYOUT.CONTENT_ID` in `App.tsx`), never the window: header, sidebar and panels span the viewport, the scrollbar runs beside the content only. The pane reserves its gutter (`scrollbar-gutter: stable`) so content never shifts. Page offsets and sticky `top` are pane-relative: no header-height offsets, `HEADER_LAYOUT.MIN_HEIGHT` fills it. Scroll-to-top targets the pane.
- A details page's breadcrumb names the record by its short name, never a full reference: an image by its repository's last path segment (`imageName`, "Inventory / checkout"); the identity header below shows the whole reference.
- Details pages (Applications, Protection plans) share that position: empty subheader slot, then a sticky row on the list toolbar's padding and height, so the first card lands where a list's content does. Main verb outlined, never filled primary; rarer actions in More; summary is one card on `SummaryColumns` with every moment through `DateAndAge`.
- Inventory detail follows its approved mock instead: no subheader slot, identity header right under the breadcrumb.

## Layout-shift check

Before finishing:
- Opening a panel doesn't move the page (`useScrollLock` lock and the pane's `scrollbar-gutter: stable` intact).
- Column widths stable across rows and pages (long text ellipsizes).
- No placeholder that later widens; render nothing until the value is known (`ListToolbar` before the first count).
- First paint uses the real width (`useElementWidth` measures in a layout effect).
- Optional flex children render conditionally (a zero-width child still takes a `gap`).

## Verify

`npm run check-all`, then ask the user for screenshots in the states that matter: sidebar collapsed and expanded, panel open, narrow and wide.
